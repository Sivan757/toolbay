package cas

import (
	"archive/zip"
	"bytes"
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Sivan757/toolbay/internal/errcode"
)

const (
	MaxZipFiles        = 200
	MaxZipTotalBytes   = 20 * 1024 * 1024
	MaxHTMLBytes       = 10 * 1024 * 1024
	defaultCacheBytes  = 16 * 1024 * 1024
	defaultCacheMaxObj = 2 * 1024 * 1024
)

// FileEntry records one CAS-backed file inside a version manifest.
type FileEntry struct {
	Hash string `json:"hash"`
	Size int64  `json:"size"`
}

// IngestResult summarizes an ingested HTML or ZIP bundle.
type IngestResult struct {
	EntryFile  string               `json:"entry_file"`
	BundleHash string               `json:"bundle_hash"`
	FileCount  int                  `json:"file_count"`
	TotalBytes int64                `json:"total_bytes"`
	Manifest   map[string]FileEntry `json:"manifest"`
	TextBlobs  map[string][]byte    `json:"-"`
}

// StorageStats summarizes blob counts and disk usage inside a CAS store.
type StorageStats struct {
	BlobCount  int   `json:"blob_count"`
	TotalBytes int64 `json:"total_bytes"`
}

// GCResult summarizes one orphan garbage collection pass over a CAS store.
type GCResult struct {
	Scanned        int   `json:"scanned"`
	Deleted        int   `json:"deleted"`
	ReclaimedBytes int64 `json:"reclaimed_bytes"`
	RetainedBytes  int64 `json:"retained_bytes"`
}

// Store implements SHA-256 content-addressed storage for static bundle files.
type Store struct {
	rootDir string
	cache   *byteLRU
}

type cacheEntry struct {
	hash string
	data []byte
}

type byteLRU struct {
	mu       sync.Mutex
	maxBytes int64
	maxObj   int
	curBytes int64
	ll       *list.List
	entries  map[string]*list.Element
}

func newByteLRU(maxBytes int64, maxObj int) *byteLRU {
	return &byteLRU{
		maxBytes: maxBytes,
		maxObj:   maxObj,
		ll:       list.New(),
		entries:  make(map[string]*list.Element),
	}
}

func (l *byteLRU) get(hash string) ([]byte, bool) {
	if l == nil {
		return nil, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	elem, ok := l.entries[hash]
	if !ok {
		return nil, false
	}
	l.ll.MoveToFront(elem)
	ent := elem.Value.(*cacheEntry)
	return append([]byte(nil), ent.data...), true
}

func (l *byteLRU) getReadOnly(hash string) ([]byte, bool) {
	if l == nil {
		return nil, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	elem, ok := l.entries[hash]
	if !ok {
		return nil, false
	}
	l.ll.MoveToFront(elem)
	ent := elem.Value.(*cacheEntry)
	return ent.data, true
}

func (l *byteLRU) put(hash string, data []byte) {
	if l == nil || len(data) > l.maxObj || int64(len(data)) > l.maxBytes {
		return
	}
	cp := append([]byte(nil), data...)
	l.mu.Lock()
	defer l.mu.Unlock()
	if elem, ok := l.entries[hash]; ok {
		ent := elem.Value.(*cacheEntry)
		l.curBytes += int64(len(cp)) - int64(len(ent.data))
		ent.data = cp
		l.ll.MoveToFront(elem)
	} else {
		elem := l.ll.PushFront(&cacheEntry{hash: hash, data: cp})
		l.entries[hash] = elem
		l.curBytes += int64(len(cp))
	}
	for l.curBytes > l.maxBytes && l.ll.Len() > 0 {
		back := l.ll.Back()
		if back == nil {
			break
		}
		l.ll.Remove(back)
		ent := back.Value.(*cacheEntry)
		delete(l.entries, ent.hash)
		l.curBytes -= int64(len(ent.data))
	}
}

func (l *byteLRU) delete(hash string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	elem, ok := l.entries[hash]
	if !ok {
		return
	}
	l.ll.Remove(elem)
	ent := elem.Value.(*cacheEntry)
	delete(l.entries, ent.hash)
	l.curBytes -= int64(len(ent.data))
}

// New creates a CAS store rooted at rootDir.
func New(rootDir string) (*Store, error) {
	if err := os.MkdirAll(rootDir, 0o755); err != nil {
		return nil, err
	}
	return &Store{
		rootDir: rootDir,
		cache:   newByteLRU(defaultCacheBytes, defaultCacheMaxObj),
	}, nil
}

// PutBytes writes bytes atomically into CAS and returns the lowercase hex SHA-256 hash.
func (s *Store) PutBytes(data []byte) (string, error) {
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])

	subDir := filepath.Join(s.rootDir, hash[:2])
	target := filepath.Join(subDir, hash)
	if _, err := os.Stat(target); err == nil {
		s.cache.put(hash, data)
		return hash, nil
	}
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		return "", err
	}

	tmp, err := os.CreateTemp(subDir, ".tmp-*")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, target); err != nil {
		return "", err
	}
	cleanup = false
	s.cache.put(hash, data)
	return hash, nil
}

// GetBytes reads the content for a verified SHA-256 hash.
func (s *Store) GetBytes(hash string) ([]byte, error) {
	if !isValidHash(hash) {
		return nil, errors.New("invalid CAS hash")
	}
	if cached, ok := s.cache.get(hash); ok {
		return cached, nil
	}
	data, err := os.ReadFile(filepath.Join(s.rootDir, hash[:2], hash))
	if err != nil {
		return nil, err
	}
	s.cache.put(hash, data)
	return data, nil
}

// GetReadOnlyBytes returns the immutable content for a verified SHA-256 hash without copying on cache hit.
// Callers MUST NOT modify the returned byte slice.
func (s *Store) GetReadOnlyBytes(hash string) ([]byte, error) {
	if !isValidHash(hash) {
		return nil, errors.New("invalid CAS hash")
	}
	if cached, ok := s.cache.getReadOnly(hash); ok {
		return cached, nil
	}
	data, err := os.ReadFile(filepath.Join(s.rootDir, hash[:2], hash))
	if err != nil {
		return nil, err
	}
	s.cache.put(hash, data)
	return data, nil
}

// Open opens a read-only file handle for a verified SHA-256 hash.
func (s *Store) Open(hash string) (*os.File, error) {
	if !isValidHash(hash) {
		return nil, errors.New("invalid CAS hash")
	}
	return os.Open(filepath.Join(s.rootDir, hash[:2], hash))
}

// Stats walks the CAS shard layout and counts stored hash blobs and their total size.
func (s *Store) Stats() (StorageStats, error) {
	if s == nil {
		return StorageStats{}, errors.New("CAS store is nil")
	}
	var stats StorageStats
	err := s.walkBlobs(func(_ string, _ string, _ string, info os.FileInfo) error {
		stats.BlobCount++
		stats.TotalBytes += info.Size()
		return nil
	})
	return stats, err
}

// SweepOrphans deletes unreferenced CAS blobs older than minAge while skipping active temp files.
func (s *Store) SweepOrphans(referenced map[string]struct{}, minAge time.Duration) (GCResult, error) {
	if s == nil {
		return GCResult{}, errors.New("CAS store is nil")
	}
	var res GCResult
	now := time.Now()
	dirtyShards := make(map[string]struct{})

	err := s.walkBlobs(func(shardDir, blobPath, hash string, info os.FileInfo) error {
		res.Scanned++
		if _, ok := referenced[hash]; ok {
			res.RetainedBytes += info.Size()
			return nil
		}
		if minAge > 0 && now.Sub(info.ModTime()) < minAge {
			res.RetainedBytes += info.Size()
			return nil
		}
		if err := os.Remove(blobPath); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				s.cache.delete(hash)
				return nil
			}
			return err
		}
		s.cache.delete(hash)
		res.Deleted++
		res.ReclaimedBytes += info.Size()
		dirtyShards[shardDir] = struct{}{}
		return nil
	})

	// Clean up shard directories that became empty after removing orphan blobs.
	for shardDir := range dirtyShards {
		_ = os.Remove(shardDir)
	}
	return res, err
}

func (s *Store) walkBlobs(fn func(shardDir, blobPath, hash string, info os.FileInfo) error) error {
	shards, err := os.ReadDir(s.rootDir)
	if err != nil {
		return err
	}
	for _, shard := range shards {
		if !shard.IsDir() || !isValidShardName(shard.Name()) {
			continue
		}
		shardDir := filepath.Join(s.rootDir, shard.Name())
		entries, err := os.ReadDir(shardDir)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		for _, entry := range entries {
			if entry.IsDir() || !isValidHash(entry.Name()) {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				return err
			}
			if !info.Mode().IsRegular() {
				continue
			}
			blobPath := filepath.Join(shardDir, entry.Name())
			if err := fn(shardDir, blobPath, entry.Name(), info); err != nil {
				return err
			}
		}
	}
	return nil
}

func isValidShardName(name string) bool {
	if len(name) != 2 {
		return false
	}
	for _, c := range name {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// IngestHTML stores a single HTML file as index.html.
func (s *Store) IngestHTML(html []byte) (*IngestResult, error) {
	if len(html) == 0 {
		return nil, fmt.Errorf("%w: HTML content cannot be empty", errcode.ErrValidation)
	}
	if len(html) > MaxHTMLBytes {
		return nil, fmt.Errorf("%w: HTML exceeds max size of %d bytes", errcode.ErrValidation, MaxHTMLBytes)
	}
	hash, err := s.PutBytes(html)
	if err != nil {
		return nil, err
	}
	manifest := map[string]FileEntry{
		"index.html": {Hash: hash, Size: int64(len(html))},
	}
	return &IngestResult{
		EntryFile:  "index.html",
		BundleHash: computeBundleHash(manifest),
		FileCount:  1,
		TotalBytes: int64(len(html)),
		Manifest:   manifest,
		TextBlobs:  map[string][]byte{"index.html": html},
	}, nil
}

type rawArchiveFile struct {
	relPath string
	data    []byte
}

// IngestZIP validates and extracts a ZIP archive into CAS with zip-slip protection.
func (s *Store) IngestZIP(zipBytes []byte) (*IngestResult, error) {
	if len(zipBytes) == 0 {
		return nil, fmt.Errorf("%w: ZIP file cannot be empty", errcode.ErrValidation)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid ZIP archive: %v", errcode.ErrValidation, err)
	}

	var files []rawArchiveFile
	var totalBytes int64

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: symlinks are not allowed in ZIP: %s", errcode.ErrValidation, f.Name)
		}

		cleanName, err := sanitizeZipPath(f.Name)
		if err != nil {
			return nil, err
		}
		if shouldSkipArchiveEntry(cleanName) {
			continue
		}

		if len(files) >= MaxZipFiles {
			return nil, fmt.Errorf("%w: ZIP contains more than %d files", errcode.ErrValidation, MaxZipFiles)
		}

		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		limited := io.LimitReader(rc, MaxZipTotalBytes-totalBytes+1)
		data, readErr := io.ReadAll(limited)
		_ = rc.Close()
		if readErr != nil {
			return nil, readErr
		}
		totalBytes += int64(len(data))
		if totalBytes > MaxZipTotalBytes {
			return nil, fmt.Errorf("%w: ZIP uncompressed total exceeds %d bytes", errcode.ErrValidation, MaxZipTotalBytes)
		}

		files = append(files, rawArchiveFile{relPath: cleanName, data: data})
	}

	if len(files) == 0 {
		return nil, fmt.Errorf("%w: ZIP archive contains no usable files", errcode.ErrValidation)
	}

	// Strip common single top-level wrapper folder (e.g. dist/index.html -> index.html).
	if prefix := commonTopFolder(files); prefix != "" {
		for i := range files {
			files[i].relPath = strings.TrimPrefix(files[i].relPath, prefix)
		}
	}

	manifest := make(map[string]FileEntry, len(files))
	textBlobs := make(map[string][]byte)
	var htmlCandidates []string

	for _, f := range files {
		h, err := s.PutBytes(f.data)
		if err != nil {
			return nil, err
		}
		manifest[f.relPath] = FileEntry{Hash: h, Size: int64(len(f.data))}
		if isScannableText(f.relPath) {
			textBlobs[f.relPath] = f.data
		}
		if strings.HasSuffix(strings.ToLower(f.relPath), ".html") || strings.HasSuffix(strings.ToLower(f.relPath), ".htm") {
			htmlCandidates = append(htmlCandidates, f.relPath)
		}
	}

	entryFile := pickEntryFile(manifest, htmlCandidates)
	if entryFile == "" {
		return nil, fmt.Errorf("%w: ZIP archive must contain at least one HTML entry file (e.g. index.html)", errcode.ErrValidation)
	}

	return &IngestResult{
		EntryFile:  entryFile,
		BundleHash: computeBundleHash(manifest),
		FileCount:  len(files),
		TotalBytes: totalBytes,
		Manifest:   manifest,
		TextBlobs:  textBlobs,
	}, nil
}

// ExportZIP packs all CAS files referenced by manifest into a deterministic Deflate ZIP archive.
func (s *Store) ExportZIP(manifest map[string]FileEntry) ([]byte, error) {
	if s == nil {
		return nil, errors.New("CAS store is nil")
	}
	if len(manifest) == 0 {
		return nil, errors.New("bundle manifest is empty")
	}

	keys := make([]string, 0, len(manifest))
	for relPath := range manifest {
		keys = append(keys, relPath)
	}
	sort.Strings(keys)

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, relPath := range keys {
		cleanPath, err := sanitizeZipPath(relPath)
		if err != nil {
			_ = zw.Close()
			return nil, err
		}
		entry := manifest[relPath]
		raw, err := s.GetBytes(entry.Hash)
		if err != nil {
			_ = zw.Close()
			return nil, fmt.Errorf("read CAS blob %s (%s): %w", cleanPath, entry.Hash, err)
		}
		hdr := &zip.FileHeader{
			Name:   cleanPath,
			Method: zip.Deflate,
		}
		hdr.SetMode(0o644)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			_ = zw.Close()
			return nil, err
		}
		if _, err := w.Write(raw); err != nil {
			_ = zw.Close()
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func sanitizeZipPath(raw string) (string, error) {
	if strings.ContainsRune(raw, 0) {
		return "", fmt.Errorf("%w: invalid null byte in archive path", errcode.ErrValidation)
	}
	norm := strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(norm, "/") {
		return "", fmt.Errorf("%w: absolute path not allowed in ZIP: %s", errcode.ErrValidation, raw)
	}
	for _, seg := range strings.Split(norm, "/") {
		if seg == ".." {
			return "", fmt.Errorf("%w: path traversal not allowed in ZIP: %s", errcode.ErrValidation, raw)
		}
	}
	cleaned := path.Clean(norm)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("%w: invalid archive path: %s", errcode.ErrValidation, raw)
	}
	return cleaned, nil
}

func shouldSkipArchiveEntry(p string) bool {
	if strings.HasPrefix(p, "__MACOSX/") || p == ".DS_Store" || strings.HasSuffix(p, "/.DS_Store") {
		return true
	}
	return false
}

func commonTopFolder(files []rawArchiveFile) string {
	var top string
	hasRootIndex := false
	for _, f := range files {
		if f.relPath == "index.html" {
			hasRootIndex = true
			break
		}
		slash := strings.IndexByte(f.relPath, '/')
		if slash <= 0 {
			return ""
		}
		dir := f.relPath[:slash+1]
		if top == "" {
			top = dir
		} else if top != dir {
			return ""
		}
	}
	if hasRootIndex || top == "" {
		return ""
	}
	return top
}

func pickEntryFile(manifest map[string]FileEntry, htmlCandidates []string) string {
	if _, ok := manifest["index.html"]; ok {
		return "index.html"
	}
	if _, ok := manifest["index.htm"]; ok {
		return "index.htm"
	}
	if len(htmlCandidates) == 0 {
		return ""
	}
	sort.Strings(htmlCandidates)
	return htmlCandidates[0]
}

func isScannableText(p string) bool {
	ext := strings.ToLower(path.Ext(p))
	switch ext {
	case ".html", ".htm", ".js", ".mjs", ".css", ".svg":
		return true
	default:
		return false
	}
}

func computeBundleHash(manifest map[string]FileEntry) string {
	keys := make([]string, 0, len(manifest))
	for k := range manifest {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		entry := manifest[k]
		_, _ = fmt.Fprintf(h, "%s:%s:%d\n", k, entry.Hash, entry.Size)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func isValidHash(hash string) bool {
	if len(hash) != 64 {
		return false
	}
	for _, c := range hash {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}
