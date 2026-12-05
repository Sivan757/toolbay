package api

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	stdhtml "html"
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
	ogTitleRe   = regexp.MustCompile(`(?i)property\s*=\s*["']og:title["']`)
)

// NewSandboxServer builds the isolated HTTP server for running tools and tool-scoped data APIs.
func NewSandboxServer(addr string, svc *service.Service, signer *token.Signer, wildcardDomain, studioURL string) *http.Server {
	mux := http.NewServeMux()
	h := &sandboxHandler{
		svc:          svc,
		signer:       signer,
		wildcardHost: normalizeWildcardHost(wildcardDomain),
		studioURL:    strings.TrimRight(strings.TrimSpace(studioURL), "/"),
		limiter:      newRateLimiter(),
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

	mux.HandleFunc("/_unlock", func(w http.ResponseWriter, r *http.Request) {
		slug, _ := h.extractWildcardSlug(r.Host)
		h.handleUnlock(w, r, slug)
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
	studioURL    string
	limiter      *rateLimiter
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

	if rest == "_unlock" {
		h.handleUnlock(w, r, slug)
		return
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

func (h *sandboxHandler) handleUnlock(w http.ResponseWriter, r *http.Request, routeSlug string) {
	if r.Method == http.MethodOptions {
		setSandboxCORS(w)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !h.limiter.allow("unlock", ClientIP(r), 10, 5) {
		writeJSONError(w, http.StatusTooManyRequests, "尝试次数过多，请稍后再试")
		return
	}

	var reqSlug, passcode string
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		var body struct {
			Slug     string `json:"slug"`
			Passcode string `json:"passcode"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&body); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
			return
		}
		reqSlug = strings.TrimSpace(body.Slug)
		passcode = strings.TrimSpace(body.Passcode)
	} else {
		if err := r.ParseForm(); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid form payload")
			return
		}
		reqSlug = strings.TrimSpace(r.FormValue("slug"))
		passcode = strings.TrimSpace(r.FormValue("passcode"))
	}

	targetSlug := strings.TrimSpace(routeSlug)
	if targetSlug == "" {
		targetSlug = reqSlug
	}
	if targetSlug == "" {
		writeJSONError(w, http.StatusBadRequest, "missing tool slug")
		return
	}
	if h.svc == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}

	toolRec, err := h.svc.FindToolRecord(targetSlug)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "tool not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to look up tool")
		return
	}

	normSlug := toolRec.GetString("slug")
	storedHash := toolRec.GetString("access_code_hash")
	if storedHash == "" {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}

	candidateHash := token.HashPasscode(normSlug, passcode)
	if subtle.ConstantTimeCompare([]byte(candidateHash), []byte(storedHash)) != 1 {
		writeJSONError(w, http.StatusUnauthorized, "访问密码不正确")
		return
	}

	cookieTok, err := h.signer.IssuePasscodeCookie(normSlug, passcodeCookiePrefix(storedHash), 7*24*time.Hour)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to issue unlock cookie")
		return
	}
	setPasscodeCookie(w, r, normSlug, cookieTok)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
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

	selfOrigin := requestOrigin(r)
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")

	normSlug := toolRec.GetString("slug")
	ext := strings.ToLower(path.Ext(targetFile))
	isHTML := ext == ".html" || ext == ".htm"

	hasPreviewToken := false
	if previewTok := strings.TrimSpace(r.URL.Query().Get("tb_preview_token")); previewTok != "" {
		if _, err := h.signer.VerifyPreviewToken(previewTok, normSlug); err == nil {
			hasPreviewToken = true
		}
	}
	isPreview := hasPreviewToken || r.URL.Query().Get("_tb_preview") == "1"

	storedHash := toolRec.GetString("access_code_hash")
	if storedHash != "" {
		unlocked := hasPreviewToken
		if !unlocked {
			if c, err := r.Cookie(passcodeCookieName(normSlug)); err == nil {
				if _, err := h.signer.VerifyPasscodeCookie(c.Value, normSlug, passcodeCookiePrefix(storedHash)); err == nil {
					unlocked = true
				}
			}
		}
		if !unlocked {
			if isHTML {
				w.Header().Set("Content-Security-Policy", scanner.BuildCSPForOrigin(true, false, selfOrigin))
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				if r.Method == http.MethodHead {
					return
				}
				unlockPath := "/t/" + normSlug + "/_unlock"
				if wildcardMode {
					unlockPath = "/_unlock"
				}
				_, _ = w.Write(renderPasscodePromptHTML(toolRec.GetString("name"), unlockPath))
				return
			}
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		if hasPreviewToken && isHTML {
			if cookieTok, err := h.signer.IssuePasscodeCookie(normSlug, passcodeCookiePrefix(storedHash), 7*24*time.Hour); err == nil {
				setPasscodeCookie(w, r, normSlug, cookieTok)
			}
		}
	}

	rawBytes, err := h.svc.CAS().GetBytes(fileEntry.Hash)
	if err != nil {
		http.Error(w, "Missing CAS blob", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Security-Policy", scanner.BuildCSPForOrigin(
		toolRec.GetBool("strict_csp"),
		toolRec.GetBool("allow_external_cdn"),
		selfOrigin,
	))

	if isHTML {
		w.Header().Set("Cache-Control", "no-store")
		tok, err := h.signer.IssueSandboxToken(normSlug, 24*time.Hour)
		if err != nil {
			http.Error(w, "Failed to sign runtime token", http.StatusInternalServerError)
			return
		}
		verNum := verRec.GetInt("version")
		if !isPreview && r.Method == http.MethodGet {
			h.svc.RecordPageViewAsync(normSlug, verNum, dailyVisitorHash(normSlug, r))
		}
		rendered := injectSDKContext(rawBytes, selfOrigin, h.studioURL, toolRec, verNum, tok, isPreview)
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

func injectSDKContext(html []byte, selfOrigin, studioURL string, toolRec *core.Record, version int, tok string, isPreview bool) []byte {
	slug := toolRec.GetString("slug")
	toolName := toolRec.GetString("name")
	toolDesc := toolRec.GetString("description")

	ogSnippet := ""
	if !ogTitleRe.Match(html) {
		ogSnippet = fmt.Sprintf(
			`<meta property="og:title" content="%s"><meta property="og:description" content="%s">`,
			stdhtml.EscapeString(toolName),
			stdhtml.EscapeString(toolDesc),
		)
	}

	ctxPayload := map[string]any{
		"slug":      slug,
		"toolName":  toolName,
		"version":   version,
		"readOnly":  toolRec.GetBool("data_readonly"),
		"preview":   isPreview,
		"studioUrl": studioURL,
		"apiBase":   selfOrigin + "/_data/" + slug,
		"token":     tok,
	}
	ctxJSON, _ := json.Marshal(ctxPayload)
	snippet := fmt.Sprintf(
		`%s<script>window.__TOOLBAY_CTX__=%s;</script><script src="%s/_sdk/toolbay.js?v=%s"></script>`,
		ogSnippet,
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

	if h.svc == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}

	toolRec, err := h.svc.FindToolRecord(slug)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "tool not found")
		return
	}
	normSlug := toolRec.GetString("slug")
	activeVer := toolRec.GetInt("active_version")

	switch resource {
	case "track":
		h.handleDataTrack(w, r, normSlug, activeVer)
		return
	case "feedback":
		h.handleDataFeedback(w, r, normSlug, activeVer)
		return
	case "kv", "tables":
		if isMutatingMethod(r.Method) {
			if !h.limiter.allow("data_write", ClientIP(r), 60, 20) {
				writeJSONError(w, http.StatusTooManyRequests, "写入过于频繁，请稍后再试")
				return
			}
			if toolRec.GetBool("data_readonly") {
				writeJSONError(w, http.StatusForbidden, "tool data is currently set to read-only")
				return
			}
		}
		var mutated bool
		if resource == "kv" {
			mutated = h.handleDataKV(w, r, normSlug, parts[2:])
		} else {
			mutated = h.handleDataTables(w, r, normSlug, parts[2:])
		}
		if mutated {
			h.svc.RecordEventAsync(normSlug, activeVer, "data_write")
		}
	case "export":
		h.handleDataExport(w, r, normSlug, parts[2:])
	default:
		writeJSONError(w, http.StatusNotFound, "unknown data resource")
	}
}

func (h *sandboxHandler) handleDataTrack(w http.ResponseWriter, r *http.Request, slug string, activeVer int) {
	if !h.limiter.allow("track", ClientIP(r), 120, 30) {
		writeJSONError(w, http.StatusTooManyRequests, "请求过于频繁，请稍后再试")
		return
	}
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		Event   string `json:"event"`
		Version int    `json:"version"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if err := service.ValidateEventName(body.Event); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	ver := body.Version
	if ver <= 0 {
		ver = activeVer
	}
	h.svc.RecordEventAsync(slug, ver, body.Event)
	writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}

func (h *sandboxHandler) handleDataFeedback(w http.ResponseWriter, r *http.Request, slug string, activeVer int) {
	if !h.limiter.allow("feedback", ClientIP(r), 10, 5) {
		writeJSONError(w, http.StatusTooManyRequests, "反馈提交过于频繁，请稍后再试")
		return
	}
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body service.CreateFeedbackInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if body.Version <= 0 {
		body.Version = activeVer
	}
	item, err := h.svc.CreateFeedback(slug, body)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"item": item})
}

func (h *sandboxHandler) handleDataKV(w http.ResponseWriter, r *http.Request, slug string, tail []string) bool {
	if len(tail) == 0 {
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return false
		}
		items, err := h.svc.ListKV(slug)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return false
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
		return false
	}

	key := tail[0]
	switch r.Method {
	case http.MethodGet:
		entry, err := h.svc.GetKV(slug, key)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeJSONError(w, http.StatusNotFound, "key not found")
				return false
			}
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return false
		}
		writeJSON(w, http.StatusOK, entry)
		return false
	case http.MethodPut, http.MethodPost:
		var body struct {
			Value any `json:"value"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*1024*1024)).Decode(&body); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
			return false
		}
		entry, err := h.svc.SetKV(slug, key, body.Value, "tool:"+slug)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return false
		}
		writeJSON(w, http.StatusOK, entry)
		return true
	case http.MethodDelete:
		if err := h.svc.DeleteKV(slug, key); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeJSONError(w, http.StatusNotFound, "key not found")
				return false
			}
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return false
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
		return true
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return false
	}
}

func (h *sandboxHandler) handleDataTables(w http.ResponseWriter, r *http.Request, slug string, tail []string) bool {
	if len(tail) == 0 {
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return false
		}
		tables, err := h.svc.ListTables(slug)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return false
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": tables})
		return false
	}

	tableName := tail[0]
	if len(tail) == 1 {
		switch r.Method {
		case http.MethodGet:
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			rows, err := h.svc.ListRows(slug, tableName, limit)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return false
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": rows})
			return false
		case http.MethodPost:
			var body struct {
				Data map[string]any `json:"data"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*1024*1024)).Decode(&body); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
				return false
			}
			row, err := h.svc.AddRow(slug, tableName, body.Data, "tool:"+slug)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return false
			}
			writeJSON(w, http.StatusCreated, row)
			return true
		case http.MethodDelete:
			deleted, err := h.svc.ClearTable(slug, tableName)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return false
			}
			writeJSON(w, http.StatusOK, map[string]int{"deleted": deleted})
			return true
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return false
		}
	}

	rowID := tail[1]
	switch r.Method {
	case http.MethodPatch, http.MethodPut:
		var body struct {
			Data map[string]any `json:"data"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*1024*1024)).Decode(&body); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
			return false
		}
		row, err := h.svc.UpdateRow(slug, tableName, rowID, body.Data, r.Method == http.MethodPut)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeJSONError(w, http.StatusNotFound, "row not found")
				return false
			}
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return false
		}
		writeJSON(w, http.StatusOK, row)
		return true
	case http.MethodDelete:
		if err := h.svc.DeleteRow(slug, tableName, rowID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeJSONError(w, http.StatusNotFound, "row not found")
				return false
			}
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return false
		}
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
		return true
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return false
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

func passcodeCookieName(slug string) string {
	return "tb_pass_" + slug
}

func passcodeCookiePrefix(hash string) string {
	if len(hash) > 16 {
		return hash[:16]
	}
	return hash
}

func setPasscodeCookie(w http.ResponseWriter, r *http.Request, slug, val string) {
	http.SetCookie(w, &http.Cookie{
		Name:     passcodeCookieName(slug),
		Value:    val,
		Path:     "/",
		MaxAge:   604800,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPSRequest(r),
	})
}

func isHTTPSRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func dailyVisitorHash(slug string, r *http.Request) string {
	raw := slug + "|" + service.TodayShanghai() + "|" + ClientIP(r) + "|" + r.UserAgent()
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:16])
}

func renderPasscodePromptHTML(toolName, unlockPath string) []byte {
	safeName := stdhtml.EscapeString(toolName)
	if safeName == "" {
		safeName = "受保护的微应用"
	}
	unlockJSON, _ := json.Marshal(unlockPath)
	page := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>%s · 访问验证</title>
<style>
*{box-sizing:border-box}
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;padding:24px;background:#f8f9fa;color:#111827;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif}
.card{width:100%%;max-width:380px;background:#ffffff;border:1px solid #e5e7eb;border-radius:16px;padding:28px 24px;box-shadow:0 10px 30px rgba(15,23,42,.06)}
.badge{display:inline-flex;align-items:center;gap:6px;padding:4px 10px;border-radius:999px;background:#f1f5f9;color:#475569;font-size:12px;font-weight:600;margin-bottom:14px}
h1{margin:0 0 8px;font-size:19px;font-weight:650;color:#0f172a}
p{margin:0 0 18px;font-size:13px;line-height:1.5;color:#64748b}
input{width:100%%;height:42px;padding:0 12px;border:1px solid #d1d5db;border-radius:10px;font-size:14px;outline:none;background:#f9fafb;color:#111827}
input:focus{border-color:#0f172a;background:#ffffff}
button{margin-top:12px;width:100%%;height:42px;border:none;border-radius:10px;background:#0f172a;color:#ffffff;font-size:14px;font-weight:600;cursor:pointer}
button:disabled{opacity:.6;cursor:not-allowed}
.err{margin-top:10px;font-size:12px;color:#dc2626;min-height:18px}
</style>
</head>
<body>
<div class="card">
  <div class="badge">ToolBay 访问保护</div>
  <h1>%s</h1>
  <p>此微应用已设置访问密码，请输入密码后继续使用。</p>
  <form id="unlockForm">
    <input id="passInput" type="password" placeholder="请输入访问密码" autocomplete="current-password" required autofocus>
    <button id="submitBtn" type="submit">验证并打开</button>
    <div id="errMsg" class="err"></div>
  </form>
</div>
<script>
(function(){
  var form = document.getElementById('unlockForm');
  var input = document.getElementById('passInput');
  var btn = document.getElementById('submitBtn');
  var errEl = document.getElementById('errMsg');
  var endpoint = %s;
  form.addEventListener('submit', async function(e){
    e.preventDefault();
    errEl.textContent = '';
    btn.disabled = true;
    try {
      var res = await fetch(endpoint, {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({ passcode: input.value })
      });
      if (!res.ok) {
        var data = {};
        try { data = await res.json(); } catch(_) {}
        errEl.textContent = data.error || '访问密码不正确';
        btn.disabled = false;
        input.focus();
        return;
      }
      window.location.reload();
    } catch (_) {
      errEl.textContent = '网络请求失败，请重试';
      btn.disabled = false;
    }
  });
})();
</script>
</body>
</html>`, safeName, safeName, string(unlockJSON))
	return []byte(page)
}

func setSandboxCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-ToolBay-Token")
}

func requestOrigin(r *http.Request) string {
	scheme := "http"
	if isHTTPSRequest(r) {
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
