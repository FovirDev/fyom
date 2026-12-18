package service

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/repository"
)

// ── Stage 4: Reconciliation ───────────────────────────────────────────────

// reconcileConcurrency bounds how many movie/episode candidates are
// reconciled at once. Shows always run first, sequentially: episode
// reconciliation resolves the show row by root path, so every show row
// must exist before the pool starts.
const reconcileConcurrency = 4

// reconcileCandidates takes classified, metadata-parsed candidates and
// creates or updates database records. It returns a ReconcileResult with
// counts of accepted/rejected/unknown items. Results are assembled in
// candidate order regardless of completion order.
//
//nolint:unparam
func (imp *Importer) reconcileCandidates(ctx context.Context, candidates []ImportCandidate, onProgress func(done, total int)) (*ReconcileResult, error) {
	result := &ReconcileResult{
		Accepted:        make([]ResolvedItem, 0),
		Rejected:        make([]RejectedItem, 0),
		Unknown:         make([]ImportCandidate, 0),
		TotalCandidates: len(candidates),
		DoneCandidates:  0,
	}

	type outcome struct {
		resolved *ResolvedItem
		rejected *RejectedItem
		unknown  bool
	}
	outcomes := make([]outcome, len(candidates))

	var doneCount atomic.Int64
	var progressMu sync.Mutex
	lastReport := time.Time{}
	bump := func() {
		n := int(doneCount.Add(1))
		if onProgress == nil {
			return
		}
		progressMu.Lock()
		defer progressMu.Unlock()
		if n == len(candidates) || time.Since(lastReport) >= importProgressInterval {
			lastReport = time.Now()
			onProgress(n, len(candidates))
		}
	}

	runOne := func(i int) {
		c := &candidates[i]
		var resolved *ResolvedItem
		var err error
		switch c.Kind {
		case ImportEntityShow:
			resolved, err = imp.reconcileShow(ctx, c)
		case ImportEntityMovie:
			resolved, err = imp.reconcileMovie(ctx, c)
		case ImportEntityEpisode:
			resolved, err = imp.reconcileEpisode(ctx, c)
		default:
			outcomes[i].unknown = true
			bump()
			return
		}
		if err != nil {
			rejectPath := c.PrimaryPath
			if c.Kind == ImportEntityShow {
				rejectPath = c.RootPath
			}
			outcomes[i].rejected = &RejectedItem{Path: rejectPath, Type: c.Kind, Reason: err.Error()}
		} else {
			outcomes[i].resolved = resolved
		}
		bump()
	}

	assemble := func() {
		for i := range outcomes {
			o := &outcomes[i]
			switch {
			case o.resolved != nil:
				result.Accepted = append(result.Accepted, *o.resolved)
			case o.rejected != nil:
				result.Rejected = append(result.Rejected, *o.rejected)
			case o.unknown:
				result.Unknown = append(result.Unknown, candidates[i])
			}
		}
		result.DoneCandidates = int(doneCount.Load())
	}

	// Phase 1: shows sequentially, so episode parent rows exist.
	for i := range candidates {
		if candidates[i].Kind != ImportEntityShow {
			continue
		}
		if err := ctx.Err(); err != nil {
			assemble()
			return result, err
		}
		runOne(i)
	}

	// Phase 2: movies and episodes through a bounded worker pool.
	nonShow := 0
	for i := range candidates {
		if candidates[i].Kind != ImportEntityShow {
			nonShow++
		}
	}
	workers := reconcileConcurrency
	if nonShow < workers {
		workers = nonShow
	}
	if workers > 0 {
		jobs := make(chan int)
		var wg sync.WaitGroup
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range jobs {
					if ctx.Err() != nil {
						continue
					}
					runOne(i)
				}
			}()
		}
	feed:
		for i := range candidates {
			if candidates[i].Kind == ImportEntityShow {
				continue
			}
			select {
			case jobs <- i:
			case <-ctx.Done():
				break feed
			}
		}
		close(jobs)
		wg.Wait()
	}

	assemble()
	if err := ctx.Err(); err != nil {
		return result, err
	}
	return result, nil
}

// reconcileShow creates or updates a show media item.
func (imp *Importer) reconcileShow(ctx context.Context, c *ImportCandidate) (*ResolvedItem, error) {
	// Parsed once in stage 3; nil when tvshow.nfo is absent or unparseable.
	showNFO := c.ShowNFO

	title := ""
	overview := ""
	var year int
	var rating float64
	var runtime int

	if showNFO != nil {
		title = showNFO.Title
		overview = showNFO.Plot
		year = showNFO.Year
		rating = showNFO.Rating
		runtime = showNFO.Runtime
	}

	if title == "" {
		title = baseName(c.RootPath)
	}

	nfoPoster := ""
	nfoBackdrop := ""
	if showNFO != nil {
		nfoPoster = extractNFOPosterThumb(showNFO.Thumbs)
		nfoBackdrop = extractNFOFanartPath(showNFO.Fanart)
	}

	base := baseName(c.RootPath)
	var posterPath, backdropPath string
	if _, ok := imp.fs.(*LocalImportFS); ok {
		posterPath = FindPosterPath(c.RootPath, base, nfoPoster)
		backdropPath = FindBackdropPath(c.RootPath, base, nfoBackdrop)
	} else {
		posterPath = nfoPoster
		backdropPath = nfoBackdrop
	}

	existingID, _ := imp.mediaRepo.FindByRootPath(ctx, imp.libraryID, c.RootPath, "show")

	now := time.Now().UTC().Format(time.RFC3339)
	showID := c.ID
	action := ReconcileCreate
	if existingID != "" {
		showID = existingID
		action = ReconcileUpdate
	}

	showItem := &model.MediaItem{
		ID:       showID,
		Type:     "show",
		Title:    title,
		Year:     year,
		Overview: overview,
		Rating:   rating,
		Duration: runtime * 60,
		// file_path is UNIQUE NOT NULL: a show's identity path is its
		// directory, so store it there ("" would collide for the
		// second show). primary_path is aligned by the repository's
		// write normalization.
		FilePath:       c.RootPath,
		RootPath:       c.RootPath,
		NFOPath:        c.NFOPath,
		PosterPath:     posterPath,
		BackdropPath:   backdropPath,
		MetadataSource: "nfo",
		ProviderID:     imp.providerID,
		LibraryID:      imp.libraryID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if showNFO != nil {
		applyShowNFOFields(showItem, showNFO)
		if _, ok := imp.fs.(*LocalImportFS); ok {
			showItem.Actors = localizeActorThumbs(showItem.Actors, c.RootPath)
		}
		showItem.FilePath = c.RootPath
		showItem.RootPath = c.RootPath
		showItem.NFOPath = c.NFOPath
		showItem.MetadataSource = "nfo"
	}

	if logoPath := FindLogoPath(c.RootPath); logoPath != "" {
		showItem.LogoPath = logoPath
	}

	sig := imp.computeImportSignature(ctx, c.NFOPath, nil, []string{posterPath, backdropPath, showItem.LogoPath})
	if existingID != "" {
		storedSig, _ := imp.mediaRepo.GetImportSignature(ctx, existingID)
		if signatureUnchanged(storedSig, sig) {
			return &ResolvedItem{
				CandidateID: c.ID,
				MediaID:     existingID,
				Kind:        ImportEntityShow,
				Action:      ReconcileSkip,
				RootPath:    c.RootPath,
			}, nil
		}
	}
	showItem.ImportSignature = sig

	if existingID != "" {
		if err := imp.mediaRepo.Update(ctx, showItem); err != nil {
			return nil, err
		}
	} else {
		if err := imp.mediaRepo.Create(ctx, showItem); err != nil {
			return nil, err
		}
	}

	return &ResolvedItem{
		CandidateID: c.ID,
		MediaID:     showID,
		Kind:        ImportEntityShow,
		Action:      action,
		RootPath:    c.RootPath,
		PrimaryPath: "",
	}, nil
}

// reconcileMovie creates or updates a movie media item.
func (imp *Importer) reconcileMovie(ctx context.Context, c *ImportCandidate) (*ResolvedItem, error) {
	if c.PrimaryPath == "" {
		return nil, fmt.Errorf("movie candidate has no video path")
	}

	videoPath := c.PrimaryPath

	var title, overview string
	var year int
	var rating float64
	var runtime int
	var nfoPoster, nfoBackdrop string
	var sortTitle string
	// Parsed once in stage 3; nil when the movie has no (parseable) NFO.
	movieNFO := c.MovieNFO
	if movieNFO != nil {
		title = movieNFO.Title
		overview = movieNFO.Plot
		year = movieNFO.Year
		rating = movieNFO.Rating
		runtime = movieNFO.Runtime
		sortTitle = movieNFO.SortTitle
		nfoPoster = extractNFOPosterThumb(movieNFO.Thumbs)
		nfoBackdrop = extractNFOFanartPath(movieNFO.Fanart)
	}

	if title == "" {
		title = trimExt(baseName(videoPath))
		title = cleanTitle(title)
	}

	base := trimExt(baseName(videoPath))
	var posterPath, backdropPath string
	if _, ok := imp.fs.(*LocalImportFS); ok {
		posterPath = FindPosterPath(c.RootPath, base, nfoPoster)
		backdropPath = FindBackdropPath(c.RootPath, base, nfoBackdrop)
	} else {
		posterPath = nfoPoster
		backdropPath = nfoBackdrop
	}

	existingID, _ := imp.mediaRepo.FindExistingItem(ctx, imp.libraryID, videoPath, "movie")

	now := time.Now().UTC().Format(time.RFC3339)
	movieID := c.ID
	action := ReconcileCreate
	if existingID != "" {
		movieID = existingID
		action = ReconcileUpdate
	}

	metadataSource := "nfo"
	if c.NFOPath == "" {
		metadataSource = "filename"
	}

	movieItem := &model.MediaItem{
		ID:             movieID,
		Type:           "movie",
		Title:          title,
		SortTitle:      sortTitle,
		Year:           year,
		Overview:       overview,
		Rating:         rating,
		Duration:       runtime * 60,
		FilePath:       videoPath,
		PrimaryPath:    videoPath,
		RootPath:       c.RootPath,
		NFOPath:        c.NFOPath,
		PosterPath:     posterPath,
		BackdropPath:   backdropPath,
		MetadataSource: metadataSource,
		ProviderID:     imp.providerID,
		LibraryID:      imp.libraryID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if movieNFO != nil {
		applyMovieNFOFields(movieItem, movieNFO)
		if _, ok := imp.fs.(*LocalImportFS); ok {
			movieItem.Actors = localizeActorThumbs(movieItem.Actors, c.RootPath)
		}
		movieItem.Title = title
		movieItem.FilePath = videoPath
		movieItem.PrimaryPath = videoPath
		movieItem.RootPath = c.RootPath
		movieItem.NFOPath = c.NFOPath
		movieItem.MetadataSource = metadataSource
	}

	if len(c.Versions) > 1 {
		movieItem.VersionGroupID = movieID
		movieItem.VersionIsDefault = true
		for _, v := range c.Versions {
			if v.Path == videoPath {
				movieItem.VersionLabel = v.Label
			}
		}
	}

	if logoPath := FindLogoPath(c.RootPath); logoPath != "" {
		movieItem.LogoPath = logoPath
	}

	var videoPaths []string
	if len(c.Versions) > 0 {
		for _, v := range c.Versions {
			videoPaths = append(videoPaths, v.Path)
		}
	} else {
		videoPaths = []string{videoPath}
	}
	sig := imp.computeImportSignature(ctx, c.NFOPath, videoPaths, []string{posterPath, backdropPath, movieItem.LogoPath})
	if existingID != "" {
		storedSig, _ := imp.mediaRepo.GetImportSignature(ctx, existingID)
		if signatureUnchanged(storedSig, sig) {
			return &ResolvedItem{
				CandidateID: c.ID,
				MediaID:     existingID,
				Kind:        ImportEntityMovie,
				Action:      ReconcileSkip,
				RootPath:    c.RootPath,
				PrimaryPath: videoPath,
			}, nil
		}
	}
	movieItem.ImportSignature = sig

	if existingID != "" {
		if err := imp.mediaRepo.Update(ctx, movieItem); err != nil {
			return nil, err
		}
	} else {
		if err := imp.mediaRepo.Create(ctx, movieItem); err != nil {
			return nil, err
		}
	}

	if len(c.Versions) > 1 {
		if err := imp.persistMovieVersions(ctx, c, movieItem); err != nil {
			return nil, err
		}
	}

	return &ResolvedItem{
		CandidateID: c.ID,
		MediaID:     movieID,
		Kind:        ImportEntityMovie,
		Action:      action,
		RootPath:    c.RootPath,
		PrimaryPath: videoPath,
	}, nil
}

// reconcileEpisode creates or updates an episode media item.
func (imp *Importer) reconcileEpisode(ctx context.Context, c *ImportCandidate) (*ResolvedItem, error) {
	if c.PrimaryPath == "" {
		return nil, fmt.Errorf("episode candidate has no video path")
	}

	videoPath := c.PrimaryPath
	baseNameNoExt := trimExt(baseName(videoPath))

	season, episode := extractEpisodeInfo(baseName(videoPath))

	// Resolve the actual show DB ID from the show root path
	showID := c.ShowID
	if c.ShowID != "" && c.SeasonNumber != nil {
		existingShowID, _ := imp.mediaRepo.FindByRootPath(ctx, imp.libraryID, imp.getShowRootPath(c), "show")
		if existingShowID != "" {
			showID = existingShowID
		}
	}

	epTitle := baseNameNoExt
	var epOverview string
	var epRating float64
	var epRuntime int
	var nfoThumb string
	var nfoSeason, nfoEpisode int

	epDir := filepath.Dir(videoPath)

	// Parsed once in stage 3 (covers both the scalar fields below and
	// applyEpisodeNFOFields); nil when the episode has no (parseable) NFO.
	epNFO := c.EpisodeNFO
	if epNFO != nil {
		epTitle = epNFO.Title
		epOverview = epNFO.Plot
		epRating = epNFO.Rating
		epRuntime = epNFO.Runtime
		nfoThumb = extractNFOEpisodeThumb(epNFO.Thumbs)
		if epNFO.Season > 0 {
			nfoSeason = epNFO.Season
		}
		if epNFO.Episode > 0 {
			nfoEpisode = epNFO.Episode
		}
	}

	if epTitle == "" {
		epTitle = baseNameNoExt
	}

	if nfoSeason > 0 {
		season = nfoSeason
	}
	if nfoEpisode > 0 {
		episode = nfoEpisode
	}

	var thumbPath string
	if _, ok := imp.fs.(*LocalImportFS); ok {
		thumbPath = FindEpisodeThumbnailPath(epDir, baseNameNoExt, nfoThumb)
	} else {
		thumbPath = nfoThumb
	}

	existingID, _ := imp.mediaRepo.FindExistingItem(ctx, imp.libraryID, videoPath, "episode")

	now := time.Now().UTC().Format(time.RFC3339)
	epID := c.ID
	action := ReconcileCreate
	if existingID != "" {
		epID = existingID
		action = ReconcileUpdate
	}

	epItem := &model.MediaItem{
		ID:             epID,
		Type:           "episode",
		Title:          epTitle,
		Overview:       epOverview,
		Rating:         epRating,
		Duration:       epRuntime * 60,
		FilePath:       videoPath,
		PrimaryPath:    videoPath,
		PosterPath:     thumbPath,
		BackdropPath:   thumbPath,
		ParentID:       showID,
		Season:         repository.IntPtr(season),
		Episode:        repository.IntPtr(episode),
		MetadataSource: "nfo",
		ProviderID:     imp.providerID,
		LibraryID:      imp.libraryID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if epNFO != nil {
		applyEpisodeNFOFields(epItem, epNFO)
		if _, ok := imp.fs.(*LocalImportFS); ok {
			epItem.Actors = localizeActorThumbs(epItem.Actors, epDir)
		}
	}

	sig := imp.computeImportSignature(ctx, c.NFOPath, []string{videoPath}, []string{thumbPath})
	if existingID != "" {
		storedSig, _ := imp.mediaRepo.GetImportSignature(ctx, existingID)
		if signatureUnchanged(storedSig, sig) {
			return &ResolvedItem{
				CandidateID: c.ID,
				MediaID:     existingID,
				Kind:        ImportEntityEpisode,
				Action:      ReconcileSkip,
				PrimaryPath: videoPath,
			}, nil
		}
	}
	epItem.ImportSignature = sig

	if existingID != "" {
		if err := imp.mediaRepo.Update(ctx, epItem); err != nil {
			return nil, err
		}
	} else {
		if err := imp.mediaRepo.Create(ctx, epItem); err != nil {
			return nil, err
		}
	}

	return &ResolvedItem{
		CandidateID: c.ID,
		MediaID:     epID,
		Kind:        ImportEntityEpisode,
		Action:      action,
		RootPath:    "",
		PrimaryPath: videoPath,
	}, nil
}
