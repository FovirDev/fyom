package desktopui

import (
	"context"
	"sync"

	"github.com/egoist/mygo/ui"
)

// imageCache deduplicates poster/backdrop decoding: one fetch and one
// GPU bitmap per URL for the life of the window, shared by every cell
// showing it. Bitmaps are never released per-cell; the OS reclaims
// them at window close.
type imageCache struct {
	mu       sync.Mutex
	entries  map[string]*ui.Bitmap
	inflight map[string]bool
	waiters  map[string][]*ui.Signal[*ui.Bitmap]
}

func newImageCache() *imageCache {
	return &imageCache{
		entries:  make(map[string]*ui.Bitmap),
		inflight: make(map[string]bool),
		waiters:  make(map[string][]*ui.Signal[*ui.Bitmap]),
	}
}

// bitmapFor returns a signal that fills in once the image at url has
// been fetched and decoded (downscaled to maxSide). post delivers the
// result to the UI thread; fetch runs on a goroutine.
func (c *imageCache) bitmapFor(url string, maxSide int, post func(func()), fetch func() ([]byte, error)) *ui.Signal[*ui.Bitmap] {
	c.mu.Lock()
	if bmp, ok := c.entries[url]; ok {
		c.mu.Unlock()
		return ui.NewSignal(bmp)
	}
	sig := ui.NewSignal[*ui.Bitmap](nil)
	c.waiters[url] = append(c.waiters[url], sig)
	if c.inflight[url] {
		c.mu.Unlock()
		return sig
	}
	c.inflight[url] = true
	c.mu.Unlock()

	go func() {
		data, err := fetch()
		var bmp *ui.Bitmap
		if err == nil {
			bmp, err = ui.DecodeBitmapScaled(data, maxSide)
			if err != nil {
				bmp = nil
			}
		}
		post(func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			if bmp != nil {
				c.entries[url] = bmp
			}
			pending := c.waiters[url]
			delete(c.waiters, url)
			delete(c.inflight, url)
			for _, w := range pending {
				w.Set(bmp)
			}
		})
	}()
	return sig
}

// posterSignal resolves a presigned poster/backdrop URL to a bitmap
// signal through the API client.
func (a *App) posterSignal(url string, maxSide int) *ui.Signal[*ui.Bitmap] {
	if url == "" {
		return ui.NewSignal[*ui.Bitmap](nil)
	}
	post := ui.Current().Post
	return a.images.bitmapFor(url, maxSide, post, func() ([]byte, error) {
		return a.api.FetchBytes(context.Background(), url)
	})
}
