package service

import (
	"context"
	"strings"
)

// buildSnapshot recursively reads the directory tree starting at rootPath
// and returns a tree of FSNode objects. Directories that cannot be read
// are skipped (their subtree is absent from the tree) and reported in
// failedDirs so later stages (missing-item reconciliation) never treat
// their contents as deleted. A failure to read the root itself is an error.
func (imp *Importer) buildSnapshot(ctx context.Context, rootPath string) (*FSNode, []string, error) {
	var failedDirs []string
	node, err := imp.buildSnapshotRecursive(ctx, rootPath, &failedDirs)
	if err != nil {
		return nil, nil, err
	}
	return node, failedDirs, nil
}

func (imp *Importer) buildSnapshotRecursive(ctx context.Context, dirPath string, failedDirs *[]string) (*FSNode, error) {
	entries, err := imp.fs.ReadDir(ctx, dirPath)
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

	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fullPath := imp.fs.Join(dirPath, entry.Name)

		if entry.IsDir {
			childNode, err := imp.buildSnapshotRecursive(ctx, fullPath, failedDirs)
			if err != nil {
				// Skip directories we can't read, but remember them:
				// their contents must not be reconciled as missing.
				*failedDirs = append(*failedDirs, fullPath)
				continue
			}
			node.Children = append(node.Children, childNode)
		} else {
			nodeKind := imp.classifyNodeFile(entry.Name)
			fileNode := &FSNode{
				Path:  fullPath,
				Name:  entry.Name,
				Kind:  nodeKind,
				IsDir: false,
			}
			node.Children = append(node.Children, fileNode)
		}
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
