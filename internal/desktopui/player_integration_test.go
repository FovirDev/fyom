package desktopui

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	mpvplayer "github.com/arixbit/mygo-player"
	"github.com/egoist/mygo/ui"
)

// TestEmbeddedPlayerPlaysLocalFile exercises the real libmpv-backed
// player through the desktop UI. It skips when ffmpeg or libmpv is
// unavailable in the environment (runtime discovery: MYGO_NATIVE_MPV,
// mygo plugin dir, or system libmpv).
func TestEmbeddedPlayerPlaysLocalFile(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skipf("ffmpeg unavailable: %v", err)
	}
	probeOK := atomic.Bool{}
	var probeErr error
	done := atomic.Bool{}
	go func() {
		defer done.Store(true)
		p, err := mpvplayer.New()
		if err != nil {
			probeErr = err
			return
		}
		_ = p.Close()
		probeOK.Store(true)
	}()
	for i := 0; i != 200 && !done.Load(); i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if !probeOK.Load() {
		t.Skipf("libmpv unavailable: %v", probeErr)
	}

	dir := t.TempDir()
	subs := filepath.Join(dir, "subs.srt")
	if err := os.WriteFile(subs, []byte("1\n00:00:00,000 --> 00:00:02,000\nHello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	clip := filepath.Join(dir, "clip.mkv")
	cmd := exec.Command("ffmpeg", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=3:size=320x240:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=3",
		"-i", subs,
		"-map", "0:v", "-map", "1:a", "-map", "2:0",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-c:s", "srt",
		clip)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg clip generation failed: %v\n%s", err, out)
	}

	app := newTestApp()
	app.SetPlaybackResolver(fakeResolver{src: clip})
	tt := ui.NewTester(app.View, 1100, 800)
	loginAs(t, tt, "alice", "secret")
	app.router.Push("/play/m1")
	waitForText(t, tt, "0:03")
	waitForText(t, tt, "Open external player")
	for i := 0; i != 20; i++ {
		tt.Frame()
	}
	if tt.HasText("Audio off") {
		t.Fatalf("audio must default to a selected track, not off; texts=%q", tt.Texts())
	}
}
