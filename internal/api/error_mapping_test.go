package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/errcode"
	"github.com/Sivan757/toolbay/internal/notify"
	"github.com/Sivan757/toolbay/internal/service"
)

func TestCrossPackageErrorIdentityAndHTTPMapping(t *testing.T) {
	// 1. Cross-package sentinel identity checks.
	identityPairs := []struct {
		name   string
		err    error
		target error
	}{
		{"service.ErrValidation", service.ErrValidation, errcode.ErrValidation},
		{"notify.ErrValidation", notify.ErrValidation, errcode.ErrValidation},
		{"service.ErrForbidden", service.ErrForbidden, errcode.ErrForbidden},
		{"notify.ErrForbidden", notify.ErrForbidden, errcode.ErrForbidden},
		{"service.ErrUnauthorized", service.ErrUnauthorized, errcode.ErrUnauthorized},
		{"service.ErrConflict", service.ErrConflict, errcode.ErrConflict},
		{"notify.ErrConflict", notify.ErrConflict, errcode.ErrConflict},
		{"service.ErrVersionConflict", service.ErrVersionConflict, errcode.ErrConflict},
		{"service.ErrQuotaExceeded", service.ErrQuotaExceeded, errcode.ErrQuotaExceeded},
		{"notify.ErrQuotaExceeded", notify.ErrQuotaExceeded, errcode.ErrQuotaExceeded},
		{"notify.ErrNotFound", notify.ErrNotFound, errcode.ErrNotFound},
		{"notify.ErrNotImplemented", notify.ErrNotImplemented, errcode.ErrNotImplemented},
	}
	for _, tc := range identityPairs {
		if !errors.Is(tc.err, tc.target) {
			t.Fatalf("expected %s (%v) to match %v", tc.name, tc.err, tc.target)
		}
	}

	// 2. HTTP status code & response safety mapping via handleServiceError.
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatalf("bootstrap app: %v", err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })

	var injectedErr error
	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatalf("new router: %v", err)
	}
	r.GET("/probe-error", func(e *core.RequestEvent) error {
		return handleServiceError(e, injectedErr, "item not found")
	})
	mux, err := r.BuildMux()
	if err != nil {
		t.Fatalf("build mux: %v", err)
	}

	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"validation_service", fmt.Errorf("%w: bad slug", service.ErrValidation), http.StatusBadRequest, ""},
		{"validation_notify", fmt.Errorf("%w: bad cron", notify.ErrValidation), http.StatusBadRequest, ""},
		{"unauthorized", service.ErrUnauthorized, http.StatusUnauthorized, ""},
		{"forbidden_service", service.ErrForbidden, http.StatusForbidden, ""},
		{"quota_notify", fmt.Errorf("%w: max 10 rules", notify.ErrQuotaExceeded), http.StatusForbidden, ""},
		{"not_found_sql", sql.ErrNoRows, http.StatusNotFound, ""},
		{"not_found_errcode", fmt.Errorf("%w: missing rule", notify.ErrNotFound), http.StatusNotFound, ""},
		{"conflict", fmt.Errorf("%w: duplicate slug", service.ErrConflict), http.StatusConflict, "conflict"},
		{"not_implemented", fmt.Errorf("%w: feishu_app_bot", notify.ErrNotImplemented), http.StatusNotImplemented, "not_implemented"},
		{"unexpected_db_failure", errors.New("sqlite3: database disk image is malformed"), http.StatusInternalServerError, ""},
	}

	for _, tc := range cases {
		injectedErr = tc.err
		req := httptest.NewRequest(http.MethodGet, "/probe-error", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != tc.wantStatus {
			t.Fatalf("case %s: got status %d, want %d (body=%s)", tc.name, rec.Code, tc.wantStatus, rec.Body.String())
		}
		if tc.wantCode != "" {
			var payload map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("case %s: decode JSON: %v", tc.name, err)
			}
			if payload["code"] != tc.wantCode {
				t.Fatalf("case %s: got code=%v, want %q", tc.name, payload["code"], tc.wantCode)
			}
		}
		if tc.wantStatus == http.StatusInternalServerError && strings.Contains(rec.Body.String(), "sqlite3:") {
			t.Fatalf("case %s: 500 response leaked raw internal DB error: %s", tc.name, rec.Body.String())
		}
	}
}
