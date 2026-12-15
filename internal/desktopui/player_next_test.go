package desktopui

import (
	"testing"

	"github.com/fyom/fyom/internal/client"
)

func epItem(id string, season, episode int) client.MediaItem {
	return client.MediaItem{
		ID: id, Type: "episode", Title: id,
		Season: new(season), Episode: new(episode),
	}
}

func TestNextEpisodeID(t *testing.T) {
	eps := []client.MediaItem{
		epItem("s1e2", 1, 2),
		epItem("s1e1", 1, 1),
		epItem("s2e1", 2, 1),
		epItem("sp1", 0, 1),
	}
	cases := map[string]string{
		"s1e1": "s1e2",
		"s1e2": "s2e1",
		"s2e1": "",
		"sp1":  "s1e1",
		"gone": "",
	}
	for current, want := range cases {
		if got := nextEpisodeID(current, eps); got != want {
			t.Errorf("nextEpisodeID(%q) = %q, want %q", current, got, want)
		}
	}
	if got := nextEpisodeID("x", nil); got != "" {
		t.Errorf("empty list: got %q", got)
	}
	// Input order must not be mutated.
	if eps[0].ID != "s1e2" {
		t.Errorf("input mutated: first=%q", eps[0].ID)
	}
}
