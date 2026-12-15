package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMatchExternalSubtitles(t *testing.T) {
	media := "/media/[G]-S1E1.mkv"
	names := []string{
		"[G]-S1E1.mkv",
		"[G]-S1E1.ja.zh.ass",
		"[G]-S1E1.[Amazon].zh.srt",
		"[G]-S1E1.[Sakurato].zh.ass",
		"[G]-S1E10.ja.zh.ass",
		"[G]-S1E19.ja.zh.ass",
		"[G]-S1E1.nfo",
		"[G]-S1E2.ja.zh.ass",
		"other.ja.zh.ass",
		"[G]-S1E1-thumb.jpg",
	}
	want := []string{
		"[G]-S1E1.[Amazon].zh.srt",
		"[G]-S1E1.[Sakurato].zh.ass",
		"[G]-S1E1.ja.zh.ass",
	}
	assert.Equal(t, want, matchExternalSubtitles(media, names))
}
