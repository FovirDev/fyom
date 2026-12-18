package service

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/provider"
)

// S3ImportFS implements ImportFS for S3-compatible object storage.
//
// The whole prefix is listed once (lazily, on first use) into an
// in-memory index; ReadDir/Exists/Stat are then served from memory
// instead of one ListObjects/HEAD request per directory or file. A
// scan already materializes the full tree, so holding the key index
// costs little and keeps the imported view consistent. Open still
// fetches objects individually (only NFO files are read).
type S3ImportFS struct {
	client *s3.Client
	bucket string
	prefix string // root prefix for this import (e.g. "Shows/")

	mu       sync.Mutex
	index    map[string]s3ObjectMeta
	children map[string][]DirEntry
	loaded   bool
}

type s3ObjectMeta struct {
	modTime time.Time
	size    int64
	etag    string
}

// NewS3ImportFS creates an S3-backed ImportFS.
// prefix is the S3 key prefix that acts as the "root directory" for the import.
// It must end with "/" — added automatically if missing.
func NewS3ImportFS(ctx context.Context, rec *model.ProviderRecord, prefix string) (*S3ImportFS, error) {
	cfgData, err := provider.ParseS3Config(rec.Config)
	if err != nil {
		return nil, fmt.Errorf("parse S3 config: %w", err)
	}

	awsCfg, err := config.LoadDefaultConfig(ctx,
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			cfgData.AccessKeyID, cfgData.SecretAccessKey, cfgData.SessionToken,
		)),
		config.WithRegion(cfgData.Region),
	)
	if err != nil {
		return nil, fmt.Errorf("load AWS config: %w", err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if cfgData.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfgData.Endpoint)
		}
		o.UsePathStyle = cfgData.UsePathStyle()
	})

	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}

	return &S3ImportFS{
		client: client,
		bucket: cfgData.Bucket,
		prefix: prefix,
	}, nil
}

// s3FullKey converts a logical path (relative to the import root) to a full S3 key.
func (fs *S3ImportFS) s3FullKey(logicalPath string) string {
	logicalPath = strings.TrimPrefix(logicalPath, "/")
	return fs.prefix + logicalPath
}

// ensureIndex loads the full key index for the import prefix on first
// use. Concurrent snapshot goroutines share a single listing; a
// failed load is not cached, so the next call retries.
func (fs *S3ImportFS) ensureIndex(ctx context.Context) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if fs.loaded {
		return nil
	}

	index := make(map[string]s3ObjectMeta)
	paginator := s3.NewListObjectsV2Paginator(fs.client, &s3.ListObjectsV2Input{
		Bucket: aws.String(fs.bucket),
		Prefix: aws.String(fs.prefix),
	})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return fmt.Errorf("list S3 objects: %w", err)
		}
		for _, obj := range page.Contents {
			if obj.Key == nil {
				continue
			}
			meta := s3ObjectMeta{}
			if obj.LastModified != nil {
				meta.modTime = *obj.LastModified
			}
			if obj.Size != nil {
				meta.size = *obj.Size
			}
			if obj.ETag != nil {
				meta.etag = *obj.ETag
			}
			index[*obj.Key] = meta
		}
	}

	fs.index = index
	fs.children = buildS3ChildrenIndex(index, fs.prefix)
	fs.loaded = true
	return nil
}

// buildS3ChildrenIndex derives per-directory sorted entry lists from
// the flat key index. Directory keys are the parent prefixes (with
// trailing "/"); every ancestor within rootPrefix gets a directory
// entry. Pure function for testability.
func buildS3ChildrenIndex(index map[string]s3ObjectMeta, rootPrefix string) map[string][]DirEntry {
	sets := make(map[string]map[string]DirEntry)
	add := func(dirPrefix, name string, isDir bool) {
		m := sets[dirPrefix]
		if m == nil {
			m = make(map[string]DirEntry)
			sets[dirPrefix] = m
		}
		if _, ok := m[name]; !ok {
			m[name] = DirEntry{Name: name, IsDir: isDir}
		}
	}
	for key := range index {
		if key == rootPrefix {
			continue
		}
		slash := strings.LastIndex(key, "/")
		parent := ""
		fileName := key
		if slash >= 0 {
			parent = key[:slash+1]
			fileName = key[slash+1:]
		}
		if fileName != "" {
			add(parent, fileName, false)
		}
		for p := parent; len(p) > len(rootPrefix); {
			trimmed := strings.TrimSuffix(p, "/")
			idx := strings.LastIndex(trimmed, "/")
			parentPrefix := ""
			if idx >= 0 {
				parentPrefix = trimmed[:idx+1]
			}
			add(parentPrefix, trimmed[idx+1:], true)
			p = parentPrefix
		}
	}

	out := make(map[string][]DirEntry, len(sets))
	for dp, m := range sets {
		entries := make([]DirEntry, 0, len(m))
		for _, e := range m {
			entries = append(entries, e)
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
		out[dp] = entries
	}
	return out
}

// ReadDir returns a sorted list of directory entries for the given S3
// prefix, served from the loaded index.
func (fs *S3ImportFS) ReadDir(ctx context.Context, dir string) ([]DirEntry, error) {
	if err := fs.ensureIndex(ctx); err != nil {
		return nil, err
	}
	prefix := fs.s3FullKey(dir)
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	entries := fs.children[prefix]
	out := make([]DirEntry, len(entries))
	copy(out, entries)
	return out, nil
}

// Open downloads the named object from S3 and returns its body as a ReadCloser.
func (fs *S3ImportFS) Open(ctx context.Context, name string) (io.ReadCloser, error) {
	key := fs.s3FullKey(name)
	resp, err := fs.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(fs.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, fmt.Errorf("get S3 object %s: %w", key, err)
	}
	return resp.Body, nil
}

// Exists reports whether the named object (or a directory prefix)
// exists in the loaded index.
func (fs *S3ImportFS) Exists(ctx context.Context, name string) bool {
	if err := fs.ensureIndex(ctx); err != nil {
		return false
	}
	key := fs.s3FullKey(name)
	if _, ok := fs.index[key]; ok {
		return true
	}
	_, isDir := fs.children[key+"/"]
	return isDir
}

// Stat returns the object's last-modified time, size, and ETag from
// the loaded index; ok=false when absent or the index failed to load.
func (fs *S3ImportFS) Stat(ctx context.Context, name string) (FileStat, bool) {
	if err := fs.ensureIndex(ctx); err != nil {
		return FileStat{}, false
	}
	meta, ok := fs.index[fs.s3FullKey(name)]
	if !ok {
		return FileStat{}, false
	}
	return FileStat{ModTime: meta.modTime, Size: meta.size, ETag: meta.etag}, true
}

// Join joins any number of path elements into a single forward-slash-separated path.
func (fs *S3ImportFS) Join(elem ...string) string {
	joined := strings.Join(elem, "/")
	// Replace double slashes (but not :// in URLs)
	for strings.Contains(joined, "//") {
		joined = strings.ReplaceAll(joined, "//", "/")
	}
	return joined
}
