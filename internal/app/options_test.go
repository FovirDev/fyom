package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDefaultRunOptions(t *testing.T) {
	opts := DefaultRunOptions()
	assert.Equal(t, RunModeServer, opts.Mode)
	assert.Equal(t, "", opts.DBPath)
	assert.Equal(t, "", opts.LogLevel)
	assert.Equal(t, "", opts.LogFormat)
}

func TestRunModeConstants(t *testing.T) {
	assert.Equal(t, RunMode("server"), RunModeServer)
}
