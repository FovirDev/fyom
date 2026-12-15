package desktopui

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	mpvplayer "github.com/arixbit/mygo-player"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom/fyom/internal/client"
)

// playerBundle bundles detail data with the resolved embedded-player
// source (absolute local path or presigned URL). embedded is false
// when only the external player can play the item.
type playerBundle struct {
	detail   *detailBundle
	source   string
	embedded bool
}

func (a *App) fetchPlayerBundle(ctx context.Context, id string) (*playerBundle, error) {
	b, err := a.fetchBundle(ctx, id)
	if err != nil {
		return nil, err
	}
	pb := &playerBundle{detail: b}
	if a.resolver != nil {
		if src, rerr := a.resolver.ResolvePlaybackSource(ctx, id); rerr == nil && src != "" {
			pb.source = src
			pb.embedded = true
		}
		return pb, nil
	}
	if isAbsoluteURL(b.item.Stream()) {
		pb.source = b.item.Stream()
		pb.embedded = true
	}
	return pb, nil
}

func preferredLangs(locale string) (audio, sub []string) {
	switch locale {
	case "zh":
		return []string{"zho", "chi", "zh"}, []string{"zho", "chi", "zh", "chs", "sc"}
	case "ja":
		return []string{"jpn", "ja"}, []string{"jpn", "ja"}
	}
	return []string{"eng", "en"}, []string{"eng", "en"}
}

func seekDiffers(a, b float64) bool {
	switch int(math.Abs(a-b) * 10) {
	case 0, 1, 2, 3:
		return false
	}
	return true
}

func trackLabel(t mpvplayer.Track) string {
	parts := []string{}
	for _, part := range []string{t.Title, t.Lang, t.Codec} {
		if strings.TrimSpace(part) != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return fmt.Sprintf("Track %d", t.ID)
	}
	return strings.Join(parts, " · ")
}

// playerPage plays media with the embedded mygo-player (libmpv).
// Local files open by validated absolute path (resolved in-process
// via PlaybackResolver); streamed sources open by presigned URL.
// When the embedded player is unavailable (no source, libmpv load
// or open failure) the page falls back to the external player,
// which stays one click away in all states.
func (a *App) playerPage(id string) {
	bundle := ui.NewAsync(func() string { return id }, func(ctx context.Context, key string) (*playerBundle, error) {
		return a.fetchPlayerBundle(ctx, key)
	})
	playerSig := ui.NewSignal[*mpvplayer.Player](nil)
	snapSig := ui.NewSignal[*mpvplayer.Snapshot](nil)
	loadErr := ui.NewSignal("")
	seekSig := ui.NewSignal(0.0)
	volSig := ui.NewSignal(100.0)
	subSel := ui.NewSignal("-1")
	audSel := ui.NewSignal("")
	ctx := ui.Current()
	attempted := false
	watchesDone := false
	lastSaved := 0

	saveProgress := func(pos, dur int, finished bool) {
		go func() {
			_ = a.api.SetProgress(context.Background(), id, client.Progress{
				Position: pos, Duration: dur, Finished: finished,
			})
		}()
	}
	saveFromSnap := func(p *mpvplayer.Player) {
		snap := p.Snapshot()
		saveProgress(int(snap.Position.Seconds()), int(snap.Duration.Seconds()), snap.EOF)
	}
	closePlayer := func() {
		if p := playerSig.Peek(); p != nil {
			saveFromSnap(p)
			_ = p.Close()
			playerSig.Set(nil)
		}
	}
	external := func() {
		a.mutate(func() error {
			_, err := a.api.ExternalPlay(context.Background(), id, "")
			return err
		}, func(err error) {
			if err != nil {
				a.toast(a.errText(err))
			}
		})
	}
	ui.OnCleanup(closePlayer)

	ui.Column().Style(fill, s.Background(s.RGB(0, 0, 0))).Children(func() {
		ui.Errored(a.errorBox(), func() {
			ui.Loading(a.loadingBox(), func() {
				ui.Dynamic(func() {
					pb := bundle.Get()
					if pb == nil || pb.detail == nil || pb.detail.item == nil {
						ui.Text(func() string { return a.T("common.loading") }).Style(s.TextColor(s.RGB(255, 255, 255)))
						return
					}
					p := playerSig.Get()
					if p == nil && loadErr.Peek() == "" && !attempted {
						attempted = true
						ctx.Post(func() {
							a.openEmbedded(pb, playerSig, snapSig, loadErr, volSig, subSel, audSel)
						})
					}
					if p == nil {
						errText := loadErr.Get()
						ui.Column().Style(s.Gap(14), s.Padding(28), s.MaxWidth(560)).Children(func() {
							ui.Text(pb.detail.item.Title).Style(s.Of(s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(s.RGB(255, 255, 255))))
							if errText != "" {
								ui.Text(errText).Style(smallMuted)
							}
							ui.Text(func() string { return a.T("player.localNote") }).Style(s.TextColor(s.RGB(255, 255, 255)))
							ui.PrimaryButton(func() string { return a.T("player.openExternal") }).Label("Open external player").
								OnClick(external)
							ui.Button(func() string { return a.T("player.close") }).Label("Close").
								OnClick(func() { a.router.Back() })
						})
						return
					}
					if !watchesDone {
						watchesDone = true
						a.setupPlayerWatches(p, ctx, playerSig, snapSig, seekSig, volSig, subSel, audSel, saveProgress, &lastSaved)
					}
					ui.Column().Style(s.Gap(10), s.Padding(16), s.Grow(1)).Children(func() {
						ui.Box().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
							mpvplayer.View(p).Style(s.Size(s.Fill))
						})
						ui.Dynamic(func() {
							snapVal := mpvplayer.Snapshot{}
							if sp := snapSig.Get(); sp != nil {
								snapVal = *sp
							}
							a.embeddedControls(p, snapVal, seekSig, volSig, subSel, audSel, external, func() {
								closePlayer()
								if win := a.Window(); win != nil && win.IsFullScreen() {
									win.ToggleFullScreen()
								}
								a.router.Back()
							})
						})
					})
				})
			})
		})
	})
}

func (a *App) openEmbedded(pb *playerBundle, playerSig *ui.Signal[*mpvplayer.Player], snapSig *ui.Signal[*mpvplayer.Snapshot], loadErr *ui.Signal[string], volSig *ui.Signal[float64], subSel, audSel *ui.Signal[string]) {
	if !pb.embedded {
		loadErr.Set(a.T("player.localNote"))
		return
	}
	audioLangs, subLangs := preferredLangs(a.locale.Peek())
	p, err := mpvplayer.New(mpvplayer.Options{
		PreferredAudioLangs: audioLangs,
		PreferredSubLangs:   subLangs,
	})
	if err == nil {
		var startAt time.Duration
		if pb.detail.prog != nil && pb.detail.prog.Position != 0 {
			startAt = time.Duration(pb.detail.prog.Position) * time.Second
		}
		err = p.Open(pb.source, mpvplayer.OpenOptions{StartTime: startAt})
	}
	if err != nil {
		if p != nil {
			_ = p.Close()
		}
		loadErr.Set(err.Error())
		return
	}
	snap := p.Snapshot()
	if snap.Volume != 0 {
		volSig.Set(snap.Volume)
	}
	if snap.SubTrackID != 0 {
		subSel.Set(strconv.FormatInt(snap.SubTrackID, 10))
	}
	if snap.AudioTrackID != 0 {
		audSel.Set(strconv.FormatInt(snap.AudioTrackID, 10))
	}
	snapSig.Set(&snap)
	playerSig.Set(p)
}

func (a *App) setupPlayerWatches(p *mpvplayer.Player, ctx *ui.Context, playerSig *ui.Signal[*mpvplayer.Player], snapSig *ui.Signal[*mpvplayer.Snapshot], seekSig, volSig *ui.Signal[float64], subSel, audSel *ui.Signal[string], saveProgress func(int, int, bool), lastSaved *int) {
	subManual := false
	audManual := false
	syncing := false
	var tick func()
	tick = func() {
		if playerSig.Peek() != p {
			return
		}
		snap := p.Snapshot()
		snapSig.Set(&snap)
		if !subManual {
			syncing = true
			if snap.SubTrackID != 0 {
				subSel.Set(strconv.FormatInt(snap.SubTrackID, 10))
			} else {
				subSel.Set("-1")
			}
			syncing = false
		}
		if !audManual {
			target := snap.AudioTrackID
			if target == 0 {
				for _, t := range snap.Tracks {
					if t.Type == mpvplayer.TrackAudio {
						target = t.ID
						break
					}
				}
			}
			if target != 0 {
				syncing = true
				audSel.Set(strconv.FormatInt(target, 10))
				syncing = false
			}
		}
		pos := snap.Position.Seconds()
		if seekDiffers(seekSig.Peek(), pos) {
			seekSig.Set(pos)
		}
		if int(pos)/10 != *lastSaved/10 {
			*lastSaved = int(pos)
			saveProgress(int(pos), int(snap.Duration.Seconds()), false)
		}
		ctx.After(250*time.Millisecond, tick)
	}
	tick()

	ui.Watch(seekSig.Get, func(v, _ float64) {
		if seekDiffers(v, p.Snapshot().Position.Seconds()) {
			_ = p.Seek(time.Duration(v * float64(time.Second)))
		}
	})
	ui.Watch(volSig.Get, func(v, _ float64) {
		_ = p.SetVolume(v)
	})
	ui.Watch(subSel.Get, func(v, _ string) {
		if syncing {
			return
		}
		subManual = true
		if v == "-1" {
			_ = p.DisableSubtitleTrack()
			return
		}
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			_ = p.SelectSubtitleTrack(id)
		}
	})
	ui.Watch(audSel.Get, func(v, _ string) {
		if syncing {
			return
		}
		audManual = true
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			_ = p.SelectAudioTrack(id)
		}
	})
}

var speedSteps = []float64{0.5, 1, 1.25, 1.5, 2}

func (a *App) embeddedControls(p *mpvplayer.Player, snap mpvplayer.Snapshot, seekSig, volSig *ui.Signal[float64], subSel, audSel *ui.Signal[string], external, closeAll func()) {
	white := s.TextColor(s.RGB(255, 255, 255))
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Button(func() string {
				if snap.Paused {
					return a.T("player.play")
				}
				return a.T("player.pause")
			}).Label("Play/Pause").OnClick(func() {
				if p.Snapshot().Paused {
					_ = p.Play()
				} else {
					_ = p.Pause()
				}
			})
			ui.Slider(seekSig, 0, max(snap.Duration.Seconds(), 0.001)).Label("Position").Style(s.Grow(1))
			ui.Text(clock(int(snap.Position.Seconds())) + " / " + clock(int(snap.Duration.Seconds()))).Style(white)
			ui.Slider(volSig, 0, 100).Label("Volume").Style(s.Width(90))
			ui.Button(func() string {
				if snap.Muted {
					return a.T("player.unmute")
				}
				return a.T("player.mute")
			}).Label("Mute").OnClick(func() { _ = p.SetMuted(!p.Snapshot().Muted) })
			ui.Button(fmt.Sprintf("%.2fx", snap.Speed)).Label("Speed").OnClick(func() {
				next := 1.0
				for i, step := range speedSteps {
					if step == p.Snapshot().Speed {
						next = speedSteps[(i+1)%len(speedSteps)]
					}
				}
				_ = p.SetSpeed(next)
			})
			if a.Window() != nil {
				ui.Button(func() string { return a.T("player.fullscreen") }).Label("Fullscreen").
					OnClick(func() {
						if win := a.Window(); win != nil {
							win.ToggleFullScreen()
						}
					})
			}
		})
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
			if snap.Buffering {
				ui.Text(func() string { return a.T("player.buffering") }).Style(white)
			}
			subs := []mpvplayer.Track{}
			auds := []mpvplayer.Track{}
			for _, t := range snap.Tracks {
				switch t.Type {
				case mpvplayer.TrackSub:
					subs = append(subs, t)
				case mpvplayer.TrackAudio:
					auds = append(auds, t)
				}
			}
			if len(subs) != 0 {
				options := make([]string, 0, 1+len(subs))
				options = append(options, "-1")
				for _, t := range subs {
					options = append(options, strconv.FormatInt(t.ID, 10))
				}
				ui.SelectNamed(subSel, options, func(v string) string {
					if v == "-1" {
						return a.T("player.subOff")
					}
					for _, t := range subs {
						if strconv.FormatInt(t.ID, 10) == v {
							return trackLabel(t)
						}
					}
					return v
				}).Label("Subtitle track")
			}
			if len(auds) != 0 {
				options := make([]string, 0, len(auds))
				for _, t := range auds {
					options = append(options, strconv.FormatInt(t.ID, 10))
				}
				ui.SelectNamed(audSel, options, func(v string) string {
					for _, t := range auds {
						if strconv.FormatInt(t.ID, 10) == v {
							return trackLabel(t)
						}
					}
					return v
				}).Label("Audio track")
			}
			if len(snap.Chapters) != 0 {
				ui.Button(func() string { return a.T("player.prevChapter") }).Label("Previous chapter").
					OnClick(func() { _ = p.PrevChapter() })
				ui.Button(func() string { return a.T("player.nextChapter") }).Label("Next chapter").
					OnClick(func() { _ = p.NextChapter() })
			}
			ui.Button(func() string { return a.T("player.openExternal") }).Label("Open external player").
				OnClick(external)
			ui.Button(func() string { return a.T("player.close") }).Label("Close").OnClick(closeAll)
		})
	})
}
