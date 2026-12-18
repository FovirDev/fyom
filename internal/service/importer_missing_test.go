package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeMissingTestMovie(t *testing.T, root, title string) (movieDir, videoPath string) {
	t.Helper()
	movieDir = filepath.Join(root, title+" (2024)")
	require.NoError(t, os.MkdirAll(movieDir, 0755))
	nfo := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<movie><title>%s</title><plot>plot</plot><year>2024</year></movie>`, title)
	require.NoError(t, os.WriteFile(filepath.Join(movieDir, "movie.nfo"), []byte(nfo), 0644))
	videoPath = filepath.Join(movieDir, title+" (2024).mkv")
	require.NoError(t, os.WriteFile(videoPath, []byte("video"), 0644))
	return movieDir, videoPath
}

func statusByTitle(t *testing.T, db *repository.DB, libraryID, title string) string {
	t.Helper()
	var status string
	err := db.QueryRow("SELECT status FROM media_items WHERE library_id = ? AND title = ?", libraryID, title).Scan(&status)
	require.NoError(t, err)
	return status
}

func TestImporter_ScanMarksVanishedAndRestores(t *testing.T) {
	dir := t.TempDir()
	db, err := repository.Open(filepath.Join(dir, "fyom.db"), 5, 2, 60)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	lib := &model.Library{Name: "Missing Library", Type: "mixed", SourcePath: dir, ProviderID: "local", MetadataSource: "nfo"}
	require.NoError(t, repository.NewLibraryRepository(db).Create(context.Background(), lib))

	_, videoA := writeMissingTestMovie(t, dir, "Movie A")
	writeMissingTestMovie(t, dir, "Movie B")

	importer := NewImporter(NewLocalImportFS(), "local", db, repository.NewMediaRepository(db), repository.NewImportJobRepository(db))
	ctx := context.Background()

	s1, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, s1.ImportedItems)
	assert.Equal(t, "available", statusByTitle(t, db, lib.ID, "Movie A"))
	assert.Equal(t, "available", statusByTitle(t, db, lib.ID, "Movie B"))

	// Vanish Movie A's video file (NFO and directory remain).
	require.NoError(t, os.Remove(videoA))
	s2, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, s2.MissingMarked, "vanished movie must be marked missing during the scan")
	assert.Equal(t, "missing", statusByTitle(t, db, lib.ID, "Movie A"))
	assert.Equal(t, "available", statusByTitle(t, db, lib.ID, "Movie B"))

	// Restore the file: next scan brings the item back.
	require.NoError(t, os.WriteFile(videoA, []byte("video-back"), 0644))
	s3, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, s3.RestoredItems)
	assert.Equal(t, 0, s3.MissingMarked)
	assert.Equal(t, "available", statusByTitle(t, db, lib.ID, "Movie A"))
}

func TestImporter_UnreadableDirExemptFromMissing(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission-based unreadable dirs do not apply to root")
	}
	dir := t.TempDir()
	db, err := repository.Open(filepath.Join(dir, "fyom.db"), 5, 2, 60)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	lib := &model.Library{Name: "Missing Library", Type: "mixed", SourcePath: dir, ProviderID: "local", MetadataSource: "nfo"}
	require.NoError(t, repository.NewLibraryRepository(db).Create(context.Background(), lib))

	writeMissingTestMovie(t, dir, "Movie A")
	movieBDir, _ := writeMissingTestMovie(t, dir, "Movie B")

	importer := NewImporter(NewLocalImportFS(), "local", db, repository.NewMediaRepository(db), repository.NewImportJobRepository(db))
	ctx := context.Background()
	_, err = importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	require.Equal(t, "available", statusByTitle(t, db, lib.ID, "Movie B"))

	// Make Movie B's directory unreadable: the snapshot cannot see it,
	// so its item must NOT be reconciled as missing.
	require.NoError(t, os.Chmod(movieBDir, 0000))
	defer func() { _ = os.Chmod(movieBDir, 0755) }()

	s2, err := importer.ImportLibrary(ctx, lib.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, s2.MissingMarked)
	assert.Equal(t, "available", statusByTitle(t, db, lib.ID, "Movie B"))
}

func TestUnderFailedDirs(t *testing.T) {
	failed := []string{"/lib/Movie B", "/lib/Show C/"}
	assert.True(t, underFailedDirs("/lib/Movie B", failed))
	assert.True(t, underFailedDirs("/lib/Movie B/Movie B.mkv", failed))
	assert.True(t, underFailedDirs("/lib/Show C/Season 01/pilot.mkv", failed))
	assert.False(t, underFailedDirs("/lib/Movie B2/movie.mkv", failed), "string-prefix siblings must not match")
	assert.False(t, underFailedDirs("/lib/Movie A/movie.mkv", failed))
	assert.False(t, underFailedDirs("/lib/Movie B/movie.mkv", nil))
}
