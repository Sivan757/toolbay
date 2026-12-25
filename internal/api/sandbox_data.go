package api

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/token"
)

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

	toolRec, err := h.svc.FindToolRecordCached(targetSlug)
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

func (h *sandboxHandler) handleData(w http.ResponseWriter, r *http.Request) {
	setSandboxCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	rest := r.URL.Path
	if strings.HasPrefix(rest, "/api/v2/apps/") {
		rest = strings.TrimPrefix(rest, "/api/v2/apps/")
	} else {
		rest = strings.TrimPrefix(rest, "/_data/")
	}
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

	toolRec, err := h.svc.FindToolRecordCached(slug)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "tool not found")
		return
	}
	normSlug := toolRec.GetString("slug")
	activeVer := toolRec.GetInt("active_version")
	effLifecycle := service.EffectiveLifecycle(toolRec)
	if effLifecycle == service.LifecycleOffline {
		writeJSONError(w, http.StatusGone, "此应用已下线")
		return
	}

	switch resource {
	case "auth":
		h.handleDataAuth(w, r, normSlug, parts[2:])
		return
	case "blobs":
		h.handleDataBlobs(w, r, toolRec, parts[2:])
		return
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
			if toolRec.GetBool("data_readonly") || effLifecycle == service.LifecycleArchived {
				writeJSONError(w, http.StatusForbidden, "此应用已归档或设为只读模式，当前不可写入数据")
				return
			}
			if resource == "kv" && toolRec.GetBool("kv_readonly") {
				writeJSONError(w, http.StatusForbidden, "此应用的在线键值配置当前为只读模式，仅管理者可修改")
				return
			}
			if resource == "tables" && len(parts) > 2 {
				tail := parts[2:]
				tableName := tail[0]
				acl := service.ParseRecordTableACL(toolRec)
				mode := service.ResolveTableACL(acl, tableName)
				if mode == service.TableACLReadOnly {
					writeJSONError(w, http.StatusForbidden, "该数据表当前为公开只读模式，不可写入或修改")
					return
				}
				if mode == service.TableACLAppendOnly && !(len(tail) == 1 && r.Method == http.MethodPost) {
					writeJSONError(w, http.StatusForbidden, "该数据表当前为仅追加模式，访客不可修改或删除已有记录")
					return
				}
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
	case "backup":
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if !h.limiter.allow("backup", ClientIP(r), 10, 3) {
			writeJSONError(w, http.StatusTooManyRequests, "导出过于频繁，请稍后再试")
			return
		}
		payload, err := h.svc.ExportFullBackupJSON(normSlug)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-backup.json"`, normSlug))
		_, _ = w.Write(payload)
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
		Event   string         `json:"event"`
		Version int            `json:"version"`
		Props   map[string]any `json:"props"`
		Meta    map[string]any `json:"meta"`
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
	props := body.Props
	if len(props) == 0 {
		props = body.Meta
	}
	h.svc.RecordEventWithPropsAsync(slug, ver, body.Event, props)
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
