package cas

import (
	"archive/zip"
	"bytes"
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
)

const (
	MaxZipFiles      = 200
	MaxZipTotalBytes = 20 * 1024 * 1024
	MaxHTMLBytes     = 10 * 1024 * 1024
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

// Store implements SHA-256 content-addressed storage for static bundle files.
type Store struct {
	rootDir string
}

// New creates a CAS store rooted at rootDir.
func New(rootDir string) (*Store, error) {
	if err := os.MkdirAll(rootDir, 0o755); err != nil {
		return nil, err
	}
	return &Store{rootDir: rootDir}, nil
}

// PutBytes writes bytes atomically into CAS and returns the lowercase hex SHA-256 hash.
func (s *Store) PutBytes(data []byte) (string, error) {
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])

	subDir := filepath.Join(s.rootDir, hash[:2])
	target := filepath.Join(subDir, hash)
	if _, err := os.Stat(target); err == nil {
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
	return hash, nil
}

// GetBytes reads the content for a verified SHA-256 hash.
func (s *Store) GetBytes(hash string) ([]byte, error) {
	if !isValidHash(hash) {
		return nil, errors.New("invalid CAS hash")
	}
	return os.ReadFile(filepath.Join(s.rootDir, hash[:2], hash))
}

// Open opens a read-only file handle for a verified SHA-256 hash.
func (s *Store) Open(hash string) (*os.File, error) {
	if !isValidHash(hash) {
		return nil, errors.New("invalid CAS hash")
	}
	return os.Open(filepath.Join(s.rootDir, hash[:2], hash))
}

// IngestHTML stores a single HTML file as index.html.
func (s *Store) IngestHTML(html []byte) (*IngestResult, error) {
	if len(html) == 0 {
		return nil, errors.New("HTML content cannot be empty")
	}
	if len(html) > MaxHTMLBytes {
		return nil, fmt.Errorf("HTML exceeds max size of %d bytes", MaxHTMLBytes)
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
		return nil, errors.New("ZIP file cannot be empty")
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, fmt.Errorf("invalid ZIP archive: %w", err)
	}

	var files []rawArchiveFile
	var totalBytes int64

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("symlinks are not allowed in ZIP: %s", f.Name)
		}

		cleanName, err := sanitizeZipPath(f.Name)
		if err != nil {
			return nil, err
		}
		if shouldSkipArchiveEntry(cleanName) {
			continue
		}

		if len(files) >= MaxZipFiles {
			return nil, fmt.Errorf("ZIP contains more than %d files", MaxZipFiles)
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
			return nil, fmt.Errorf("ZIP uncompressed total exceeds %d bytes", MaxZipTotalBytes)
		}

		files = append(files, rawArchiveFile{relPath: cleanName, data: data})
	}

	if len(files) == 0 {
		return nil, errors.New("ZIP archive contains no usable files")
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
		return nil, errors.New("ZIP archive must contain at least one HTML entry file (e.g. index.html)")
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

func sanitizeZipPath(raw string) (string, error) {
	if strings.ContainsRune(raw, 0) {
		return "", errors.New("invalid null byte in archive path")
	}
	norm := strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(norm, "/") {
		return "", fmt.Errorf("absolute path not allowed in ZIP: %s", raw)
	}
	for _, seg := range strings.Split(norm, "/") {
		if seg == ".." {
			return "", fmt.Errorf("path traversal not allowed in ZIP: %s", raw)
		}
	}
	cleaned := path.Clean(norm)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("invalid archive path: %s", raw)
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
