package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func s3TestIndex(keys ...string) map[string]s3ObjectMeta {
	idx := make(map[string]s3ObjectMeta, len(keys))
	for _, k := range keys {
		idx[k] = s3ObjectMeta{}
	}
	return idx
}

func TestBuildS3ChildrenIndex_NestedPrefixes(t *testing.T) {
	children := buildS3ChildrenIndex(s3TestIndex(
		"media/",
		"media/Shows/Show A/tvshow.nfo",
		"media/Shows/Show A/poster.jpg",
		"media/Shows/Show A/Season 01/S01E01.mkv",
		"media/Shows/Show A/Season 01/S01E01.nfo",
		"media/Movies/Movie (2024)/movie.nfo",
		"media/Movies/Movie (2024)/Movie (2024).mkv",
		"media/Movies/Movie (2024)/",
	), "media/")

	assert.Equal(t, []DirEntry{{Name: "Movies", IsDir: true}, {Name: "Shows", IsDir: true}},
		children["media/"])
	assert.Equal(t, []DirEntry{{Name: "Show A", IsDir: true}},
		children["media/Shows/"])
	assert.Equal(t, []DirEntry{
		{Name: "Season 01", IsDir: true},
		{Name: "poster.jpg"},
		{Name: "tvshow.nfo"},
	}, children["media/Shows/Show A/"])
	assert.Equal(t, []DirEntry{{Name: "S01E01.mkv"}, {Name: "S01E01.nfo"}},
		children["media/Shows/Show A/Season 01/"])
	// Directory-marker key must not produce a phantom file entry.
	assert.Equal(t, []DirEntry{{Name: "Movie (2024).mkv"}, {Name: "movie.nfo"}},
		children["media/Movies/Movie (2024)/"])
	assert.Empty(t, children["media/Shows/Show A/Season 01/S01E01.mkv/"])
}

func TestBuildS3ChildrenIndex_BucketRootPrefix(t *testing.T) {
	children := buildS3ChildrenIndex(s3TestIndex(
		"a.mkv",
		"dir/b.mkv",
		"dir/sub/c.nfo",
	), "")

	assert.Equal(t, []DirEntry{{Name: "a.mkv"}, {Name: "dir", IsDir: true}}, children[""])
	assert.Equal(t, []DirEntry{{Name: "b.mkv"}, {Name: "sub", IsDir: true}}, children["dir/"])
	assert.Equal(t, []DirEntry{{Name: "c.nfo"}}, children["dir/sub/"])
}

// A preloaded S3ImportFS serves Exists/Stat/ReadDir from the index
// with no network client at all.
func TestS3ImportFS_PreloadedIndexServesMetadata(t *testing.T) {
	mod := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	idx := s3TestIndex(
		"media/Shows/Show A/tvshow.nfo",
		"media/Shows/Show A/Season 01/S01E01.mkv",
	)
	idx["media/Shows/Show A/tvshow.nfo"] = s3ObjectMeta{modTime: mod, size: 42, etag: `"abc"`}

	fs := &S3ImportFS{
		bucket:   "bucket",
		prefix:   "media/",
		index:    idx,
		children: buildS3ChildrenIndex(idx, "media/"),
		loaded:   true,
	}
	ctx := context.Background()

	assert.True(t, fs.Exists(ctx, "Shows/Show A/tvshow.nfo"))
	assert.True(t, fs.Exists(ctx, "Shows/Show A"), "directory prefixes count as existing")
	assert.False(t, fs.Exists(ctx, "Shows/Show A/missing.nfo"))
	assert.False(t, fs.Exists(ctx, "Shows/Show B"))

	stat, ok := fs.Stat(ctx, "Shows/Show A/tvshow.nfo")
	require.True(t, ok)
	assert.Equal(t, mod, stat.ModTime)
	assert.Equal(t, int64(42), stat.Size)
	assert.Equal(t, `"abc"`, stat.ETag)

	_, ok = fs.Stat(ctx, "Shows/Show A/nope.mkv")
	assert.False(t, ok)

	entries, err := fs.ReadDir(ctx, "Shows/Show A")
	require.NoError(t, err)
	assert.Equal(t, []DirEntry{{Name: "Season 01", IsDir: true}, {Name: "tvshow.nfo"}}, entries)

	// Returned slices are copies: caller mutation must not corrupt the index.
	entries[0].Name = "MUTATED"
	again, err := fs.ReadDir(ctx, "Shows/Show A")
	require.NoError(t, err)
	assert.Equal(t, "Season 01", again[0].Name)
}
