package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/token"
)

func TestV2SourceEditorListReadHotEditAndSandboxRefresh(t *testing.T) {
	mux, svc, authProvider := setupManagementTestMux(t, false)

	owner, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email: "editor-owner@example.com", Password: "kivwmx1275", PasswordConfirm: "kivwmx1275", Name: "EditorOwner",
	})
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	outsider, err := authProvider.Register(t.Context(), auth.RegisterInput{
		Email: "editor-outsider@example.com", Password: "kivwmx1275", PasswordConfirm: "kivwmx1275", Name: "Outsider",
	})
	if err != nil {
		t.Fatalf("register outsider: %v", err)
	}

	pub := doJSONReq(t, mux, http.MethodPost, "/api/toolbay/tools/publish", owner.Token, map[string]any{
		"slug": "live-edit-app", "name": "Live Edit", "visibility": "public", "html": "<html><body><h1>Version 1</h1></body></html>",
	})
	if pub.Code != http.StatusCreated {
		t.Fatalf("publish v1: %d %s", pub.Code, pub.Body.String())
	}

	// 1. Outsider is forbidden from reading source files.
	if rec := doJSONReq(t, mux, http.MethodGet, "/api/v2/tools/live-edit-app/versions/1/files", outsider.Token, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for outsider, got %d", rec.Code)
	}

	// 2. Owner lists files and reads index.html.
	listRec := doJSONReq(t, mux, http.MethodGet, "/api/v2/tools/live-edit-app/versions/active/files", owner.Token, nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list files: %d %s", listRec.Code, listRec.Body.String())
	}
	var listResp service.VersionFilesResponse
	_ = json.Unmarshal(listRec.Body.Bytes(), &listResp)
	if listResp.Version != 1 || len(listResp.Files) != 1 || listResp.Files[0].Path != "index.html" || !listResp.Files[0].Editable {
		t.Fatalf("unexpected file list: %+v", listResp)
	}

	fileRec := doJSONReq(t, mux, http.MethodGet, "/api/v2/tools/live-edit-app/versions/1/file?path=index.html", owner.Token, nil)
	if fileRec.Code != http.StatusOK || !strings.Contains(fileRec.Body.String(), "Version 1") {
		t.Fatalf("read file: %d %s", fileRec.Code, fileRec.Body.String())
	}

	// 3. Path traversal is strictly rejected with 400.
	if badRec := doJSONReq(t, mux, http.MethodGet, "/api/v2/tools/live-edit-app/versions/1/file?path=../etc/passwd", owner.Token, nil); badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on path traversal, got %d", badRec.Code)
	}

	// 4. Inline hot-edit modifies index.html and adds style.css -> creates & activates v2 multi-file bundle.
	editRec := doJSONReq(t, mux, http.MethodPost, "/api/v2/tools/live-edit-app/versions/1/files", owner.Token, map[string]any{
		"files": map[string]string{
			"index.html": "<html><head><link rel=\"stylesheet\" href=\"style.css\"></head><body><h1>Version 2 Live</h1></body></html>",
			"style.css":  "h1 { color: #2347E5; }",
		},
		"changelog": "在线热改标题并新增样式",
	})
	if editRec.Code != http.StatusCreated {
		t.Fatalf("hot-edit v2: %d %s", editRec.Code, editRec.Body.String())
	}
	listV2 := doJSONReq(t, mux, http.MethodGet, "/api/v2/tools/live-edit-app/versions/2/files", owner.Token, nil)
	if listV2.Code != http.StatusOK {
		t.Fatalf("list v2 files: %d %s", listV2.Code, listV2.Body.String())
	}
	var listV2Resp service.VersionFilesResponse
	_ = json.Unmarshal(listV2.Body.Bytes(), &listV2Resp)
	if listV2Resp.Version != 2 || len(listV2Resp.Files) != 2 {
		t.Fatalf("expected 2 files in v2, got %+v", listV2Resp)
	}

	// 5. Verify sandbox serves v2 immediately, and rollback to v1 restores Version 1.
	sbMux := NewSandboxServer(":0", svc, token.NewSigner("0123456789abcdef0123456789abcdef"), "", "", nil).Handler
	w := httptest.NewRecorder()
	sbMux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:6081/t/live-edit-app/", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Version 2 Live") {
		t.Fatalf("expected v2 in sandbox, got %d %s", w.Code, w.Body.String())
	}
	if _, err := svc.ActivateVersion("live-edit-app", 1, &owner.User); err != nil {
		t.Fatalf("rollback to v1: %v", err)
	}
	w2 := httptest.NewRecorder()
	sbMux.ServeHTTP(w2, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:6081/t/live-edit-app/", nil))
	if w2.Code != http.StatusOK || !strings.Contains(w2.Body.String(), "Version 1") {
		t.Fatalf("expected v1 restored after rollback, got %d", w2.Code)
	}
}
