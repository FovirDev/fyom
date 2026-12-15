package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

// activeImports tracks the cancel func of every in-flight async import,
// keyed by library ID. It exists so that deleting a library can stop the
// import that is still writing items for it; without it runImport would run
// on a detached context until it finished and resurrect media items for a
// library that no longer exists (media_items.library_id has no FK).
var activeImports = struct {
	sync.Mutex
	byLibrary map[string]*runningImport
}{byLibrary: make(map[string]*runningImport)}

type runningImport struct {
	id     int64
	cancel context.CancelFunc
	done   chan struct{}
}

var importRunSeq atomic.Int64

// ErrImportAlreadyRunning is returned when a scan is requested for a
// library that already has one in flight. The importer is
// single-flight per library at this layer (the HTTP/scheduler
// coordinator gates earlier with its own 409/skip); registering a
// second run would also break delete-time cancellation, which tracks
// exactly one run per library here.
var ErrImportAlreadyRunning = errors.New("import already running for library")

// beginLibraryImport derives a cancellable context for an import and
// registers it under libraryID as the library's single active run.
// started=false means a run is already active and nothing was
// registered. The returned cleanup func must be called when the run
// ends; it unregisters the run (only if it is still the registered
// one), cancels its context, and closes the run's done channel.
// An empty libraryID skips registration (legacy callers/tests) and
// always starts.
func beginLibraryImport(parent context.Context, libraryID string) (runCtx context.Context, cleanup func(), started bool) {
	ctx, cancel := context.WithCancel(parent)
	if libraryID == "" {
		return ctx, cancel, true
	}
	activeImports.Lock()
	if activeImports.byLibrary[libraryID] != nil {
		activeImports.Unlock()
		cancel()
		return nil, nil, false
	}
	run := &runningImport{
		id:     importRunSeq.Add(1),
		cancel: cancel,
		done:   make(chan struct{}),
	}
	activeImports.byLibrary[libraryID] = run
	activeImports.Unlock()

	cleanup = func() {
		activeImports.Lock()
		if current := activeImports.byLibrary[libraryID]; current != nil && current.id == run.id {
			delete(activeImports.byLibrary, libraryID)
		}
		activeImports.Unlock()
		cancel()
		close(run.done)
	}
	return ctx, cleanup, true
}

// CancelLibraryImport stops the in-flight async import for libraryID, if
// any, without waiting for it to notice. Reports whether one was cancelled.
func CancelLibraryImport(libraryID string) bool {
	activeImports.Lock()
	run := activeImports.byLibrary[libraryID]
	activeImports.Unlock()

	if run == nil {
		return false
	}
	run.cancel()
	return true
}

// CancelLibraryImportAndWait is CancelLibraryImport plus a bounded wait
// for the import goroutine to actually stop, so a caller deleting the
// library cannot race a last in-flight candidate write. Returns false when
// no import was running or when the wait timed out.
func CancelLibraryImportAndWait(libraryID string, timeout time.Duration) bool {
	activeImports.Lock()
	run := activeImports.byLibrary[libraryID]
	activeImports.Unlock()

	if run == nil {
		return false
	}
	run.cancel()
	if timeout <= 0 {
		return false
	}
	select {
	case <-run.done:
		return true
	case <-time.After(timeout):
		return false
	}
}
