package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/Sivan757/toolbay/internal/service"
)

func visitorAuthCookieName(slug string) string {
	return "tb_vauth_" + slug
}

func (h *sandboxHandler) extractVisitorIdentity(r *http.Request, normSlug string) *service.VisitorIdentity {
	if h.signer == nil || r == nil {
		return nil
	}
	c, err := r.Cookie(visitorAuthCookieName(normSlug))
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return nil
	}
	claims, err := h.signer.VerifyVisitorSession(c.Value, normSlug)
	if err != nil {
		return nil
	}
	return &service.VisitorIdentity{
		ID:     claims.UserID,
		Name:   claims.Name,
		Handle: claims.Handle,
		Avatar: claims.Avatar,
	}
}

func (h *sandboxHandler) handleDataAuth(w http.ResponseWriter, r *http.Request, normSlug string, tail []string) {
	if len(tail) != 1 {
		writeJSONError(w, http.StatusNotFound, "unknown auth endpoint")
		return
	}
	switch tail[0] {
	case "me":
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		visitor := h.extractVisitorIdentity(r, normSlug)
		writeJSON(w, http.StatusOK, map[string]any{"user": visitor})
	case "exchange":
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var body struct {
			Code string `json:"code"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&body); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid JSON payload")
			return
		}
		claims, err := h.signer.VerifyVisitorCode(strings.TrimSpace(body.Code), normSlug)
		if err != nil {
			writeJSONError(w, http.StatusUnauthorized, "invalid or expired auth code")
			return
		}
		sessTok, err := h.signer.IssueVisitorSession(normSlug, claims.UserID, claims.Name, claims.Handle, claims.Avatar, 7*24*time.Hour)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "failed to issue visitor session")
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     visitorAuthCookieName(normSlug),
			Value:    sessTok,
			Path:     "/",
			MaxAge:   604800,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   isHTTPSRequest(r),
		})
		writeJSON(w, http.StatusOK, map[string]any{
			"user": service.VisitorIdentity{
				ID:     claims.UserID,
				Name:   claims.Name,
				Handle: claims.Handle,
				Avatar: claims.Avatar,
			},
		})
	case "logout":
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     visitorAuthCookieName(normSlug),
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   isHTTPSRequest(r),
		})
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeJSONError(w, http.StatusNotFound, "unknown auth endpoint")
	}
}
