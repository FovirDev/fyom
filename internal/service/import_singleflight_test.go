package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/fyom-org/fyom/internal/repository"
)

func TestBeginLibraryImport_SingleFlight(t *testing.T) {
	const libID = "test-singleflight-lib"
	ctx := context.Background()

	_, cleanup1, started1 := beginLibraryImport(ctx, libID)
	if !started1 {
		t.Fatal("first begin should start")
	}

	_, _, started2 := beginLibraryImport(ctx, libID)
	if started2 {
		t.Fatal("second begin for the same library must not start")
	}

	_, cleanupOther, startedOther := beginLibraryImport(ctx, libID+"-other")
	if !startedOther {
		t.Fatal("a different library must start independently")
	}
	cleanupOther()

	cleanup1()

	_, cleanup3, started3 := beginLibraryImport(ctx, libID)
	if !started3 {
		t.Fatal("begin after cleanup should start again")
	}
	cleanup3()

	// Empty library ID skips registration entirely.
	_, cleanupA, okA := beginLibraryImport(ctx, "")
	_, cleanupB, okB := beginLibraryImport(ctx, "")
	if !okA || !okB {
		t.Fatal("empty library ID must always start")
	}
	cleanupA()
	cleanupB()
}

// Regression: a second scan for a library with an in-flight import is
// rejected at the importer layer (ErrImportAlreadyRunning) on both the
// async and sync entry points, and the slot frees up when the first
// run finishes.
func TestImporter_SecondImportRejectedWhileRunning(t *testing.T) {
	root := buildFixtureLibrary(t)
	db := openImporterTestDB(t)
	lib := createImporterTestLibrary(t, db, root)

	fs := &blockingImportFS{
		ImportFS: NewLocalImportFS(),
		root:     root,
		entered:  make(chan struct{}),
		release:  make(chan struct{}),
	}
	released := false
	defer func() {
		if !released {
			close(fs.release)
		}
	}()

	mediaRepo := repository.NewMediaRepository(db)
	jobRepo := repository.NewImportJobRepository(db)
	importer := NewImporter(fs, "local", db, mediaRepo, jobRepo)
	importer.SetLibraryID(lib.ID)

	ctx := context.Background()
	job, err := importer.ImportRequest(ctx, root)
	if err != nil {
		t.Fatalf("first ImportRequest failed: %v", err)
	}

	select {
	case <-fs.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first import never reached the blocked snapshot read")
	}

	// Concurrent attempts go through fresh Importer instances, mirroring
	// production (one importer per trigger) — a shared instance would race
	// on its mutable fields and is not a supported usage.
	imp2 := NewImporter(fs, "local", db, mediaRepo, jobRepo)
	imp2.SetLibraryID(lib.ID)
	if _, err := imp2.ImportRequest(ctx, root); !errors.Is(err, ErrImportAlreadyRunning) {
		t.Fatalf("second ImportRequest error = %v, want ErrImportAlreadyRunning", err)
	}
	imp3 := NewImporter(fs, "local", db, mediaRepo, jobRepo)
	if _, err := imp3.ImportLibrary(ctx, lib.ID); !errors.Is(err, ErrImportAlreadyRunning) {
		t.Fatalf("concurrent ImportLibrary error = %v, want ErrImportAlreadyRunning", err)
	}

	close(fs.release)
	released = true

	deadline := time.Now().Add(10 * time.Second)
	for {
		final, err := jobRepo.Get(ctx, job.ID)
		if err != nil {
			t.Fatalf("Get job failed: %v", err)
		}
		if final.Status == "done" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("first import did not finish, status=%q stage=%q", final.Status, final.Stage)
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Slot freed: a fresh synchronous import now runs to completion.
	// (Fresh instance again: the first run's goroutine may still be
	// unwinding after publishing the done status.)
	if _, err := imp3.ImportLibrary(ctx, lib.ID); err != nil {
		t.Fatalf("ImportLibrary after first run finished: %v", err)
	}
}
