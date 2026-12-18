package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ── Import signature: unchanged items are skipped on re-scan ──

const testSignatureMovieNFO = `<?xml version="1.0" encoding="UTF-8"?>
<movie>
    <title>Signature Movie</title>
    <plot>A movie used for signature tests.</plot>
    <year>2024</year>
</movie>`

func TestImporter_SecondScanSkipsUnchanged(t *testing.T) {
	dir := t.TempDir()

	db, err := repository.Open(filepath.Join(dir, "fyom.db"), 5, 2, 60)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	lib := &model.Library{
		Name:           "Signature Library",
		Type:           "mixed",
		SourcePath:     dir,
		ProviderID:     "local",
		MetadataSource: "nfo",
	}
	require.NoError(t, repository.NewLibraryRepository(db).Create(context.Background(), lib))

	// Show + episode fixture.
	showDir := filepath.Join(dir, "Show A")
	seasonDir := filepath.Join(showDir, "Season 01")
	require.NoError(t, os.MkdirAll(seasonDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(showDir, "tvshow.nfo"), []byte(testShowNFO), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(seasonDir, "S01E01.mkv"), []byte("video"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(seasonDir, "S01E01.nfo"), []byte(testEpisodeNFO), 0644))

	// Movie fixture.
	movieDir := filepath.Join(dir, "Signature Movie (2024)")
	require.NoError(t, os.MkdirAll(movieDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(movieDir, "movie.nfo"), []byte(testSignatureMovieNFO), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(movieDir, "Signature Movie (2024).mkv"), []byte("video"), 0644))

	importer := NewImporter(NewLocalImportFS(), "local", db, repository.NewMediaRepository(db), repository.NewImportJobRepository(db))
	ctx := context.Background()

	summary1, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	assert.Equal(t, 3, summary1.ImportedItems, "first scan imports show+episode+movie")
	assert.Equal(t, 0, summary1.UpdatedItems)
	assert.Equal(t, 0, summary1.UnchangedItems)

	updatedAts := map[string]string{}
	rows, err := db.Query("SELECT id, updated_at, import_signature FROM media_items WHERE library_id = ?", lib.ID)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, updatedAt, sig string
		require.NoError(t, rows.Scan(&id, &updatedAt, &sig))
		updatedAts[id] = updatedAt
		assert.NotEmpty(t, sig, "signature must be stored after first import")
	}
	require.NoError(t, rows.Err())
	assert.Len(t, updatedAts, 3)

	// Second scan: nothing changed on disk.
	summary2, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, summary2.ImportedItems)
	assert.Equal(t, 0, summary2.UpdatedItems, "unchanged items must not be rewritten")
	assert.Equal(t, 3, summary2.UnchangedItems)

	rows2, err := db.Query("SELECT id, updated_at FROM media_items WHERE library_id = ?", lib.ID)
	require.NoError(t, err)
	defer func() { _ = rows2.Close() }()
	for rows2.Next() {
		var id, updatedAt string
		require.NoError(t, rows2.Scan(&id, &updatedAt))
		assert.Equal(t, updatedAts[id], updatedAt, "updated_at of %s must not churn on a no-op scan", id)
	}
	require.NoError(t, rows2.Err())

	// Touch only the episode NFO (mtime bump): exactly that item re-updates.
	epNFO := filepath.Join(seasonDir, "S01E01.nfo")
	future := time.Now().Add(2 * time.Second)
	require.NoError(t, os.Chtimes(epNFO, future, future))

	summary3, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, summary3.UpdatedItems, "only the touched episode re-updates")
	assert.Equal(t, 2, summary3.UnchangedItems)
}

func TestComputeImportSignature_StableAndSensitive(t *testing.T) {
	dir := t.TempDir()
	imp := NewImporter(NewLocalImportFS(), "local", nil, nil, nil)
	ctx := context.Background()

	nfo := filepath.Join(dir, "movie.nfo")
	video := filepath.Join(dir, "movie.mkv")
	require.NoError(t, os.WriteFile(nfo, []byte("<movie/>"), 0644))
	require.NoError(t, os.WriteFile(video, []byte("v1"), 0644))

	sig1 := imp.computeImportSignature(ctx, nfo, []string{video}, nil)
	sig2 := imp.computeImportSignature(ctx, nfo, []string{video}, nil)
	assert.Equal(t, sig1, sig2, "same stats must produce the same signature")

	// Duplicate/empty image entries do not affect the signature.
	sigDup := imp.computeImportSignature(ctx, nfo, []string{video}, []string{"", video, video})
	assert.NotEqual(t, sig1, sigDup, "adding an image component changes the signature")

	// Absent file differs from present file.
	sigAbsent := imp.computeImportSignature(ctx, filepath.Join(dir, "gone.nfo"), []string{video}, nil)
	assert.NotEqual(t, sig1, sigAbsent)

	// Content change (size differs) changes the signature even with mtime restored.
	require.NoError(t, os.WriteFile(video, []byte("v1-longer"), 0644))
	info, err := os.Stat(nfo)
	require.NoError(t, err)
	require.NoError(t, os.Chtimes(video, info.ModTime(), info.ModTime()))
	sig3 := imp.computeImportSignature(ctx, nfo, []string{video}, nil)
	assert.NotEqual(t, sig1, sig3, "size change must change the signature")

	assert.False(t, signatureUnchanged("", sig1), "empty stored signature never matches")
	assert.True(t, signatureUnchanged(sig1, sig1))
	assert.False(t, signatureUnchanged(sig1, ""))
}
