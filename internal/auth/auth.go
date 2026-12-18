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

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/token"
)

// SuperuserIDPrefix namespaces PocketBase _superusers record IDs so they never collide with regular user IDs.
const SuperuserIDPrefix = "superuser:"

var handleRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,31}$`)

// FormatSuperuserID returns the canonical prefixed actor ID for a PocketBase superuser record ID.
func FormatSuperuserID(recordID string) string {
	return SuperuserIDPrefix + strings.TrimSpace(recordID)
}

// IsSuperuserID reports whether userID represents a PocketBase bootstrap/system superuser.
func IsSuperuserID(userID string) bool {
	return strings.HasPrefix(strings.TrimSpace(userID), SuperuserIDPrefix)
}

// HasUserProfileID reports whether userID belongs to a regular platform user backed by tb_user_profiles and a personal workspace.
func HasUserProfileID(userID string) bool {
	uid := strings.TrimSpace(userID)
	return uid != "" && !IsSuperuserID(uid)
}

// Actor represents an authenticated ToolBay user or superuser.
type Actor struct {
	ID           string   `json:"id"`
	Email        string   `json:"email"`
	Name         string   `json:"name"`
	Handle       string   `json:"handle,omitempty"`
	Avatar       string   `json:"avatar,omitempty"`
	Role         string   `json:"role"`
	IsAdmin      bool     `json:"is_admin"`
	ViaToken     bool     `json:"via_token,omitempty"`
	TokenScopes  []string `json:"token_scopes,omitempty"`
	AllowedSlugs []string `json:"allowed_slugs,omitempty"`
	WorkspaceID  string   `json:"workspace_id,omitempty"`
}

// IsSuperuser reports whether the actor is a PocketBase system superuser (as opposed to a regular user promoted to platform admin).
func (a *Actor) IsSuperuser() bool {
	return a != nil && IsSuperuserID(a.ID)
}

// HasUserProfile reports whether the actor is backed by tb_user_profiles and eligible for a personal workspace.
func (a *Actor) HasUserProfile() bool {
	return a != nil && HasUserProfileID(a.ID)
}

// IsScopedToken reports whether the actor authenticated with an API token restricted to specific slugs.
func (a *Actor) IsScopedToken() bool {
	return a != nil && a.ViaToken && len(a.AllowedSlugs) > 0
}

// AllowsWorkspace reports whether actor is permitted to operate on the given workspace ID.
func (a *Actor) AllowsWorkspace(workspaceID string) bool {
	if a == nil {
		return false
	}
	if !a.ViaToken || strings.TrimSpace(a.WorkspaceID) == "" {
		return true
	}
	target := strings.TrimSpace(workspaceID)
	return target != "" && target == strings.TrimSpace(a.WorkspaceID)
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

// Provider authenticates users against local PocketBase, ToolBay Studio Session JWTs,
// and an optional remote shared PocketBase instance.
type Provider struct {
	app           core.App
	remoteURL     string
	httpClient    *http.Client
	sessionSigner *token.Signer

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

// SetSessionSigner attaches the platform Signer used to verify ToolBay Studio Session JWTs.
func (p *Provider) SetSessionSigner(signer *token.Signer) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.sessionSigner = signer
	p.mu.Unlock()
}

func (p *Provider) getSessionSigner() *token.Signer {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	s := p.sessionSigner
	p.mu.RUnlock()
	return s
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

// VerifyJWT validates a local PocketBase JWT, ToolBay Studio Session JWT, or remote PocketBase JWT.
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
			if !isSU {
				enriched, enrichErr := p.enrichActorFromProfile(a)
				if enrichErr != nil {
					return nil, enrichErr
				}
				a = enriched
			}
			return &a, nil
		}
	}

	// 2. Check ToolBay Studio Session JWT (HS256, 30s short cache, live profile check).
	if signer := p.getSessionSigner(); signer != nil {
		if claims, err := signer.VerifyStudioSession(tok); err == nil && claims != nil {
			if cached, ok := p.getCached(tok); ok {
				return &cached, nil
			}
			role := strings.ToLower(strings.TrimSpace(claims.Role))
			if role == "" {
				role = "user"
			}
			actor := Actor{
				ID:      claims.UserID,
				Email:   claims.Email,
				Name:    claims.Name,
				Handle:  claims.Handle,
				Avatar:  claims.Avatar,
				Role:    role,
				IsAdmin: role == "admin",
			}
			enriched, enrichErr := p.enrichActorFromProfile(actor)
			if enrichErr != nil {
				return nil, enrichErr
			}
			p.cacheActorWithTTL(tok, enriched, 30*time.Second)
			return &enriched, nil
		}
	}

	if p.remoteURL == "" {
		return nil, errors.New("invalid or expired token")
	}

	// 3. Check short-lived in-memory cache for remote PocketBase.
	if cached, ok := p.getCached(tok); ok {
		return &cached, nil
	}

	// 4. Verify against remote PocketBase auth-refresh.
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
	enriched, enrichErr := p.enrichActorFromProfile(res.User)
	if enrichErr != nil {
		return nil, enrichErr
	}
	p.cacheActor(tok, enriched)
	return &enriched, nil
}

func (p *Provider) enrichActorFromProfile(base Actor) (Actor, error) {
	if p == nil || p.app == nil || !base.HasUserProfile() {
		return base, nil
	}
	prof, err := p.app.FindFirstRecordByFilter(
		schema.ColUserProfiles,
		"user_id = {:uid}",
		dbx.Params{"uid": base.ID},
	)
	if err != nil || prof == nil {
		return base, nil
	}
	if strings.EqualFold(strings.TrimSpace(prof.GetString("status")), "suspended") {
		return Actor{}, errors.New("该账号已被停用")
	}
	if v := strings.TrimSpace(prof.GetString("name")); v != "" {
		base.Name = v
	}
	if v := strings.TrimSpace(prof.GetString("email")); v != "" {
		base.Email = v
	}
	if v := strings.TrimSpace(prof.GetString("handle")); v != "" {
		base.Handle = v
	}
	if v := strings.TrimSpace(prof.GetString("avatar_url")); v != "" {
		base.Avatar = v
	}
	if pr := strings.ToLower(strings.TrimSpace(prof.GetString("platform_role"))); pr != "" {
		base.Role = pr
		base.IsAdmin = pr == "admin"
	}
	return base, nil
}

func (p *Provider) loginLocalCollection(colName, email, password string, isSuperuser bool) (*AuthResult, error) {
	rec, err := p.app.FindAuthRecordByEmail(colName, email)
	if err != nil || rec == nil || !rec.ValidatePassword(password) {
		return nil, errors.New("invalid credentials")
	}
	actor := actorFromLocalRecord(rec, isSuperuser)
	if !isSuperuser {
		enriched, enrichErr := p.enrichActorFromProfile(actor)
		if enrichErr != nil {
			return nil, enrichErr
		}
		actor = enriched
	}
	tok, err := rec.NewAuthToken()
	if err != nil {
		return nil, err
	}
	return &AuthResult{
		Token: tok,
		User:  actor,
	}, nil
}

func actorFromLocalRecord(rec *core.Record, isSuperuser bool) Actor {
	if isSuperuser {
		return Actor{
			ID:      FormatSuperuserID(rec.Id),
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
		ID        string `json:"id"`
		Email     string `json:"email"`
		Name      string `json:"name"`
		Handle    string `json:"handle"`
		Avatar    string `json:"avatar"`
		AvatarURL string `json:"avatar_url"`
		Role      string `json:"role"`
		Status    string `json:"status"`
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
	avatar := strings.TrimSpace(parsed.Record.AvatarURL)
	if avatar == "" {
		if a := strings.TrimSpace(parsed.Record.Avatar); strings.HasPrefix(a, "http://") || strings.HasPrefix(a, "https://") {
			avatar = a
		}
	}
	return &AuthResult{
		Token: parsed.Token,
		User: Actor{
			ID:      parsed.Record.ID,
			Email:   parsed.Record.Email,
			Name:    name,
			Handle:  parsed.Record.Handle,
			Avatar:  avatar,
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
	p.cacheActorWithTTL(tok, actor, 60*time.Second)
}

func (p *Provider) cacheActorWithTTL(tok string, actor Actor, ttl time.Duration) {
	if tok == "" {
		return
	}
	key := tokenDigest(tok)
	p.mu.Lock()
	p.cache[key] = cachedEntry{
		actor:     actor,
		expiresAt: time.Now().Add(ttl),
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
