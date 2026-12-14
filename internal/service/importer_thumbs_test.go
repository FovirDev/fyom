package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalizeActorThumbs(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "actors"), 0o755))
	relFile := filepath.Join(dir, "actors", "a.jpg")
	require.NoError(t, os.WriteFile(relFile, []byte("x"), 0o644))
	absFile := filepath.Join(dir, "abs.jpg")
	require.NoError(t, os.WriteFile(absFile, []byte("x"), 0o644))

	raw := `[{"name":"Rel","thumb":"actors/a.jpg"},{"name":"Abs","thumb":"` + absFile + `"},{"name":"Remote","thumb":"https://image.tmdb.org/t/p/w185/x.jpg"},{"name":"Missing","thumb":"actors/nope.jpg"},{"name":"None"}]`
	got := localizeActorThumbs(raw, dir)

	var decoded []map[string]any
	require.NoError(t, json.Unmarshal([]byte(got), &decoded))
	require.Len(t, decoded, 5)
	assert.Equal(t, relFile, decoded[0]["thumb"])
	assert.Equal(t, absFile, decoded[1]["thumb"])
	_, ok := decoded[2]["thumb"]
	assert.False(t, ok, "remote thumbs are dropped, never stored for direct rendering")
	_, ok = decoded[3]["thumb"]
	assert.False(t, ok, "missing local thumbs are dropped")
	_, ok = decoded[4]["thumb"]
	assert.False(t, ok)
}

func TestLocalizeActorThumbsInvalidJSONPassthrough(t *testing.T) {
	assert.Equal(t, "not json", localizeActorThumbs("not json", "/tmp"))
	assert.Equal(t, "", localizeActorThumbs("", "/tmp"))
}
