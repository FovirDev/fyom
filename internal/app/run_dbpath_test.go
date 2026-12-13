package app

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveDefaultDBPath_WritableBinaryDir(t *testing.T) {
	path, source := resolveDefaultDBPath("/exe/dir", "/work/dir", func(string) bool { return true })
	assert.Equal(t, filepath.Join("/exe/dir", "fyom.db"), path)
	assert.Equal(t, "default-binary-dir", source)
}

func TestResolveDefaultDBPath_UnwritableBinaryDirFallsBackToCwd(t *testing.T) {
	path, source := resolveDefaultDBPath("/nix/store/abc-fyom/bin", "/work/dir", func(string) bool { return false })
	assert.Equal(t, filepath.Join("/work/dir", "fyom.db"), path)
	assert.Equal(t, "default-cwd-fallback", source)
}

func TestIsWritableDir(t *testing.T) {
	assert.True(t, isWritableDir(t.TempDir()))
	assert.False(t, isWritableDir(filepath.Join(t.TempDir(), "does-not-exist")))
}

func TestResolveDefaultDBPath_RealTempDirs(t *testing.T) {
	exeDir := t.TempDir()
	path, source := resolveDefaultDBPath(exeDir, t.TempDir(), isWritableDir)
	require.Equal(t, filepath.Join(exeDir, "fyom.db"), path)
	assert.Equal(t, "default-binary-dir", source)
}
