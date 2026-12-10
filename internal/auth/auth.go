package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/pocketbase/pocketbase/core"
)

var handleRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,31}$`)

// Actor represents an authenticated ToolBay user or superuser.
type Actor struct {
	ID           string   `json:"id"`
	Email        string   `json:"email"`
	Name         string   `json:"name"`
	Handle       string   `json:"handle,omitempty"`
	Role         string   `json:"role"`
	IsAdmin      bool     `json:"is_admin"`
	ViaToken     bool     `json:"via_token,omitempty"`
	TokenScopes  []string `json:"token_scopes,omitempty"`
	AllowedSlugs []string `json:"allowed_slugs,omitempty"`
}

// IsScopedToken reports whether the actor authenticated with an API token restricted to specific slugs.
func (a *Actor) IsScopedToken() bool {
	return a != nil && a.ViaToken && len(a.AllowedSlugs) > 0
}

// AllowsSlug reports whether actor is permitted to operate on the given tool slug.
func (a *Actor) AllowsSlug(slug string) bool {
	if a == nil {
		return false
	}
	if len(a.AllowedSlugs) == 0 {
		return true
	}
	norm := strings.ToLower(strings.TrimSpace(slug))
	if norm == "" {
		return false
	}
	for _, allowed := range a.AllowedSlugs {
		if strings.ToLower(strings.TrimSpace(allowed)) == norm {
			return true
		}
	}
	return false
}

// HasScope reports whether actor holds the requested permission scope.
func (a *Actor) HasScope(required string) bool {
	if a == nil {
		return false
	}
	if !a.ViaToken || len(a.TokenScopes) == 0 {
		return true
	}
	req := strings.ToLower(strings.TrimSpace(required))
	if req == "" {
		return true
	}

	hasExact := func(name string) bool {
		for _, s := range a.TokenScopes {
			if strings.ToLower(strings.TrimSpace(s)) == name {
				return true
			}
		}
		return false
	}

	if hasExact("*") {
		return true
	}

	switch req {
	case "delete":
		return hasExact("delete") || (!a.IsScopedToken() && hasExact("publish"))
	case "deploy", "publish":
		return hasExact("deploy") || hasExact("publish")
	case "data":
		return hasExact("data") || (hasExact("data:read") && hasExact("data:write"))
	case "data:read":
		return hasExact("data:read") || hasExact("data") || hasExact("read")
	case "data:write":
		return hasExact("data:write") || hasExact("data")
	case "analytics:read":
		return hasExact("analytics:read") || hasExact("read")
	case "read":
		return hasExact("read")
	default:
		return hasExact(req)
	}
}

// RegisterInput contains self-registration fields.
type RegisterInput struct {
	Email           string `json:"email"`
	Password        string `json:"password"`
	PasswordConfirm string `json:"password_confirm"`
	Name            string `json:"name"`
	Handle          string `json:"handle"`
}

// AuthResult bundles the issued JWT and authenticated actor.
type AuthResult struct {
	Token string `json:"token"`
	User  Actor  `json:"user"`
}

type cachedEntry struct {
	actor     Actor
	expiresAt time.Time
}

// Provider authenticates users against an online shared PocketBase instance (or local PocketBase fallback).
type Provider struct {
	app        core.App
	remoteURL  string
	httpClient *http.Client

	mu    sync.RWMutex
	cache map[string]cachedEntry
}

// NewProvider creates an auth Provider. If remotePBURL is non-empty, `users` auth delegates there.
func NewProvider(app core.App, remotePBURL string) *Provider {
	return &Provider{
		app:       app,
		remoteURL: strings.TrimRight(strings.TrimSpace(remotePBURL), "/"),
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		cache: make(map[string]cachedEntry),
	}
}

// Mode returns "remote_pb" or "local_pb".
func (p *Provider) Mode() string {
	if p.remoteURL != "" {
		return "remote_pb"
	}
	return "local_pb"
}

// RemoteHost returns the hostname of the configured remote PocketBase (empty if local).
func (p *Provider) RemoteHost() string {
	if p.remoteURL == "" {
		return ""
	}
	u, err := url.Parse(p.remoteURL)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// Register creates a new user account and immediately signs them in.
func (p *Provider) Register(ctx context.Context, in RegisterInput) (*AuthResult, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if email == "" || !strings.Contains(email, "@") {
		return nil, errors.New("请输入有效的邮箱地址")
	}
	if len(in.Password) < 8 {
		return nil, errors.New("密码长度至少为 8 位")
	}
	confirm := in.PasswordConfirm
	if confirm == "" {
		confirm = in.Password
	}
	if in.Password != confirm {
		return nil, errors.New("两次输入的密码不一致")
	}
	handle := strings.ToLower(strings.TrimSpace(in.Handle))
	if handle != "" && !handleRegex.MatchString(handle) {
		return nil, errors.New("用户名标识仅支持 2-32 位小写字母、数字、下划线或连字符")
	}
	name := strings.TrimSpace(in.Name)

	if p.remoteURL != "" {
		payload := map[string]any{
			"email":           email,
			"password":        in.Password,
			"passwordConfirm": confirm,
		}
		if name != "" {
			payload["name"] = name
		}
		if handle != "" {
			payload["handle"] = handle
		}
		status, body, err := p.doJSON(ctx, http.MethodPost, p.remoteURL+"/api/collections/users/records", payload, "")
		if err != nil {
			return nil, fmt.Errorf("连接认证服务失败: %w", err)
		}
		if status < 200 || status >= 300 {
			return nil, errors.New(parsePBError(body, "注册失败，请检查邮箱是否已被占用"))
		}
		return p.Login(ctx, email, in.Password)
	}

	if p.app == nil {
		return nil, errors.New("local PocketBase app is unavailable")
	}
	usersCol, err := p.app.FindCollectionByNameOrId("users")
	if err != nil {
		return nil, fmt.Errorf("本地用户集合不可用: %w", err)
	}
	rec := core.NewRecord(usersCol)
	rec.SetEmail(email)
	rec.SetPassword(in.Password)
	if name != "" {
		rec.Set("name", name)
	}
	if err := p.app.Save(rec); err != nil {
		return nil, fmt.Errorf("注册失败: %w", err)
	}
	tok, err := rec.NewAuthToken()
	if err != nil {
		return nil, err
	}
	return &AuthResult{
		Token: tok,
		User:  actorFromLocalRecord(rec, false),
	}, nil
}

// Login authenticates via remote PocketBase `users`, falling back to local `_superusers` (or local `users`).
func (p *Provider) Login(ctx context.Context, identity, password string) (*AuthResult, error) {
	id := strings.TrimSpace(identity)
	if id == "" || password == "" {
		return nil, errors.New("请输入邮箱和密码")
	}

	if p.remoteURL != "" {
		status, body, err := p.doJSON(
			ctx,
			http.MethodPost,
			p.remoteURL+"/api/collections/users/auth-with-password",
			map[string]string{"identity": id, "password": password},
			"",
		)
		if err == nil && status >= 200 && status < 300 {
			res, parseErr := parseRemoteAuthResponse(body)
			if parseErr != nil {
				return nil, parseErr
			}
			p.cacheActor(res.Token, res.User)
			return res, nil
		}

		// Local superuser fallback so bootstrap admin@toolbay.local still works seamlessly.
		if p.app != nil {
			if localRes, localErr := p.loginLocalCollection(core.CollectionNameSuperusers, id, password, true); localErr == nil {
				return localRes, nil
			}
		}

		if err != nil {
			return nil, fmt.Errorf("认证服务请求失败: %w", err)
		}
		return nil, errors.New(parsePBError(body, "邮箱或密码错误"))
	}

	if p.app == nil {
		return nil, errors.New("local PocketBase app is unavailable")
	}
	if res, err := p.loginLocalCollection("users", id, password, false); err == nil {
		return res, nil
	}
	if res, err := p.loginLocalCollection(core.CollectionNameSuperusers, id, password, true); err == nil {
		return res, nil
	}
	return nil, errors.New("邮箱或密码错误")
}

// VerifyJWT validates a user or superuser JWT and returns the corresponding Actor.
func (p *Provider) VerifyJWT(ctx context.Context, rawToken string) (*Actor, error) {
	tok := strings.TrimSpace(rawToken)
	if tok == "" {
		return nil, errors.New("missing token")
	}

	// 1. Check local PocketBase token (superuser or local user).
	if p.app != nil {
		if rec, err := p.app.FindAuthRecordByToken(tok, core.TokenTypeAuth); err == nil && rec != nil {
			isSU := rec.Collection().Name == core.CollectionNameSuperusers
			a := actorFromLocalRecord(rec, isSU)
			return &a, nil
		}
	}

	if p.remoteURL == "" {
		return nil, errors.New("invalid or expired token")
	}

	// 2. Check short-lived in-memory cache.
	if cached, ok := p.getCached(tok); ok {
		return &cached, nil
	}

	// 3. Verify against remote PocketBase auth-refresh.
	status, body, err := p.doJSON(
		ctx,
		http.MethodPost,
		p.remoteURL+"/api/collections/users/auth-refresh",
		nil,
		tok,
	)
	if err != nil {
		return nil, fmt.Errorf("verify token failed: %w", err)
	}
	if status < 200 || status >= 300 {
		return nil, errors.New("invalid or expired user token")
	}
	res, err := parseRemoteAuthResponse(body)
	if err != nil {
		return nil, err
	}
	p.cacheActor(tok, res.User)
	return &res.User, nil
}

func (p *Provider) loginLocalCollection(colName, email, password string, isSuperuser bool) (*AuthResult, error) {
	rec, err := p.app.FindAuthRecordByEmail(colName, email)
	if err != nil || rec == nil || !rec.ValidatePassword(password) {
		return nil, errors.New("invalid credentials")
	}
	tok, err := rec.NewAuthToken()
	if err != nil {
		return nil, err
	}
	return &AuthResult{
		Token: tok,
		User:  actorFromLocalRecord(rec, isSuperuser),
	}, nil
}

func actorFromLocalRecord(rec *core.Record, isSuperuser bool) Actor {
	if isSuperuser {
		return Actor{
			ID:      "superuser:" + rec.Id,
			Email:   rec.Email(),
			Name:    "系统管理员",
			Role:    "admin",
			IsAdmin: true,
		}
	}
	name := strings.TrimSpace(rec.GetString("name"))
	if name == "" {
		name = strings.Split(rec.Email(), "@")[0]
	}
	return Actor{
		ID:      rec.Id,
		Email:   rec.Email(),
		Name:    name,
		Role:    "user",
		IsAdmin: false,
	}
}

type pbAuthPayload struct {
	Token  string `json:"token"`
	Record struct {
		ID     string `json:"id"`
		Email  string `json:"email"`
		Name   string `json:"name"`
		Handle string `json:"handle"`
		Role   string `json:"role"`
		Status string `json:"status"`
	} `json:"record"`
}

func parseRemoteAuthResponse(body []byte) (*AuthResult, error) {
	var parsed pbAuthPayload
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, errors.New("认证响应解析失败")
	}
	if parsed.Record.ID == "" {
		return nil, errors.New("认证响应缺少用户信息")
	}
	if strings.EqualFold(parsed.Record.Status, "suspended") {
		return nil, errors.New("该账号已被停用")
	}
	role := strings.ToLower(strings.TrimSpace(parsed.Record.Role))
	if role == "" {
		role = "user"
	}
	name := strings.TrimSpace(parsed.Record.Name)
	if name == "" {
		name = strings.TrimSpace(parsed.Record.Handle)
	}
	if name == "" {
		name = strings.Split(parsed.Record.Email, "@")[0]
	}
	return &AuthResult{
		Token: parsed.Token,
		User: Actor{
			ID:      parsed.Record.ID,
			Email:   parsed.Record.Email,
			Name:    name,
			Handle:  parsed.Record.Handle,
			Role:    role,
			IsAdmin: role == "admin",
		},
	}, nil
}

func (p *Provider) doJSON(ctx context.Context, method, targetURL string, payload any, bearer string) (int, []byte, error) {
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return 0, nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	return resp.StatusCode, respBytes, err
}

func parsePBError(body []byte, fallback string) string {
	var parsed struct {
		Message string `json:"message"`
		Data    map[string]struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return fallback
	}
	for field, info := range parsed.Data {
		if info.Message != "" {
			if field == "email" && strings.Contains(strings.ToLower(info.Message), "unique") {
				return "该邮箱已被注册，请直接登录"
			}
			return fmt.Sprintf("%s: %s", field, info.Message)
		}
	}
	if parsed.Message != "" {
		return parsed.Message
	}
	return fallback
}

func tokenDigest(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(sum[:])
}

func (p *Provider) cacheActor(tok string, actor Actor) {
	if tok == "" {
		return
	}
	key := tokenDigest(tok)
	p.mu.Lock()
	p.cache[key] = cachedEntry{
		actor:     actor,
		expiresAt: time.Now().Add(60 * time.Second),
	}
	p.mu.Unlock()
}

func (p *Provider) getCached(tok string) (Actor, bool) {
	key := tokenDigest(tok)
	p.mu.RLock()
	entry, ok := p.cache[key]
	p.mu.RUnlock()
	if !ok || time.Now().After(entry.expiresAt) {
		return Actor{}, false
	}
	return entry.actor, true
}
