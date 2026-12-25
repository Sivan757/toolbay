package api

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/service"
)

func (h *sandboxHandler) handleDataBlobs(w http.ResponseWriter, r *http.Request, toolRec *core.Record, tail []string) {
	normSlug := toolRec.GetString("slug")
	effLifecycle := service.EffectiveLifecycle(toolRec)
	selfOrigin := requestOrigin(r)

	if len(tail) == 0 {
		switch r.Method {
		case http.MethodGet:
			items, err := h.svc.ListToolBlobs(normSlug, selfOrigin)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items})
			return
		case http.MethodPost:
			if !h.limiter.allow("blob_upload", ClientIP(r), 15, 5) {
				writeJSONError(w, http.StatusTooManyRequests, "上传过于频繁，请稍后再试")
				return
			}
			visitor := h.extractVisitorIdentity(r, normSlug)
			if visitor == nil {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized: visitor login required")
				return
			}
			if toolRec.GetBool("data_readonly") || effLifecycle == service.LifecycleArchived {
				writeJSONError(w, http.StatusForbidden, "此应用已归档或设为只读模式，当前不可上传资源包")
				return
			}

			maxBytes := h.svc.MaxBlobBytes()
			r.Body = http.MaxBytesReader(w, r.Body, maxBytes+1024*1024)
			if err := r.ParseMultipartForm(maxBytes + 1024*1024); err != nil {
				writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid multipart upload: %v", err))
				return
			}
			if r.MultipartForm != nil {
				defer r.MultipartForm.RemoveAll()
			}
			f, header, err := r.FormFile("file")
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, "missing file multipart field")
				return
			}
			defer f.Close()
			data, err := readAllWithLimit(f, maxBytes+1)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			if int64(len(data)) > maxBytes {
				writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("archive exceeds max allowed size of %d bytes", maxBytes))
				return
			}

			pkgID := r.FormValue("package_id")
			version := r.FormValue("version")
			changelog := r.FormValue("changelog")
			description := r.FormValue("description")

			rel, err := h.svc.UploadBlobRelease(normSlug, pkgID, version, header.Filename, data, changelog, description, visitor, selfOrigin)
			if err != nil {
				switch {
				case errors.Is(err, service.ErrUnauthorized):
					writeJSONError(w, http.StatusUnauthorized, err.Error())
				case errors.Is(err, service.ErrForbidden), errors.Is(err, service.ErrQuotaExceeded):
					writeJSONError(w, http.StatusForbidden, err.Error())
				case errors.Is(err, service.ErrVersionConflict):
					writeJSONError(w, http.StatusConflict, err.Error())
				default:
					writeJSONError(w, http.StatusBadRequest, err.Error())
				}
				return
			}
			h.svc.RecordEventAsync(normSlug, toolRec.GetInt("active_version"), "data_write")
			writeJSON(w, http.StatusCreated, map[string]any{
				"url":         rel.URL,
				"latestUrl":   rel.LatestURL,
				"versionsUrl": selfOrigin + "/_blobs/" + normSlug + "/" + rel.PackageID + "/versions.json",
				"packageId":   rel.PackageID,
				"version":     rel.Version,
				"filename":    rel.Filename,
				"sha256":      rel.SHA256,
				"size":        rel.Size,
				"mime":        rel.MIME,
				"changelog":   rel.Changelog,
				"ownerId":     rel.OwnerID,
				"ownerName":   rel.OwnerName,
				"releasedAt":  rel.ReleasedAt,
			})
			return
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
	}

	if len(tail) == 2 && r.Method == http.MethodDelete {
		visitor := h.extractVisitorIdentity(r, normSlug)
		if visitor == nil {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized: visitor login required")
			return
		}
		if toolRec.GetBool("data_readonly") || effLifecycle == service.LifecycleArchived {
			writeJSONError(w, http.StatusForbidden, "此应用已归档或设为只读模式，当前不可删除资源包")
			return
		}
		if err := h.svc.DeleteBlobRelease(normSlug, tail[0], tail[1], nil, visitor); err != nil {
			switch {
			case errors.Is(err, service.ErrUnauthorized):
				writeJSONError(w, http.StatusUnauthorized, err.Error())
			case errors.Is(err, service.ErrForbidden):
				writeJSONError(w, http.StatusForbidden, err.Error())
			case errors.Is(err, sql.ErrNoRows):
				writeJSONError(w, http.StatusNotFound, "blob release not found")
			default:
				writeJSONError(w, http.StatusBadRequest, err.Error())
			}
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
		return
	}

	writeJSONError(w, http.StatusNotFound, "invalid blobs endpoint")
}

func readAllWithLimit(r interface{ Read([]byte) (int, error) }, limit int64) ([]byte, error) {
	var buf bytes.Buffer
	tmp := make([]byte, 32*1024)
	for {
		n, err := r.Read(tmp)
		if n > 0 {
			if int64(buf.Len()+n) > limit {
				buf.Write(tmp[:limit-int64(buf.Len())])
				return buf.Bytes(), nil
			}
			buf.Write(tmp[:n])
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

func (h *sandboxHandler) handleBlobs(w http.ResponseWriter, r *http.Request) {
	setSandboxCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/_blobs/"), "/")
	parts := strings.Split(rest, "/")
	if len(parts) < 3 || len(parts) > 4 {
		http.NotFound(w, r)
		return
	}
	slug := parts[0]
	pkgID := parts[1]

	if hostSlug, ok := h.extractWildcardSlug(r.Host); ok && hostSlug != slug {
		writeJSONError(w, http.StatusForbidden, "tool slug mismatch for host")
		return
	}
	if h.svc == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}

	toolRec, err := h.svc.FindToolRecord(slug)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to load tool")
		return
	}
	normSlug := toolRec.GetString("slug")
	if service.EffectiveLifecycle(toolRec) == service.LifecycleOffline {
		http.Error(w, "Tool is offline", http.StatusGone)
		return
	}
	if !h.checkToolUnlockedForAuxiliary(r, toolRec, normSlug) {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	if len(parts) == 3 {
		if parts[2] != "versions.json" {
			http.NotFound(w, r)
			return
		}
		resp, err := h.svc.GetBlobPackageVersions(normSlug, pkgID, requestOrigin(r))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				http.NotFound(w, r)
				return
			}
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		setHeaderIfEmpty(w.Header(), "X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-cache")
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			return
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}

	version := parts[2]
	filename := parts[3]
	_, relRec, err := h.svc.GetBlobReleaseRecord(normSlug, pkgID, version)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	storedFilename := relRec.GetString("filename")
	mimeType := relRec.GetString("mime")
	filenameOK := filename == storedFilename ||
		(mimeType == "application/zip" && filename == "plugin.zip") ||
		(mimeType == "application/gzip" && (filename == "plugin.tgz" || filename == "plugin.tar.gz"))
	if !filenameOK {
		http.NotFound(w, r)
		return
	}

	sha := relRec.GetString("sha256")
	rawBytes, err := h.svc.CAS().GetReadOnlyBytes(sha)
	if err != nil {
		http.Error(w, "Missing CAS blob", http.StatusInternalServerError)
		return
	}

	etag := `"` + sha + `"`
	setHeaderIfEmpty(w.Header(), "X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, storedFilename))
	w.Header().Set("ETag", etag)
	if strings.EqualFold(version, "latest") {
		w.Header().Set("Cache-Control", "public, max-age=60")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(rawBytes)))
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = w.Write(rawBytes)
}
