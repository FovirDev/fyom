package service

import (
	"context"
	"strings"
	"sync"
)

// snapshotConcurrency bounds how many directory reads run at once
// while building the filesystem tree.
const snapshotConcurrency = 8

type snapshotState struct {
	sem        chan struct{}
	mu         sync.Mutex
	failedDirs []string
}

// buildSnapshot recursively reads the directory tree starting at rootPath
// and returns a tree of FSNode objects. Sibling directories are read
// concurrently (bounded by snapshotConcurrency); children keep ReadDir
// order. Directories that cannot be read are skipped (their subtree is
// absent from the tree) and reported in failedDirs so later stages
// (missing-item reconciliation) never treat their contents as deleted.
// A failure to read the root itself is an error.
func (imp *Importer) buildSnapshot(ctx context.Context, rootPath string) (*FSNode, []string, error) {
	state := &snapshotState{sem: make(chan struct{}, snapshotConcurrency)}
	node, err := imp.buildSnapshotRecursive(ctx, rootPath, state)
	if err != nil {
		return nil, nil, err
	}
	return node, state.failedDirs, nil
}

func (imp *Importer) buildSnapshotRecursive(ctx context.Context, dirPath string, state *snapshotState) (*FSNode, error) {
	// Bound concurrent ReadDir calls across the whole walk. The slot is
	// held only for the read itself — never while waiting on children —
	// so deep trees cannot deadlock against the semaphore.
	select {
	case state.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	entries, err := imp.fs.ReadDir(ctx, dirPath)
	<-state.sem
	if err != nil {
		return nil, err
	}

	node := &FSNode{
		Path:     dirPath,
		Name:     baseName(dirPath),
		Kind:     ImportNodeDir,
		IsDir:    true,
		Children: make([]*FSNode, 0, len(entries)),
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	type dirResult struct {
		node   *FSNode
		failed bool
	}
	results := make([]*dirResult, len(entries))
	var wg sync.WaitGroup
	for i, entry := range entries {
		if !entry.IsDir {
			continue
		}
		fullPath := imp.fs.Join(dirPath, entry.Name)
		wg.Add(1)
		go func(idx int, path string) {
			defer wg.Done()
			childNode, err := imp.buildSnapshotRecursive(ctx, path, state)
			if err != nil {
				if ctx.Err() == nil {
					state.mu.Lock()
					state.failedDirs = append(state.failedDirs, path)
					state.mu.Unlock()
				}
				results[idx] = &dirResult{failed: true}
				return
			}
			results[idx] = &dirResult{node: childNode}
		}(i, fullPath)
	}
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	for i, entry := range entries {
		fullPath := imp.fs.Join(dirPath, entry.Name)
		if entry.IsDir {
			if r := results[i]; r != nil && !r.failed {
				node.Children = append(node.Children, r.node)
			}
			continue
		}
		node.Children = append(node.Children, &FSNode{
			Path:  fullPath,
			Name:  entry.Name,
			Kind:  imp.classifyNodeFile(entry.Name),
			IsDir: false,
		})
	}
	return node, nil
}

// classifyNodeFile determines the ImportNodeKind for a file based on its extension.
func (imp *Importer) classifyNodeFile(name string) ImportNodeKind {
	ext := ""
	if idx := strings.LastIndex(name, "."); idx >= 0 {
		ext = strings.ToLower(name[idx:])
	}

	switch ext {
	case ".nfo":
		return ImportNodeNFO
	case ".jpg", ".jpeg", ".png", ".gif", ".bmp", ".webp":
		return ImportNodeImage
	case ".srt", ".sub", ".ass", ".ssa", ".vtt":
		return ImportNodeSubtitle
	default:
		if videoExtensions[ext] {
			return ImportNodeVideo
		}
		return ImportNodeOther
	}
}
