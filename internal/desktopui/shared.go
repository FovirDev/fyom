package desktopui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom/fyom/internal/client"
)

// atLeast reports whether n is at least threshold, without relational
// operators (kept for simple guard clauses).
func atLeast(n, threshold int) bool {
	for i := 0; i != threshold; i++ {
		if i == n {
			return false
		}
	}
	return true
}

// clock renders seconds as m:ss or h:mm:ss.
func clock(total int) string {
	if total >= 1 {
		h := total / 3600
		m := (total % 3600) / 60
		sec := total % 60
		if h >= 1 {
			return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
		}
		return fmt.Sprintf("%d:%02d", m, sec)
	}
	return "0:00"
}

// progressPercent returns watched percent 0–100 (0 when unknown).
func progressPercent(pos, dur int) int {
	if dur >= 1 && pos >= 1 {
		return min(pos*100/dur, 100)
	}
	return 0
}

// yearText renders the item year or "".
func yearText(item *client.MediaItem) string {
	if item == nil || item.Year == nil {
		return ""
	}
	return fmt.Sprint(*item.Year)
}

// metaLine joins year, type and duration for compact display.
func (a *App) metaLine(item *client.MediaItem) string {
	return a.metaLineMode(item, true)
}

// cardMetaLine joins year and type only, for Library/Home cards
// (no duration on cards; detail and player pages keep it via metaLine).
func (a *App) cardMetaLine(item *client.MediaItem) string {
	return a.metaLineMode(item, false)
}

func (a *App) metaLineMode(item *client.MediaItem, includeDuration bool) string {
	parts := []string{}
	if y := yearText(item); y != "" {
		parts = append(parts, y)
	}
	switch item.Type {
	case "movie":
		parts = append(parts, a.T("library.typeMovie"))
	case "show":
		parts = append(parts, a.T("library.typeShow"))
	case "episode":
		parts = append(parts, a.T("detail.episodes"))
	}
	if includeDuration && item.Duration != nil && *item.Duration != 0 {
		// Catalog duration is runtime in minutes (NFO).
		parts = append(parts, clock(*item.Duration*60))
	}
	return strings.Join(parts, " · ")
}

var posterBox = s.Of(s.Radius(8), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))

// posterView shows a presigned poster/backdrop, with a muted
// placeholder until the bitmap arrives. maxSide bounds the decode.
func (a *App) posterView(url string, maxSide int, width, height s.Length) {
	sig := a.posterSignal(url, maxSide)
	ui.Box().Style(posterBox, s.Width(width), s.Height(height)).PassThrough(true).Children(func() {
		ui.Dynamic(func() {
			if bmp := sig.Get(); bmp != nil {
				// PassThrough: the image must not swallow presses, or
				// grid cells showing it can never be clicked/activated.
				ui.Image(bmp).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill)).PassThrough(true)
			}
		})
	})
}

// mediaCell is a grid cell: poster, title, meta line, status badge.
func (a *App) mediaCell(item client.MediaItem) {
	m := item
	ui.Column().Style(s.Gap(6), s.MinWidth(0)).Children(func() {
		a.posterView(m.Poster(), 480, 150, 225)
		ui.Text(m.Title).Style(s.FontSize(13), s.FontWeight(s.Bold), s.MaxLines(1))
		ui.Text(a.cardMetaLine(&m)).Style(smallMuted)
		if st := m.UserStatus; st != "" && st != "none" {
			ui.Text(a.T("status." + st)).Style(smallMuted)
		}
	})
}

// progressBar renders position/duration as a thin bar plus clock text.
func (a *App) progressBar(pos, dur int) {
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Grow(1), s.Height(5), s.Radius(3), s.Background(s.Palette.Border)).Children(func() {
			ui.Box().Style(s.Height(5), s.Radius(3), s.Background(s.Palette.Accent),
				s.Width(s.Percent(float32(progressPercent(pos, dur)))))
		})
		ui.Text(clock(pos) + " / " + clock(dur)).Style(smallMuted)
	})
}

// loadingBox and errorBox are the Loading/Errored fallbacks.
func (a *App) loadingBox() func() {
	return func() {
		ui.Text(func() string { return a.T("common.loading") }).Style(muted)
	}
}

func (a *App) errorBox() func(error, func()) {
	return func(err error, reset func()) {
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(a.errText(err)).Style(errorStyle)
			ui.Button(func() string { return a.T("common.retry") }).OnClick(reset)
		})
	}
}
