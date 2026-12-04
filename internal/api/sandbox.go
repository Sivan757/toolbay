package api

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/scanner"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/token"
)

//go:embed sdk.js
var sdkJS []byte

var sdkHash = computeSDKHash(sdkJS)

func computeSDKHash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])[:10]
}

var (
	headCloseRe = regexp.MustCompile(`(?i)</head>`)
	bodyCloseRe = regexp.MustCompile(`(?i)</body>`)
)

// NewSandboxServer builds the isolated HTTP server for running tools and tool-scoped data APIs.
func NewSandboxServer(addr string, svc *service.Service, signer *token.Signer, wildcardDomain string) *http.Server {
	mux := http.NewServeMux()
	h := &sandboxHandler{
		svc:          svc,
		signer:       signer,
		wildcardHost: normalizeWildcardHost(wildcardDomain),
	}

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "role": "sandbox"})
	})

	mux.HandleFunc("GET /_sdk/toolbay.js", func(w http.ResponseWriter, r *http.Request) {
		setSandboxCORS(w)
		etag := `"` + sdkHash + `"`
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("ETag", etag)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Query().Get("v") == sdkHash {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=300")
		}
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_, _ = w.Write(sdkJS)
	})

	mux.HandleFunc("/_data/", h.handleData)
	mux.HandleFunc("/t/", h.handleTool)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if slug, ok := h.extractWildcardSlug(r.Host); ok {
			h.serveTool(w, r, slug, strings.TrimPrefix(r.URL.Path, "/"), true)
			return
		}
		if r.URL.Path == "/" {
			writeJSON(w, http.StatusOK, map[string]string{
				"service": "ToolBay Sandbox Runtime",
				"hint":    "Open a tool via /t/<slug>/ or /t/<slug>/v/<version>/",
			})
			return
		}
		http.NotFound(w, r)
	})

	return &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 30 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
	}
}

type sandboxHandler struct {
	svc          *service.Service
	signer       *token.Signer
	wildcardHost string
}

func normalizeWildcardHost(raw string) string {
	_, domain := config.ParseWildcardDomain(raw)
	return stripHostPort(domain)
}

func stripHostPort(host string) string {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return ""
	}
	if parsed, _, err := net.SplitHostPort(h); err == nil {
		return strings.Trim(parsed, "[]")
	}
	if idx := strings.LastIndexByte(h, ':'); idx > 0 && !strings.Contains(h[idx+1:], "]") {
		return strings.Trim(h[:idx], "[]")
	}
	return strings.Trim(h, "[]")
}

func (h *sandboxHandler) extractWildcardSlug(reqHost string) (string, bool) {
	if h.wildcardHost == "" {
		return "", false
	}
	hostOnly := stripHostPort(reqHost)
	suffix := "." + h.wildcardHost
	if !strings.HasSuffix(hostOnly, suffix) {
		return "", false
	}
	slug := strings.TrimSuffix(hostOnly, suffix)
	if slug == "" || strings.Contains(slug, ".") {
		return "", false
	}
	return slug, true
}

func (h *sandboxHandler) handleTool(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/t/")
	if trimmed == "" {
		http.NotFound(w, r)
		return
	}

	parts := strings.SplitN(trimmed, "/", 2)
	slug := parts[0]
	rest := ""
	hasTrailing := false
	if len(parts) == 2 {
		rest = parts[1]
		hasTrailing = true
	}

	if !hasTrailing {
		target := "/t/" + slug + "/"
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusFound)
		return
	}

	h.serveTool(w, r, slug, rest, false)
}

func (h *sandboxHandler) serveTool(w http.ResponseWriter, r *http.Request, slug, rest string, wildcardMode bool) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	version := 0
	filepathRel := rest
	if strings.HasPrefix(rest, "v/") {
		vParts := strings.SplitN(strings.TrimPrefix(rest, "v/"), "/", 2)
		vNum, err := strconv.Atoi(vParts[0])
		if err != nil || vNum <= 0 {
			http.NotFound(w, r)
			return
		}
		version = vNum
		if len(vParts) == 1 {
			var target string
			if wildcardMode {
				target = fmt.Sprintf("/v/%d/", version)
			} else {
				target = fmt.Sprintf("/t/%s/v/%d/", slug, version)
			}
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		filepathRel = vParts[1]
	}

	toolRec, verRec, err := h.svc.GetVersion(slug, version)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "Failed to load tool", http.StatusInternalServerError)
		return
	}

	manifest, err := service.ParseManifest(verRec)
	if err != nil {
		http.Error(w, "Corrupt version manifest", http.StatusInternalServerError)
		return
	}

	entryFile := verRec.GetString("entry_file")
	targetFile := strings.TrimPrefix(filepathRel, "/")
	if targetFile == "" || strings.HasSuffix(targetFile, "/") {
		targetFile = path.Join(targetFile, entryFile)
	}
	targetFile = path.Clean(targetFile)
	if targetFile == "." || strings.HasPrefix(targetFile, "..") {
		http.NotFound(w, r)
		return
	}

	fileEntry, ok := manifest[targetFile]
	if !ok {
		http.NotFound(w, r)
		return
	}

	rawBytes, err := h.svc.CAS().GetBytes(fileEntry.Hash)
	if err != nil {
		http.Error(w, "Missing CAS blob", http.StatusInternalServerError)
		return
	}

	selfOrigin := requestOrigin(r)
	w.Header().Set("Content-Security-Policy", scanner.BuildCSPForOrigin(
		toolRec.GetBool("strict_csp"),
		toolRec.GetBool("allow_external_cdn"),
		selfOrigin,
	))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")

	ext := strings.ToLower(path.Ext(targetFile))
	if ext == ".html" || ext == ".htm" {
		w.Header().Set("Cache-Control", "no-store")
		tok, err := h.signer.IssueSandboxToken(toolRec.GetString("slug"), 24*time.Hour)
		if err != nil {
			http.Error(w, "Failed to sign runtime token", http.StatusInternalServerError)
			return
		}
		rendered := injectSDKContext(rawBytes, selfOrigin, toolRec, verRec.GetInt("version"), tok)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(rendered)
		return
	}

	etag := `"` + fileEntry.Hash + `"`
	w.Header().Set("ETag", etag)
	if version > 0 {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=300")
	}
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	ctype := mime.TypeByExtension(ext)
	if ctype == "" {
		ctype = http.DetectContentType(rawBytes)
	}
	w.Header().Set("Content-Type", ctype)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(rawBytes)
}

func injectSDKContext(html []byte, selfOrigin string, toolRec *core.Record, version int, tok string) []byte {
	slug := toolRec.GetString("slug")
	ctxPayload := map[string]any{
		"slug":     slug,
		"version":  version,
		"readOnly": toolRec.GetBool("data_readonly"),
		"apiBase":  selfOrigin + "/_data/" + slug,
		"token":    tok,
	}
	ctxJSON, _ := json.Marshal(ctxPayload)
	snippet := fmt.Sprintf(
		`<script>window.__TOOLBAY_CTX__=%s;</script><script src="%s/_sdk/toolbay.js?v=%s"></script>`,
		string(ctxJSON),
		selfOrigin,
		sdkHash,
	)

	if loc := headCloseRe.FindIndex(html); loc != nil {
		var buf bytes.Buffer
		buf.Write(html[:loc[0]])
		buf.WriteString(snippet)
		buf.Write(html[loc[0]:])
		return buf.Bytes()
	}
	if loc := bodyCloseRe.FindIndex(html); loc != nil {
		var buf bytes.Buffer
		buf.Write(html[:loc[0]])
		buf.WriteString(snippet)
		buf.Write(html[loc[0]:])
		return buf.Bytes()
	}
	return append([]byte(snippet), html...)
}

func (h *sandboxHandler) handleData(w http.ResponseWriter, r *http.Request) {
	setSandboxCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	rest := strings.TrimPrefix(r.URL.Path, "/_data/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) < 2 {
		writeJSONError(w, http.StatusNotFound, "invalid data path")
		return
	}
	slug := parts[0]
	resource := parts[1]

	if hostSlug, ok := h.extractWildcardSlug(r.Host); ok && hostSlug != slug {
		writeJSONError(w, http.StatusForbidden, "tool slug mismatch for host")
		return
	}

	rawToken := strings.TrimSpace(r.Header.Get("X-ToolBay-Token"))
	if rawToken == "" {
		rawToken = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	if rawToken == "" {
		writeJSONError(w, http.StatusUnauthorized, "missing X-ToolBay-Token")
		return
	}
	if _, err := h.signer.VerifySandboxToken(rawToken, slug); err != nil {
		writeJSONError(w, http.StatusForbidden, err.Error())
		return
	}

	toolRec, err := h.svc.FindToolRecord(slug)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "tool not found")
		return
	}
	if toolRec.GetBool("data_readonly") && isMutatingMethod(r.Method) {
		writeJSONError(w, http.StatusForbidden, "tool data is currently set to read-only")
		return
	}

	switch resource {
	case "kv":
		h.handleDataKV(w, r, slug, parts[2:])
	case "tables":
		h.handleDataTables(w, r, slug, parts[2:])
	case "export":
		h.handleDataExport(w, r, slug, parts[2:])
	default:
		writeJSONError(w, http.StatusNotFound, "unknown data resource")
	}
}

func (h *sandboxHandler) handleDataKV(w http.ResponseWriter, r *http.Request, slug string, tail []string) {
	if len(tail) == 0 {
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		items, err := h.svc.ListKV(slug)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
		return
	}

	key := tail[0]
	switch r.Method {
	case http.MethodGet:
		entry, err := h.svc.GetKV(slug, key)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeJSONError(w, http.StatusNotFound, "key not found")
				return
			}
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, entry)
	case http.MethodPut, http.MethodPost:
		var body struct {
			Value any `json:"value"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*1024*1024)).Decode(&body); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
			return
		}
		entry, err := h.svc.SetKV(slug, key, body.Value, "tool:"+slug)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, entry)
	case http.MethodDelete:
		if err := h.svc.DeleteKV(slug, key); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeJSONError(w, http.StatusNotFound, "key not found")
				return
			}
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *sandboxHandler) handleDataTables(w http.ResponseWriter, r *http.Request, slug string, tail []string) {
	if len(tail) == 0 {
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		tables, err := h.svc.ListTables(slug)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": tables})
		return
	}

	tableName := tail[0]
	if len(tail) == 1 {
		switch r.Method {
		case http.MethodGet:
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			rows, err := h.svc.ListRows(slug, tableName, limit)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": rows})
		case http.MethodPost:
			var body struct {
				Data map[string]any `json:"data"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*1024*1024)).Decode(&body); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
				return
			}
			row, err := h.svc.AddRow(slug, tableName, body.Data, "tool:"+slug)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, row)
		case http.MethodDelete:
			deleted, err := h.svc.ClearTable(slug, tableName)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]int{"deleted": deleted})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}

	rowID := tail[1]
	switch r.Method {
	case http.MethodPatch, http.MethodPut:
		var body struct {
			Data map[string]any `json:"data"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*1024*1024)).Decode(&body); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
			return
		}
		row, err := h.svc.UpdateRow(slug, tableName, rowID, body.Data, r.Method == http.MethodPut)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeJSONError(w, http.StatusNotFound, "row not found")
				return
			}
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, row)
	case http.MethodDelete:
		if err := h.svc.DeleteRow(slug, tableName, rowID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeJSONError(w, http.StatusNotFound, "row not found")
				return
			}
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *sandboxHandler) handleDataExport(w http.ResponseWriter, r *http.Request, slug string, tail []string) {
	if r.Method != http.MethodGet || len(tail) == 0 {
		writeJSONError(w, http.StatusBadRequest, "missing table name")
		return
	}
	tableName := tail[0]
	format := strings.ToLower(r.URL.Query().Get("format"))
	if format == "json" {
		payload, err := h.svc.ExportTableJSON(slug, tableName)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.json"`, slug, tableName))
		_, _ = w.Write(payload)
		return
	}
	payload, err := h.svc.ExportTableCSV(slug, tableName)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.csv"`, slug, tableName))
	_, _ = w.Write(payload)
}

func setSandboxCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-ToolBay-Token")
}

func requestOrigin(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func isMutatingMethod(m string) bool {
	return m == http.MethodPost || m == http.MethodPut || m == http.MethodPatch || m == http.MethodDelete
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
