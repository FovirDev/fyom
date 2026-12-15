package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/fyom/fyom/internal/model"
	"github.com/fyom/fyom/internal/playback"
	"github.com/fyom/fyom/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolvePlaybackSourceLocal(t *testing.T) {
	ctx := context.Background()
	rt, err := NewDesktopRuntime(ctx, t.TempDir()+"/test.db", "", "")
	if err != nil {
		t.Skipf("could not create desktop runtime: %v", err)
	}
	defer func() { _ = rt.Shutdown(ctx) }()

	dir := t.TempDir()
	clip := filepath.Join(dir, "clip.mkv")
	require.NoError(t, os.WriteFile(clip, []byte("fake"), 0o644))

	libRepo := repository.NewLibraryRepository(rt.db)
	require.NoError(t, libRepo.Create(ctx, &model.Library{
		ID: "lib1", Name: "Movies", Type: "movie", ProviderID: "local",
		SourcePath: dir, MetadataSource: "filename",
	}))

	mediaRepo := repository.NewMediaRepository(rt.db)
	require.NoError(t, mediaRepo.Create(ctx, &model.MediaItem{
		ID: "m1", Type: "movie", Title: "Clip", FilePath: clip,
		LibraryID: "lib1", ProviderID: "local", Status: "available",
	}))
	require.NoError(t, mediaRepo.Create(ctx, &model.MediaItem{
		ID: "m2", Type: "movie", Title: "Gone", FilePath: filepath.Join(dir, "gone.mkv"),
		LibraryID: "lib1", ProviderID: "local", Status: "available",
	}))

	src, err := rt.ResolvePlaybackSource(ctx, "m1")
	require.NoError(t, err)
	want, err := filepath.EvalSymlinks(clip)
	require.NoError(t, err)
	assert.Equal(t, want, src)

	_, err = rt.ResolvePlaybackSource(ctx, "m2")
	assert.True(t, playback.IsFileNotFound(err), "err=%v", err)

	_, err = rt.ResolvePlaybackSource(ctx, "nope")
	assert.Error(t, err)
}
