package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

type mockRoundTripper func(*http.Request) (*http.Response, error)

func (f mockRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewBufferString(body)),
	}
}

func TestRemotePocketBaseRegisterLoginAndVerify(t *testing.T) {
	p := NewProvider(nil, "https://pb.example.local:6443")
	p.httpClient.Transport = mockRoundTripper(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/collections/users/records":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if _, exists := body["role"]; exists {
				t.Fatalf("registration must not send role field")
			}
			if _, exists := body["status"]; exists {
				t.Fatalf("registration must not send status field")
			}
			if _, exists := body["verified"]; exists {
				t.Fatalf("registration must not send verified field")
			}
			return jsonResponse(http.StatusOK, `{"id":"u_123","email":"alice@example.com","name":"Alice"}`), nil
		case "/api/collections/users/auth-with-password":
			return jsonResponse(http.StatusOK, `{"token":"jwt_alice_1","record":{"id":"u_123","email":"alice@example.com","name":"Alice","role":"user","status":"active"}}`), nil
		case "/api/collections/users/auth-refresh":
			authHeader := r.Header.Get("Authorization")
			if authHeader == "Bearer jwt_admin_1" {
				return jsonResponse(http.StatusOK, `{"token":"jwt_admin_1","record":{"id":"u_adm","email":"boss@example.com","name":"Boss","role":"admin","status":"active"}}`), nil
			}
			if authHeader == "Bearer jwt_suspended" {
				return jsonResponse(http.StatusOK, `{"token":"jwt_suspended","record":{"id":"u_sus","email":"sus@example.com","role":"user","status":"suspended"}}`), nil
			}
			return jsonResponse(http.StatusUnauthorized, `{"message":"unauthorized"}`), nil
		default:
			return jsonResponse(http.StatusNotFound, `{}`), nil
		}
	})

	if p.Mode() != "remote_pb" {
		t.Fatalf("expected remote_pb mode, got %s", p.Mode())
	}
	if p.RemoteHost() != "pb.example.local" {
		t.Fatalf("expected pb.example.local, got %s", p.RemoteHost())
	}

	res, err := p.Register(context.Background(), RegisterInput{
		Email:           "Alice@Example.com",
		Password:        "secret1234",
		PasswordConfirm: "secret1234",
		Name:            "Alice",
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	if res.Token != "jwt_alice_1" || res.User.ID != "u_123" || res.User.IsAdmin {
		t.Fatalf("unexpected register result: %+v", res)
	}

	adminActor, err := p.VerifyJWT(context.Background(), "jwt_admin_1")
	if err != nil || !adminActor.IsAdmin || adminActor.Role != "admin" {
		t.Fatalf("expected admin actor, got %+v err=%v", adminActor, err)
	}

	if _, err := p.VerifyJWT(context.Background(), "jwt_suspended"); err == nil {
		t.Fatal("expected suspended user token to be rejected")
	}
}
