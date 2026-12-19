package service

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/schema"
)

const (
	DefaultMaxBlobBytes      int64 = 15 * 1024 * 1024
	DefaultMaxBlobTotalBytes int64 = 200 * 1024 * 1024
	MaxBlobArchiveEntries          = 500
	MaxBlobUncompressedBytes int64 = 60 * 1024 * 1024
)

var (
	blobPackageIDRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,63}$`)
	blobVersionRegex   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,47}$`)
)

// VisitorIdentity represents a sandbox visitor authenticated via ToolBay Studio SSO.
type VisitorIdentity struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Handle string `json:"handle,omitempty"`
	Avatar string `json:"avatar"`
}

// BlobReleaseDTO describes one immutable uploaded binary release for a package.
type BlobReleaseDTO struct {
	PackageID  string `json:"package_id"`
	Version    string `json:"version"`
	Filename   string `json:"filename"`
	SHA256     string `json:"sha256"`
	Size       int64  `json:"size"`
	MIME       string `json:"mime"`
	Changelog  string `json:"changelog"`
	OwnerID    string `json:"owner_id"`
	OwnerName  string `json:"owner_name"`
	ReleasedAt string `json:"released_at"`
	URL        string `json:"url,omitempty"`
	LatestURL  string `json:"latest_url,omitempty"`
}

// BlobPackageSummaryDTO summarizes a blob package and its immutable releases.
type BlobPackageSummaryDTO struct {
	PackageID    string           `json:"package_id"`
	OwnerID      string           `json:"owner_id"`
	OwnerName    string           `json:"owner_name"`
	Description  string           `json:"description"`
	Latest       string           `json:"latest"`
	LatestURL    string           `json:"latest_url,omitempty"`
	ReleaseCount int              `json:"release_count"`
	TotalBytes   int64            `json:"total_bytes"`
	Updated      string           `json:"updated"`
	Versions     []BlobReleaseDTO `json:"versions"`
}

// BlobVersionPublicItem represents one release entry in public versions.json output.
type BlobVersionPublicItem struct {
	Version    string `json:"version"`
	Filename   string `json:"filename"`
	URL        string `json:"url"`
	SHA256     string `json:"sha256"`
	Size       int64  `json:"size"`
	MIME       string `json:"mime"`
	Changelog  string `json:"changelog"`
	ReleasedAt string `json:"releasedAt"`
}

// BlobVersionsResponse represents the public versions.json manifest for a package.
type BlobVersionsResponse struct {
	PackageID   string                  `json:"package_id"`
	OwnerID     string                  `json:"owner_id"`
	OwnerName   string                  `json:"owner_name"`
	Description string                  `json:"description"`
	Latest      string                  `json:"latest"`
	LatestURL   string                  `json:"latest_url"`
	Versions    []BlobVersionPublicItem `json:"versions"`
}

// ValidateBlobPackageID validates a package identifier.
func ValidateBlobPackageID(raw string) (string, error) {
	pkgID := strings.TrimSpace(raw)
	if !blobPackageIDRegex.MatchString(pkgID) {
		return "", fmt.Errorf("%w: invalid package_id: must be 2-64 chars of lowercase letters, digits, _ or -", ErrValidation)
	}
	return pkgID, nil
}

// ValidateBlobVersion validates a package release version string.
func ValidateBlobVersion(raw string) (string, error) {
	ver := strings.TrimSpace(raw)
	if !blobVersionRegex.MatchString(ver) {
		return "", fmt.Errorf("%w: invalid version: must be 1-48 chars of letters, digits, ., _, or -", ErrValidation)
	}
	if strings.EqualFold(ver, "versions.json") || strings.EqualFold(ver, "latest") {
		return "", fmt.Errorf("%w: invalid version: 'versions.json' and 'latest' are reserved", ErrValidation)
	}
	return ver, nil
}

// ValidateBlobArchive checks magic bytes, archive structure, entry count, path traversal, special file types, and uncompressed size.
func ValidateBlobArchive(filename string, data []byte, maxBytes int64) (normFilename string, mimeType string, err error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBlobBytes
	}
	if len(data) == 0 {
		return "", "", fmt.Errorf("%w: archive payload cannot be empty", ErrValidation)
	}
	if int64(len(data)) > maxBytes {
		return "", "", fmt.Errorf("%w: archive exceeds max allowed size of %d bytes", ErrValidation, maxBytes)
	}

	isZip := len(data) >= 4 && ((data[0] == 'P' && data[1] == 'K' && data[2] == 0x03 && data[3] == 0x04) ||
		(data[0] == 'P' && data[1] == 'K' && data[2] == 0x05 && data[3] == 0x06))
	isGzip := len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b

	switch {
	case isZip:
		if err := validateZipBlob(data); err != nil {
			return "", "", err
		}
		return normalizeBlobFilename(filename, ".zip", "plugin.zip"), "application/zip", nil
	case isGzip:
		if err := validateTarGzBlob(data); err != nil {
			return "", "", err
		}
		return normalizeBlobFilename(filename, ".tgz", "plugin.tgz"), "application/gzip", nil
	default:
		return "", "", fmt.Errorf("%w: unsupported archive format: only .zip and .tar.gz/.tgz archives are allowed", ErrValidation)
	}
}

func validateZipBlob(data []byte) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("invalid zip archive: %w", err)
	}
	if len(zr.File) > MaxBlobArchiveEntries {
		return fmt.Errorf("zip archive exceeds max entry count (%d)", MaxBlobArchiveEntries)
	}

	var totalUncompressed int64
	for _, f := range zr.File {
		if err := validateArchiveEntryPath(f.Name); err != nil {
			return err
		}
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 {
			return fmt.Errorf("symlinks are not allowed in archive: %s", f.Name)
		}
		if mode&(os.ModeNamedPipe|os.ModeSocket|os.ModeDevice|os.ModeCharDevice) != 0 {
			return fmt.Errorf("special device/fifo entries are not allowed in archive: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			continue
		}

		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("failed to read zip entry %s: %w", f.Name, err)
		}
		remaining := MaxBlobUncompressedBytes - totalUncompressed
		n, copyErr := io.Copy(io.Discard, io.LimitReader(rc, remaining+1))
		_ = rc.Close()
		if copyErr != nil {
			return fmt.Errorf("failed to decompress zip entry %s: %w", f.Name, copyErr)
		}
		totalUncompressed += n
		if totalUncompressed > MaxBlobUncompressedBytes {
			return fmt.Errorf("zip uncompressed size exceeds max limit of %d bytes", MaxBlobUncompressedBytes)
		}
	}
	return nil
}

func validateTarGzBlob(data []byte) error {
	gzr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("invalid gzip archive: %w", err)
	}
	defer gzr.Close()

	// Cap total decompressed stream to protect against tar header bombs as well as file bombs.
	streamLimit := MaxBlobUncompressedBytes + int64(MaxBlobArchiveEntries)*4096
	tr := tar.NewReader(io.LimitReader(gzr, streamLimit))

	entryCount := 0
	var totalUncompressed int64
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("invalid tar.gz archive: %w", err)
		}
		entryCount++
		if entryCount > MaxBlobArchiveEntries {
			return fmt.Errorf("tar.gz archive exceeds max entry count (%d)", MaxBlobArchiveEntries)
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA && hdr.Typeflag != tar.TypeDir {
			return fmt.Errorf("unsupported tar entry type %q for %s: only regular files and directories are allowed", hdr.Typeflag, hdr.Name)
		}
		if err := validateArchiveEntryPath(hdr.Name); err != nil {
			return err
		}
		if hdr.Typeflag == tar.TypeDir {
			continue
		}

		remaining := MaxBlobUncompressedBytes - totalUncompressed
		n, copyErr := io.Copy(io.Discard, io.LimitReader(tr, remaining+1))
		if copyErr != nil {
			return fmt.Errorf("failed to read tar.gz entry %s: %w", hdr.Name, copyErr)
		}
		totalUncompressed += n
		if totalUncompressed > MaxBlobUncompressedBytes {
			return fmt.Errorf("tar.gz uncompressed size exceeds max limit of %d bytes", MaxBlobUncompressedBytes)
		}
	}
	return nil
}

func validateArchiveEntryPath(raw string) error {
	if strings.ContainsRune(raw, 0) {
		return errors.New("invalid null byte in archive entry path")
	}
	if strings.Contains(raw, "\\") {
		return fmt.Errorf("backslash path traversal is not allowed in archive: %s", raw)
	}
	if strings.HasPrefix(raw, "/") {
		return fmt.Errorf("absolute path is not allowed in archive: %s", raw)
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == ".." {
			return fmt.Errorf("path traversal is not allowed in archive: %s", raw)
		}
	}
	cleaned := path.Clean(raw)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return fmt.Errorf("invalid archive entry path: %s", raw)
	}
	return nil
}

func normalizeBlobFilename(raw, defaultExt, fallback string) string {
	norm := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	base := path.Base(norm)
	if base == "" || base == "." || base == ".." || base == "/" {
		return fallback
	}
	var b strings.Builder
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	sanitized := strings.Trim(b.String(), ".-")
	if sanitized == "" {
		return fallback
	}

	lower := strings.ToLower(sanitized)
	switch defaultExt {
	case ".zip":
		if !strings.HasSuffix(lower, ".zip") {
			stem := strings.TrimSuffix(sanitized, path.Ext(sanitized))
			stem = strings.Trim(stem, ".-")
			if stem == "" {
				return fallback
			}
			sanitized = stem + ".zip"
		}
	case ".tgz":
		if !strings.HasSuffix(lower, ".tgz") && !strings.HasSuffix(lower, ".tar.gz") {
			stem := strings.TrimSuffix(sanitized, path.Ext(sanitized))
			stem = strings.Trim(stem, ".-")
			if stem == "" {
				return fallback
			}
			sanitized = stem + ".tgz"
		}
	}

	if len(sanitized) > 120 {
		if defaultExt == ".tgz" && strings.HasSuffix(strings.ToLower(sanitized), ".tar.gz") {
			sanitized = sanitized[:120-len(".tar.gz")] + ".tar.gz"
		} else {
			sanitized = sanitized[:120-len(defaultExt)] + defaultExt
		}
	}
	return sanitized
}

func blobReleaseURL(baseURL, normSlug, pkgID, version, filename string) string {
	prefix := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	return prefix + "/_blobs/" + normSlug + "/" + pkgID + "/" + version + "/" + filename
}

func blobLatestURL(baseURL, normSlug, pkgID, filename string) string {
	prefix := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	return prefix + "/_blobs/" + normSlug + "/" + pkgID + "/latest/" + filename
}

// UploadBlobRelease validates, stores in CAS, and persists a new immutable blob release for a package.
func (s *RuntimeDataService) UploadBlobRelease(
	slug, packageID, version, filename string,
	data []byte,
	changelog, description string,
	visitor *VisitorIdentity,
	baseURL string,
) (*BlobReleaseDTO, error) {
	if visitor == nil || strings.TrimSpace(visitor.ID) == "" {
		return nil, ErrUnauthorized
	}

	pkgID, err := ValidateBlobPackageID(packageID)
	if err != nil {
		return nil, err
	}
	ver, err := ValidateBlobVersion(version)
	if err != nil {
		return nil, err
	}
	cleanChangelog := strings.TrimSpace(changelog)
	if utf8.RuneCountInString(cleanChangelog) > 1000 {
		return nil, fmt.Errorf("%w: changelog exceeds max length of 1000 characters", ErrValidation)
	}
	cleanDesc := strings.TrimSpace(description)
	if utf8.RuneCountInString(cleanDesc) > 500 {
		return nil, fmt.Errorf("%w: description exceeds max length of 500 characters", ErrValidation)
	}

	toolRec, err := s.svc.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	normSlug := toolRec.GetString("slug")
	effLifecycle := EffectiveLifecycle(toolRec)
	if effLifecycle == LifecycleOffline {
		return nil, fmt.Errorf("%w: tool is offline", ErrForbidden)
	}
	if toolRec.GetBool("data_readonly") || effLifecycle == LifecycleArchived {
		return nil, fmt.Errorf("%w: tool is archived or data_readonly", ErrForbidden)
	}

	maxBlobBytes := s.svc.MaxBlobBytes()
	if wsID := strings.TrimSpace(toolRec.GetString("workspace_id")); wsID != "" {
		if wsQuota, qErr := s.svc.ResolveWorkspaceQuota(wsID, nil); qErr == nil && wsQuota.MaxBlobBytes > 0 {
			maxBlobBytes = wsQuota.MaxBlobBytes
		}
	}
	normFilename, mimeType, err := ValidateBlobArchive(filename, data, maxBlobBytes)
	if err != nil {
		return nil, err
	}

	s.blobMu.Lock()
	defer s.blobMu.Unlock()

	usedBytes, err := s.totalBlobBytesForTool(normSlug)
	if err != nil {
		return nil, err
	}
	maxTotal := s.svc.MaxBlobTotalBytes()
	if usedBytes+int64(len(data)) > maxTotal {
		return nil, fmt.Errorf("%w: total blob storage limit exceeded (%d MB)", ErrQuotaExceeded, maxTotal/(1024*1024))
	}

	var pkgRec *core.Record
	existingPkg, err := s.app.FindFirstRecordByFilter(
		schema.ColBlobPackages,
		"tool_slug = {:slug} && package_id = {:pkg}",
		dbx.Params{"slug": normSlug, "pkg": pkgID},
	)
	if err == nil && existingPkg != nil {
		pkgRec = existingPkg
		pkgOwner := pkgRec.GetString("owner_id")
		toolOwner := toolRec.GetString("owner_id")
		if pkgOwner != visitor.ID && (toolOwner == "" || toolOwner != visitor.ID) {
			return nil, fmt.Errorf("%w: you do not own package %q", ErrForbidden, pkgID)
		}
		if dupRec, dupErr := s.app.FindFirstRecordByFilter(
			schema.ColBlobReleases,
			"tool_slug = {:slug} && package_id = {:pkg} && version = {:ver}",
			dbx.Params{"slug": normSlug, "pkg": pkgID, "ver": ver},
		); dupErr == nil && dupRec != nil {
			return nil, ErrVersionConflict
		} else if dupErr != nil && !errors.Is(dupErr, sql.ErrNoRows) {
			return nil, dupErr
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	sha, err := s.cas.PutBytes(data)
	if err != nil {
		return nil, err
	}

	pkgCol, err := s.app.FindCollectionByNameOrId(schema.ColBlobPackages)
	if err != nil {
		return nil, err
	}
	relCol, err := s.app.FindCollectionByNameOrId(schema.ColBlobReleases)
	if err != nil {
		return nil, err
	}

	ownerName := strings.TrimSpace(visitor.Name)
	if ownerName == "" {
		ownerName = strings.TrimSpace(visitor.Handle)
	}
	if ownerName == "" {
		ownerName = visitor.ID
	}

	var savedRel *core.Record
	if err := s.app.RunInTransaction(func(txApp core.App) error {
		if pkgRec == nil {
			pkgRec = core.NewRecord(pkgCol)
			pkgRec.Set("tool_id", toolRec.Id)
			pkgRec.Set("tool_slug", normSlug)
			pkgRec.Set("package_id", pkgID)
			pkgRec.Set("owner_id", visitor.ID)
			pkgRec.Set("owner_name", ownerName)
			pkgRec.Set("description", cleanDesc)
		} else if cleanDesc != "" {
			pkgRec.Set("description", cleanDesc)
		}
		pkgRec.Set("latest_version", ver)
		if err := txApp.Save(pkgRec); err != nil {
			return err
		}

	relRec := core.NewRecord(relCol)
	relRec.Set("tool_id", toolRec.Id)
	relRec.Set("tool_slug", normSlug)
		relRec.Set("package_id", pkgID)
		relRec.Set("version", ver)
		relRec.Set("filename", normFilename)
		relRec.Set("sha256", sha)
		relRec.Set("size", len(data))
		relRec.Set("mime", mimeType)
		relRec.Set("changelog", cleanChangelog)
		relRec.Set("owner_id", visitor.ID)
		relRec.Set("owner_name", ownerName)
		if err := txApp.Save(relRec); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				return ErrVersionConflict
			}
			return err
		}
		savedRel = relRec
		return nil
	}); err != nil {
		return nil, err
	}

	dto := recordToBlobReleaseDTO(savedRel, normSlug, baseURL, true)
	return &dto, nil
}

// DeleteBlobRelease removes one release of a blob package and updates or removes the package record.
func (s *RuntimeDataService) DeleteBlobRelease(slug, packageID, version string, actor *auth.Actor, visitor *VisitorIdentity) error {
	pkgID, err := ValidateBlobPackageID(packageID)
	if err != nil {
		return err
	}
	ver, err := ValidateBlobVersion(version)
	if err != nil {
		return err
	}

	toolRec, err := s.svc.FindToolRecord(slug)
	if err != nil {
		return err
	}
	normSlug := toolRec.GetString("slug")

	pkgRec, err := s.app.FindFirstRecordByFilter(
		schema.ColBlobPackages,
		"tool_slug = {:slug} && package_id = {:pkg}",
		dbx.Params{"slug": normSlug, "pkg": pkgID},
	)
	if err != nil {
		return err
	}

	isManager := actor != nil && s.svc.CanManageTool(actor, toolRec)
	isVisitorOwner := visitor != nil && strings.TrimSpace(visitor.ID) != "" &&
		(pkgRec.GetString("owner_id") == visitor.ID ||
			(toolRec.GetString("owner_id") != "" && toolRec.GetString("owner_id") == visitor.ID))

	if !isManager && !isVisitorOwner {
		if actor == nil && (visitor == nil || strings.TrimSpace(visitor.ID) == "") {
			return ErrUnauthorized
		}
		return ErrForbidden
	}

	s.blobMu.Lock()
	defer s.blobMu.Unlock()

	relRec, err := s.app.FindFirstRecordByFilter(
		schema.ColBlobReleases,
		"tool_slug = {:slug} && package_id = {:pkg} && version = {:ver}",
		dbx.Params{"slug": normSlug, "pkg": pkgID, "ver": ver},
	)
	if err != nil {
		return err
	}

	return s.app.RunInTransaction(func(txApp core.App) error {
		if err := txApp.Delete(relRec); err != nil {
			return err
		}
		var remaining []*core.Record
		if err := txApp.RecordQuery(schema.ColBlobReleases).
			AndWhere(dbx.HashExp{"tool_slug": normSlug, "package_id": pkgID}).
			OrderBy("created DESC", "rowid DESC").
			Limit(1).
			All(&remaining); err != nil {
			return err
		}
		if len(remaining) == 0 {
			return txApp.Delete(pkgRec)
		}
		pkgRec.Set("latest_version", remaining[0].GetString("version"))
		return txApp.Save(pkgRec)
	})
}

// ListToolBlobs returns all blob packages and their releases for a tool.
func (s *RuntimeDataService) ListToolBlobs(slug, baseURL string) ([]BlobPackageSummaryDTO, error) {
	toolRec, err := s.svc.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	normSlug := toolRec.GetString("slug")

	pkgRecords, err := s.app.FindRecordsByFilter(
		schema.ColBlobPackages,
		"tool_slug = {:slug}",
		"-updated",
		500,
		0,
		dbx.Params{"slug": normSlug},
	)
	if err != nil {
		return nil, err
	}
	var relRecords []*core.Record
	if err := s.app.RecordQuery(schema.ColBlobReleases).
		AndWhere(dbx.HashExp{"tool_slug": normSlug}).
		OrderBy("created DESC", "rowid DESC").
		Limit(5000).
		All(&relRecords); err != nil {
		return nil, err
	}

	relsByPkg := make(map[string][]BlobReleaseDTO)
	bytesByPkg := make(map[string]int64)
	latestFilenameByPkg := make(map[string]string)
	for _, r := range relRecords {
		pkgID := r.GetString("package_id")
		dto := recordToBlobReleaseDTO(r, normSlug, baseURL, false)
		relsByPkg[pkgID] = append(relsByPkg[pkgID], dto)
		bytesByPkg[pkgID] += dto.Size
		if _, ok := latestFilenameByPkg[pkgID]; !ok {
			latestFilenameByPkg[pkgID] = dto.Filename
		}
	}

	out := make([]BlobPackageSummaryDTO, 0, len(pkgRecords))
	for _, p := range pkgRecords {
		pkgID := p.GetString("package_id")
		latestVer := p.GetString("latest_version")
		versions := relsByPkg[pkgID]
		if versions == nil {
			versions = []BlobReleaseDTO{}
		}
		latestFile := latestFilenameByPkg[pkgID]
		for _, v := range versions {
			if v.Version == latestVer {
				latestFile = v.Filename
				break
			}
		}
		latestURL := ""
		if latestFile != "" {
			latestURL = blobLatestURL(baseURL, normSlug, pkgID, latestFile)
		}
		out = append(out, BlobPackageSummaryDTO{
			PackageID:    pkgID,
			OwnerID:      p.GetString("owner_id"),
			OwnerName:    p.GetString("owner_name"),
			Description:  p.GetString("description"),
			Latest:       latestVer,
			LatestURL:    latestURL,
			ReleaseCount: len(versions),
			TotalBytes:   bytesByPkg[pkgID],
			Updated:      p.GetDateTime("updated").String(),
			Versions:     versions,
		})
	}
	return out, nil
}

// GetBlobPackageVersions returns the public versions.json metadata for one package.
func (s *RuntimeDataService) GetBlobPackageVersions(slug, packageID, baseURL string) (*BlobVersionsResponse, error) {
	pkgID, err := ValidateBlobPackageID(packageID)
	if err != nil {
		return nil, err
	}
	toolRec, err := s.svc.FindToolRecord(slug)
	if err != nil {
		return nil, err
	}
	normSlug := toolRec.GetString("slug")

	pkgRec, err := s.app.FindFirstRecordByFilter(
		schema.ColBlobPackages,
		"tool_slug = {:slug} && package_id = {:pkg}",
		dbx.Params{"slug": normSlug, "pkg": pkgID},
	)
	if err != nil {
		return nil, err
	}

	var relRecords []*core.Record
	if err := s.app.RecordQuery(schema.ColBlobReleases).
		AndWhere(dbx.HashExp{"tool_slug": normSlug, "package_id": pkgID}).
		OrderBy("created DESC", "rowid DESC").
		Limit(1000).
		All(&relRecords); err != nil {
		return nil, err
	}

	latestVer := pkgRec.GetString("latest_version")
	latestFile := ""
	items := make([]BlobVersionPublicItem, 0, len(relRecords))
	for _, r := range relRecords {
		ver := r.GetString("version")
		fn := r.GetString("filename")
		if ver == latestVer || latestFile == "" {
			if ver == latestVer {
				latestFile = fn
			}
		}
		items = append(items, BlobVersionPublicItem{
			Version:    ver,
			Filename:   fn,
			URL:        blobReleaseURL(baseURL, normSlug, pkgID, ver, fn),
			SHA256:     r.GetString("sha256"),
			Size:       int64(r.GetInt("size")),
			MIME:       r.GetString("mime"),
			Changelog:  r.GetString("changelog"),
			ReleasedAt: r.GetDateTime("created").String(),
		})
	}

	latestURL := ""
	if latestFile != "" {
		latestURL = blobLatestURL(baseURL, normSlug, pkgID, latestFile)
	}
	return &BlobVersionsResponse{
		PackageID:   pkgID,
		OwnerID:     pkgRec.GetString("owner_id"),
		OwnerName:   pkgRec.GetString("owner_name"),
		Description: pkgRec.GetString("description"),
		Latest:      latestVer,
		LatestURL:   latestURL,
		Versions:    items,
	}, nil
}

// GetBlobReleaseRecord resolves a blob package and release record (supporting "latest").
func (s *RuntimeDataService) GetBlobReleaseRecord(slug, packageID, version string) (*core.Record, *core.Record, error) {
	pkgID, err := ValidateBlobPackageID(packageID)
	if err != nil {
		return nil, nil, err
	}
	toolRec, err := s.svc.FindToolRecord(slug)
	if err != nil {
		return nil, nil, err
	}
	normSlug := toolRec.GetString("slug")

	pkgRec, err := s.app.FindFirstRecordByFilter(
		schema.ColBlobPackages,
		"tool_slug = {:slug} && package_id = {:pkg}",
		dbx.Params{"slug": normSlug, "pkg": pkgID},
	)
	if err != nil {
		return nil, nil, err
	}

	targetVer := strings.TrimSpace(version)
	if strings.EqualFold(targetVer, "latest") {
		targetVer = pkgRec.GetString("latest_version")
		if targetVer == "" {
			return nil, nil, sql.ErrNoRows
		}
	} else {
		validatedVer, vErr := ValidateBlobVersion(targetVer)
		if vErr != nil {
			return nil, nil, vErr
		}
		targetVer = validatedVer
	}

	relRec, err := s.app.FindFirstRecordByFilter(
		schema.ColBlobReleases,
		"tool_slug = {:slug} && package_id = {:pkg} && version = {:ver}",
		dbx.Params{"slug": normSlug, "pkg": pkgID, "ver": targetVer},
	)
	if err != nil {
		return nil, nil, err
	}
	return pkgRec, relRec, nil
}

func (s *RuntimeDataService) totalBlobBytesForTool(normSlug string) (int64, error) {
	records, err := s.app.FindRecordsByFilter(
		schema.ColBlobReleases,
		"tool_slug = {:slug}",
		"",
		5000,
		0,
		dbx.Params{"slug": normSlug},
	)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, r := range records {
		total += int64(r.GetInt("size"))
	}
	return total, nil
}

func recordToBlobReleaseDTO(r *core.Record, normSlug, baseURL string, includeLatest bool) BlobReleaseDTO {
	pkgID := r.GetString("package_id")
	ver := r.GetString("version")
	fn := r.GetString("filename")
	dto := BlobReleaseDTO{
		PackageID:  pkgID,
		Version:    ver,
		Filename:   fn,
		SHA256:     r.GetString("sha256"),
		Size:       int64(r.GetInt("size")),
		MIME:       r.GetString("mime"),
		Changelog:  r.GetString("changelog"),
		OwnerID:    r.GetString("owner_id"),
		OwnerName:  r.GetString("owner_name"),
		ReleasedAt: r.GetDateTime("created").String(),
		URL:        blobReleaseURL(baseURL, normSlug, pkgID, ver, fn),
	}
	if includeLatest {
		dto.LatestURL = blobLatestURL(baseURL, normSlug, pkgID, fn)
	}
	return dto
}
