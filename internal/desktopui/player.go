package desktopui

import (
	"context"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
	"github.com/fyom/fyom/internal/client"
)

// playerPage plays media: streamed (absolute URL) sources play in the
// native ui.Video; local sources use the external player, since the
// local provider only issues relative presigned paths and desktop
// mode binds no TCP listener.
func (a *App) playerPage(id string) {
	bundle := ui.NewAsync(func() string { return id }, func(ctx context.Context, key string) (*detailBundle, error) {
		return a.fetchBundle(ctx, key)
	})
	player := ui.NewSignal[*ui.VideoPlayer](nil)
	openErr := ui.NewSignal("")
	opening := ui.NewSignal(false)
	seek := ui.NewSignal(0.0)
	lastSaved := 0

	saveProgress := func(pos, dur int, finished bool) {
		go func() {
			_ = a.api.SetProgress(context.Background(), id, client.Progress{
				Position: pos, Duration: dur, Finished: finished,
			})
		}()
	}

	ui.Column().Style(fill, s.Background(s.RGB(0, 0, 0))).Children(func() {
		ui.Errored(a.errorBox(), func() {
			ui.Loading(a.loadingBox(), func() {
				ui.Dynamic(func() {
					b := bundle.Get()
					if b == nil || b.item == nil {
						ui.Text(func() string { return a.T("common.loading") }).Style(s.TextColor(s.RGB(255, 255, 255)))
						return
					}
					a.playerBody(b, id, player, openErr, opening, seek, &lastSaved, saveProgress)
				})
			})
		})
	})
}

func (a *App) playerBody(b *detailBundle, id string, player *ui.Signal[*ui.VideoPlayer], openErr *ui.Signal[string], opening *ui.Signal[bool], seek *ui.Signal[float64], lastSaved *int, saveProgress func(int, int, bool)) {
	item := b.item
	stream := item.Stream()
	white := s.TextColor(s.RGB(255, 255, 255))

	closePlayer := func() {
		if p := player.Peek(); p != nil {
			saveProgress(int(p.Position().Seconds()), int(p.Duration().Seconds()), p.Ended())
			p.Close()
			player.Set(nil)
		}
		if win := a.Window(); win != nil && win.IsFullScreen() {
			win.ToggleFullScreen()
		}
		a.router.Back()
	}

	if !isAbsoluteURL(stream) {
		ui.Column().Style(s.Gap(14), s.Padding(28), s.MaxWidth(560)).Children(func() {
			ui.Text(item.Title).Style(s.Of(s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(s.RGB(255, 255, 255))))
			ui.Text(func() string { return a.T("player.localNote") }).Style(white)
			ui.PrimaryButton(func() string { return a.T("player.openExternal") }).Label("Open external player").
				OnClick(func() {
					a.mutate(func() error {
						_, err := a.api.ExternalPlay(context.Background(), id, "")
						return err
					}, func(err error) {
						if err != nil {
							a.toast(a.errText(err))
						}
					})
				})
			ui.Button(func() string { return a.T("player.close") }).Label("Close").OnClick(func() { a.router.Back() })
		})
		return
	}

	if player.Peek() == nil && !opening.Peek() && openErr.Peek() == "" {
		opening.Set(true)
		post := ui.Current().Post
		go func() {
			p, err := video.OpenURL(stream)
			post(func() {
				opening.Set(false)
				if err != nil {
					openErr.Set(err.Error())
					return
				}
				if b.prog != nil && b.prog.Position != 0 {
					p.Seek(time.Duration(b.prog.Position) * time.Second)
				}
				player.Set(p)
			})
		}()
	}

	ui.Column().Style(s.Gap(10), s.Padding(16), s.Grow(1)).Children(func() {
		ui.Dynamic(func() {
			p := player.Get()
			if openErr.Get() != "" {
				ui.Text(openErr.Get()).Style(errorStyle)
				return
			}
			if p == nil {
				ui.Text(func() string { return a.T("player.buffering") }).Style(white)
				return
			}
			a.nativePlayer(p, seek, lastSaved, saveProgress, closePlayer)
		})
	})
}

func (a *App) nativePlayer(p *ui.VideoPlayer, seek *ui.Signal[float64], lastSaved *int, saveProgress func(int, int, bool), closePlayer func()) {
	white := s.TextColor(s.RGB(255, 255, 255))
	mutedSig := ui.NewSignal(false)
	ui.Watch(func() float64 { return p.Position().Seconds() }, func(v, _ float64) {
		seek.Set(v)
		// Save roughly every 10 seconds of playback (decade change).
		if int(v)/10 != *lastSaved/10 {
			*lastSaved = int(v)
			saveProgress(int(v), int(p.Duration().Seconds()), false)
		}
	})
	ui.Watch(seek.Get, func(v, _ float64) {
		diff := v - p.Position().Seconds()
		switch int(math.Abs(diff) * 10) {
		case 0, 1, 2, 3:
		default:
			p.Seek(time.Duration(v * float64(time.Second)))
		}
	})
	ui.Box().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Video(p).Fit(ui.Contain).Label("Player").Style(s.Width(s.Fill), s.Height(s.Fill))
		ui.Text(func() string {
			switch {
			case p.Err() != nil:
				return p.Err().Error()
			case !p.Ready() || p.Buffering():
				return a.T("player.buffering")
			}
			return ""
		}).Style(s.Position(s.Absolute), s.Top(12), s.Left(12), white)
	})
	ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Button(func() string {
			if p.IsPlaying() {
				return a.T("player.pause")
			}
			return a.T("player.play")
		}).Label("Play/Pause").OnClick(func() {
			if p.Playing() {
				p.Pause()
				saveProgress(int(p.Position().Seconds()), int(p.Duration().Seconds()), false)
			} else {
				p.Play()
			}
		})
		ui.Dynamic(func() {
			ui.Slider(seek, 0, max(p.Duration().Seconds(), 0.001)).Label("Position").Style(s.Grow(1))
		})
		ui.Text(func() string {
			return clock(int(p.Position().Seconds())) + " / " + clock(int(p.Duration().Seconds()))
		}).Style(white)
		ui.Button(func() string {
			if mutedSig.Get() {
				return a.T("player.unmute")
			}
			return a.T("player.mute")
		}).Label("Mute").OnClick(func() {
			mutedSig.Set(!mutedSig.Peek())
			p.SetMuted(mutedSig.Peek())
		})
		if a.Window() != nil {
			ui.Button(func() string { return a.T("player.fullscreen") }).Label("Fullscreen").
				OnClick(func() {
					if win := a.Window(); win != nil {
						win.ToggleFullScreen()
					}
				})
		}
		ui.Button(func() string { return a.T("player.close") }).Label("Close").OnClick(closePlayer)
	})
	ui.OnCleanup(func() {
		if p != nil {
			saveProgress(int(p.Position().Seconds()), int(p.Duration().Seconds()), p.Ended())
			p.Close()
		}
	})
}
