package service

import (
	"archive/zip"
	"bytes"
	"fmt"
	"mime"
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Sivan757/toolbay/internal/auth"
)

const maxEditableSourceFileBytes = 2 * 1024 * 1024

var editableSourceExts = map[string]struct{}{
	".html": {}, ".htm": {}, ".css": {}, ".js": {}, ".mjs": {}, ".cjs": {},
	".ts": {}, ".tsx": {}, ".jsx": {}, ".json": {}, ".md": {}, ".txt": {},
	".svg": {}, ".xml": {}, ".yml": {}, ".yaml": {}, ".csv": {},
}

// VersionFileItem describes one CAS-stored file in a micro-app version.
type VersionFileItem struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Hash     string `json:"hash"`
	Mime     string `json:"mime"`
	Editable bool   `json:"editable"`
}

// VersionFilesResponse returns the file tree of a micro-app version.
type VersionFilesResponse struct {
	Slug       string            `json:"slug"`
	Version    int               `json:"version"`
	EntryFile  string            `json:"entry_file"`
	TotalBytes int64             `json:"total_bytes"`
	Files      []VersionFileItem `json:"files"`
}

// VersionFileContentResponse returns one UTF-8 source file from CAS.
type VersionFileContentResponse struct {
	Slug    string `json:"slug"`
	Version int    `json:"version"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Hash    string `json:"hash"`
	Mime    string `json:"mime"`
	Content string `json:"content"`
}

// HotEditVersionInput describes an inline browser source edit that publishes v{N+1}.
type HotEditVersionInput struct {
	Files       map[string]string `json:"files"`
	DeleteFiles []string          `json:"delete_files,omitempty"`
	Changelog   string            `json:"changelog,omitempty"`
	Activate    *bool             `json:"activate,omitempty"`
}

func normalizeRelativeSourcePath(raw string) (string, error) {
	p := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	p = strings.TrimPrefix(p, "/")
	if p == "" || strings.Contains(p, "\x00") {
		return "", fmt.Errorf("%w: invalid file path %q", ErrValidation, raw)
	}
	clean := path.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", fmt.Errorf("%w: path traversal is not allowed (%q)", ErrValidation, raw)
	}
	return clean, nil
}

func isEditableSourcePath(relPath string, size int64) bool {
	if size > maxEditableSourceFileBytes {
		return false
	}
	ext := strings.ToLower(path.Ext(relPath))
	_, ok := editableSourceExts[ext]
	return ok
}

func guessSourceMime(relPath string) string {
	ext := strings.ToLower(path.Ext(relPath))
	if m := mime.TypeByExtension(ext); m != "" {
		return m
	}
	if _, ok := editableSourceExts[ext]; ok {
		return "text/plain; charset=utf-8"
	}
	return "application/octet-stream"
}

// ListVersionFiles returns the sorted CAS file tree for a micro-app version (requires manage access).
func (s *CatalogService) ListVersionFiles(slug string, version int, actor *auth.Actor) (*VersionFilesResponse, error) {
	toolRec, err := s.RequireManage(slug, actor)
	if err != nil {
		return nil, err
	}
	normSlug := toolRec.GetString("slug")
	_, verRec, manifest, err := s.GetVersionAndManifest(normSlug, version)
	if err != nil {
		return nil, err
	}
	entryFile := strings.TrimSpace(verRec.GetString("entry_file"))
	if entryFile == "" {
		entryFile = "index.html"
	}
	paths := make([]string, 0, len(manifest))
	for p := range manifest {
		paths = append(paths, p)
	}
	sort.Slice(paths, func(i, j int) bool {
		if paths[i] == entryFile {
			return true
		}
		if paths[j] == entryFile {
			return false
		}
		return paths[i] < paths[j]
	})
	items := make([]VersionFileItem, 0, len(paths))
	var totalBytes int64
	for _, p := range paths {
		entry := manifest[p]
		totalBytes += entry.Size
		items = append(items, VersionFileItem{
			Path:     p,
			Size:     entry.Size,
			Hash:     entry.Hash,
			Mime:     guessSourceMime(p),
			Editable: isEditableSourcePath(p, entry.Size),
		})
	}
	return &VersionFilesResponse{
		Slug:       normSlug,
		Version:    verRec.GetInt("version"),
		EntryFile:  entryFile,
		TotalBytes: totalBytes,
		Files:      items,
	}, nil
}

// ReadVersionFile reads a single UTF-8 editable source file from CAS for a micro-app version.
func (s *CatalogService) ReadVersionFile(slug string, version int, relPath string, actor *auth.Actor) (*VersionFileContentResponse, error) {
	toolRec, err := s.RequireManage(slug, actor)
	if err != nil {
		return nil, err
	}
	cleanPath, err := normalizeRelativeSourcePath(relPath)
	if err != nil {
		return nil, err
	}
	normSlug := toolRec.GetString("slug")
	_, verRec, manifest, err := s.GetVersionAndManifest(normSlug, version)
	if err != nil {
		return nil, err
	}
	entry, ok := manifest[cleanPath]
	if !ok {
		return nil, fmt.Errorf("%w: file %q not found in version", ErrNotFound, cleanPath)
	}
	if entry.Size > maxEditableSourceFileBytes {
		return nil, fmt.Errorf("%w: file %q exceeds %d bytes inline editor limit", ErrValidation, cleanPath, maxEditableSourceFileBytes)
	}
	raw, err := s.cas.GetBytes(entry.Hash)
	if err != nil {
		return nil, fmt.Errorf("read CAS file %q: %w", cleanPath, err)
	}
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("%w: file %q is binary and cannot be edited inline", ErrValidation, cleanPath)
	}
	return &VersionFileContentResponse{
		Slug:    normSlug,
		Version: verRec.GetInt("version"),
		Path:    cleanPath,
		Size:    entry.Size,
		Hash:    entry.Hash,
		Mime:    guessSourceMime(cleanPath),
		Content: string(raw),
	}, nil
}

// HotEditVersion merges inline source edits onto baseVersion's CAS bundle and publishes a new immutable v{N+1} version.
func (s *CatalogService) HotEditVersion(slug string, baseVersion int, in HotEditVersionInput, actor *auth.Actor) (*ToolDTO, *VersionDTO, error) {
	toolRec, err := s.RequireManage(slug, actor)
	if err != nil {
		return nil, nil, err
	}
	if len(in.Files) == 0 && len(in.DeleteFiles) == 0 {
		return nil, nil, fmt.Errorf("%w: at least one modified or deleted file is required", ErrValidation)
	}
	normSlug := toolRec.GetString("slug")
	_, verRec, manifest, err := s.GetVersionAndManifest(normSlug, baseVersion)
	if err != nil {
		return nil, nil, err
	}
	entryFile := strings.TrimSpace(verRec.GetString("entry_file"))
	if entryFile == "" {
		entryFile = "index.html"
	}

	deleteSet := make(map[string]struct{}, len(in.DeleteFiles))
	for _, rawDel := range in.DeleteFiles {
		cleanDel, dErr := normalizeRelativeSourcePath(rawDel)
		if dErr != nil {
			return nil, nil, dErr
		}
		if cleanDel == entryFile {
			return nil, nil, fmt.Errorf("%w: cannot delete entry file %q", ErrValidation, entryFile)
		}
		deleteSet[cleanDel] = struct{}{}
	}

	// Start with existing files from baseVersion CAS manifest.
	merged := make(map[string][]byte, len(manifest)+len(in.Files))
	for p, entry := range manifest {
		if _, removed := deleteSet[p]; removed {
			continue
		}
		raw, rErr := s.cas.GetBytes(entry.Hash)
		if rErr != nil {
			return nil, nil, fmt.Errorf("read base CAS file %q: %w", p, rErr)
		}
		merged[p] = raw
	}

	// Overlay edited/added source files.
	for rawPath, content := range in.Files {
		cleanPath, pErr := normalizeRelativeSourcePath(rawPath)
		if pErr != nil {
			return nil, nil, pErr
		}
		if int64(len(content)) > maxEditableSourceFileBytes {
			return nil, nil, fmt.Errorf("%w: file %q exceeds %d bytes limit", ErrValidation, cleanPath, maxEditableSourceFileBytes)
		}
		merged[cleanPath] = []byte(content)
	}

	activate := true
	if in.Activate != nil {
		activate = *in.Activate
	}
	changelog := strings.TrimSpace(in.Changelog)
	if changelog == "" {
		changelog = fmt.Sprintf("在线热改（基于 v%d）", verRec.GetInt("version"))
	}

	pubIn := PublishInput{
		Slug:        normSlug,
		Changelog:   changelog,
		Activate:    activate,
		WorkspaceID: strings.TrimSpace(toolRec.GetString("workspace_id")),
	}
	if len(merged) == 1 {
		if htmlBytes, ok := merged[entryFile]; ok && strings.HasSuffix(strings.ToLower(entryFile), ".html") {
			pubIn.HTMLBytes = htmlBytes
			pubIn.SourceType = "html"
			return s.Publish(pubIn, actor)
		}
	}

	// Multi-file bundle: pack deterministically into an in-memory ZIP and reuse Publish pipeline.
	paths := make([]string, 0, len(merged))
	for p := range merged {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, p := range paths {
		w, zErr := zw.Create(p)
		if zErr != nil {
			return nil, nil, zErr
		}
		if _, zErr := w.Write(merged[p]); zErr != nil {
			return nil, nil, zErr
		}
	}
	if zErr := zw.Close(); zErr != nil {
		return nil, nil, zErr
	}
	pubIn.ZIPBytes = buf.Bytes()
	pubIn.SourceType = "zip"
	return s.Publish(pubIn, actor)
}
