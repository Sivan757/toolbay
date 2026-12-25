package service

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/schema"
)

const (
	OfficialWorkspaceSlug = "official"
	OfficialWorkspaceName = "兔贝官方"

	WorkspaceKindPersonal = "personal"
	WorkspaceKindTeam     = "team"

	WorkspaceRoleOwner     = "owner"
	WorkspaceRoleAdmin     = "admin"
	WorkspaceRoleDeveloper = "developer"
	WorkspaceRoleViewer    = "viewer"
)

var workspaceSlugRegex = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,63}$`)

// WorkspaceDTO represents a ToolBay explicit workspace (personal or team) per ADR-0002 §5.2.
type WorkspaceDTO struct {
	ID                   string   `json:"id"`
	Slug                 string   `json:"slug"`
	Name                 string   `json:"name"`
	Description          string   `json:"description"`
	Kind                 string   `json:"kind"` // "personal" | "team"
	OwnerUserID          string   `json:"owner_user_id"`
	IsSystem             bool     `json:"is_system"`
	MaxTools             int      `json:"max_tools,omitempty"`
	MaxVersions          int      `json:"max_versions,omitempty"`
	MaxBlobBytes         int64    `json:"max_blob_bytes,omitempty"`
	PrivateHostAllowlist []string `json:"private_host_allowlist,omitempty"`
	MyRole               string   `json:"my_role,omitempty"` // "owner" | "admin" | "developer" | "viewer"
	MemberCount          int      `json:"member_count,omitempty"`
	ToolCount            int      `json:"tool_count,omitempty"`
	Created              string   `json:"created"`
	Updated              string   `json:"updated"`
}

// WorkspacePrivateHostsDTO reports a workspace's granted private hosts and effective intersection with the platform pool.
type WorkspacePrivateHostsDTO struct {
	WorkspaceID    string   `json:"workspace_id"`
	WorkspaceSlug  string   `json:"workspace_slug"`
	PrivateHosts   []string `json:"private_hosts"`
	EffectiveHosts []string `json:"effective_hosts"`
	PlatformPool   []string `json:"platform_pool,omitempty"`
	CanManage      bool     `json:"can_manage"`
}

// WorkspaceMemberDTO represents one member and their RBAC role inside a workspace.
type WorkspaceMemberDTO struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	UserID      string `json:"user_id"`
	Email       string `json:"email"`
	Name        string `json:"name"`
	Handle      string `json:"handle,omitempty"`
	Avatar      string `json:"avatar,omitempty"`
	Role        string `json:"role"` // "owner" | "admin" | "developer" | "viewer"
	Created     string `json:"created"`
	Updated     string `json:"updated"`
}

// CreateWorkspaceInput captures fields to create a new team workspace.
type CreateWorkspaceInput struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// UpdateWorkspaceInput captures partial updates to a workspace's metadata.
type UpdateWorkspaceInput struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

// AddWorkspaceMemberInput identifies a user (by user_id or email) and role to add to a workspace.
type AddWorkspaceMemberInput struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Role   string `json:"role"`
}

// NormalizeWorkspaceSlug validates and normalizes a workspace slug.
func NormalizeWorkspaceSlug(raw string) (string, error) {
	slug := strings.ToLower(strings.TrimSpace(raw))
	if !workspaceSlugRegex.MatchString(slug) {
		return "", fmt.Errorf("%w: 工作空间 slug 需为 2-64 位小写字母、数字或连字符，且以字母或数字开头", ErrValidation)
	}
	return slug, nil
}

// NormalizeWorkspaceRole validates a workspace RBAC role string.
func NormalizeWorkspaceRole(raw string) (string, error) {
	role := strings.ToLower(strings.TrimSpace(raw))
	switch role {
	case WorkspaceRoleOwner, WorkspaceRoleAdmin, WorkspaceRoleDeveloper, WorkspaceRoleViewer:
		return role, nil
	default:
		return "", fmt.Errorf("%w: 无效的工作空间角色 %q（支持 owner / admin / developer / viewer）", ErrValidation, raw)
	}
}

func workspaceRoleRank(role string) int {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case WorkspaceRoleOwner:
		return 4
	case WorkspaceRoleAdmin:
		return 3
	case WorkspaceRoleDeveloper:
		return 2
	case WorkspaceRoleViewer:
		return 1
	default:
		return 0
	}
}

func sanitizePersonalWorkspaceSlug(userID string) string {
	lower := strings.ToLower(strings.TrimSpace(userID))
	var b strings.Builder
	b.WriteString("u-")
	prevDash := false
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 2 {
			b.WriteByte('-')
			prevDash = true
		}
		if b.Len() >= 56 {
			break
		}
	}
	slug := strings.TrimRight(b.String(), "-")
	if len(slug) < 4 {
		buf := make([]byte, 4)
		_, _ = rand.Read(buf)
		slug = "u-" + hex.EncodeToString(buf)
	}
	return slug
}

// EnsureOfficialWorkspace idempotently creates and returns the system "official" workspace.
func (s *WorkspaceService) EnsureOfficialWorkspace() (*core.Record, error) {
	if s == nil || s.app == nil {
		return nil, errors.New("service app is unavailable")
	}
	s.wsMu.Lock()
	defer s.wsMu.Unlock()
	return s.ensureOfficialWorkspaceLocked()
}

func (s *WorkspaceService) ensureOfficialWorkspaceLocked() (*core.Record, error) {
	existing, err := s.app.FindFirstRecordByFilter(
		schema.ColWorkspaces,
		"slug = {:slug}",
		dbx.Params{"slug": OfficialWorkspaceSlug},
	)
	if err == nil && existing != nil {
		if !existing.GetBool("is_system") {
			existing.Set("is_system", true)
			_ = s.app.Save(existing)
		}
		return existing, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	col, err := s.app.FindCollectionByNameOrId(schema.ColWorkspaces)
	if err != nil {
		return nil, err
	}
	rec := core.NewRecord(col)
	rec.Set("slug", OfficialWorkspaceSlug)
	rec.Set("name", OfficialWorkspaceName)
	rec.Set("description", "平台官方与系统内置微应用空间")
	rec.Set("kind", WorkspaceKindTeam)
	rec.Set("owner_user_id", "")
	rec.Set("is_system", true)
	if saveErr := s.app.Save(rec); saveErr != nil {
		if again, findErr := s.app.FindFirstRecordByFilter(
			schema.ColWorkspaces,
			"slug = {:slug}",
			dbx.Params{"slug": OfficialWorkspaceSlug},
		); findErr == nil && again != nil {
			return again, nil
		}
		return nil, saveErr
	}
	return rec, nil
}

// EnsurePersonalWorkspace idempotently ensures a non-superuser has their personal workspace,
// owner membership row, and default_workspace_id persisted on tb_user_profiles.
func (s *WorkspaceService) EnsurePersonalWorkspace(userID, displayName string) (*core.Record, error) {
	uid := strings.TrimSpace(userID)
	if uid == "" || strings.HasPrefix(uid, "superuser:") {
		return s.EnsureOfficialWorkspace()
	}
	s.wsMu.Lock()
	defer s.wsMu.Unlock()
	return s.ensurePersonalWorkspaceLocked(uid, displayName)
}

func (s *WorkspaceService) ensurePersonalWorkspaceLocked(uid, displayName string) (*core.Record, error) {
	var prof *core.Record
	if p, err := s.app.FindFirstRecordByFilter(
		schema.ColUserProfiles,
		"user_id = {:uid}",
		dbx.Params{"uid": uid},
	); err == nil && p != nil {
		prof = p
		if defID := strings.TrimSpace(p.GetString("default_workspace_id")); defID != "" {
			if ws, wErr := s.app.FindRecordById(schema.ColWorkspaces, defID); wErr == nil && ws != nil {
				_ = s.ensureWorkspaceMemberRow(ws.Id, uid, WorkspaceRoleOwner, uid)
				return ws, nil
			}
		}
	}

	ws, err := s.app.FindFirstRecordByFilter(
		schema.ColWorkspaces,
		"kind = {:kind} && owner_user_id = {:uid}",
		dbx.Params{"kind": WorkspaceKindPersonal, "uid": uid},
	)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	if ws == nil {
		col, colErr := s.app.FindCollectionByNameOrId(schema.ColWorkspaces)
		if colErr != nil {
			return nil, colErr
		}
		baseSlug := sanitizePersonalWorkspaceSlug(uid)
		slug := baseSlug
		for i := 0; i < 6; i++ {
			if _, dupErr := s.app.FindFirstRecordByFilter(
				schema.ColWorkspaces,
				"slug = {:slug}",
				dbx.Params{"slug": slug},
			); errors.Is(dupErr, sql.ErrNoRows) {
				break
			}
			buf := make([]byte, 3)
			_, _ = rand.Read(buf)
			slug = baseSlug + "-" + hex.EncodeToString(buf)
			if len(slug) > 64 {
				slug = slug[:64]
			}
		}
		name := strings.TrimSpace(displayName)
		if name == "" && prof != nil {
			name = strings.TrimSpace(prof.GetString("name"))
			if name == "" {
				name = strings.TrimSpace(prof.GetString("email"))
			}
		}
		wsName := "个人空间"
		if name != "" {
			wsName = name + " 的个人空间"
			if utf8.RuneCountInString(wsName) > 120 {
				wsName = string([]rune(wsName)[:120])
			}
		}

		ws = core.NewRecord(col)
		ws.Set("slug", slug)
		ws.Set("name", wsName)
		ws.Set("description", "个人专属微应用与通知连接器空间")
		ws.Set("kind", WorkspaceKindPersonal)
		ws.Set("owner_user_id", uid)
		ws.Set("is_system", false)
		if saveErr := s.app.Save(ws); saveErr != nil {
			if existing, findErr := s.app.FindFirstRecordByFilter(
				schema.ColWorkspaces,
				"kind = {:kind} && owner_user_id = {:uid}",
				dbx.Params{"kind": WorkspaceKindPersonal, "uid": uid},
			); findErr == nil && existing != nil {
				ws = existing
			} else {
				return nil, saveErr
			}
		}
	}

	if err := s.ensureWorkspaceMemberRow(ws.Id, uid, WorkspaceRoleOwner, uid); err != nil {
		return nil, err
	}
	if prof != nil && strings.TrimSpace(prof.GetString("default_workspace_id")) != ws.Id {
		prof.Set("default_workspace_id", ws.Id)
		_ = s.app.Save(prof)
	}
	return ws, nil
}

func (s *WorkspaceService) ensureWorkspaceMemberRow(workspaceID, userID, role, invitedBy string) error {
	existing, err := s.app.FindFirstRecordByFilter(
		schema.ColWorkspaceMembers,
		"workspace_id = {:ws} && user_id = {:uid}",
		dbx.Params{"ws": workspaceID, "uid": userID},
	)
	if err == nil && existing != nil {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	col, err := s.app.FindCollectionByNameOrId(schema.ColWorkspaceMembers)
	if err != nil {
		return err
	}
	rec := core.NewRecord(col)
	rec.Set("workspace_id", workspaceID)
	rec.Set("user_id", userID)
	rec.Set("role", role)
	rec.Set("invited_by", invitedBy)
	if saveErr := s.app.Save(rec); saveErr != nil {
		if _, findErr := s.app.FindFirstRecordByFilter(
			schema.ColWorkspaceMembers,
			"workspace_id = {:ws} && user_id = {:uid}",
			dbx.Params{"ws": workspaceID, "uid": userID},
		); findErr == nil {
			return nil
		}
		return saveErr
	}
	return nil
}

// BootstrapWorkspaces ensures the system official workspace exists and runs the full-table BackfillWorkspaces
// migration at most once per database via tb_schema_migrations (skipping full-table scans on warm restarts).
func (s *WorkspaceService) BootstrapWorkspaces() error {
	if s == nil || s.app == nil {
		return nil
	}
	if _, err := s.EnsureOfficialWorkspace(); err != nil {
		return err
	}
	_, err := schema.RunOnce(
		s.app,
		schema.MigrationVersionBackfillWorkspaces,
		"20261217_backfill_workspaces",
		func(_ core.App) error {
			return s.BackfillWorkspaces()
		},
	)
	return err
}

// BackfillWorkspaces idempotently migrates existing users and tools into explicit workspaces
// per ADR-0002 §2.3 without modifying slug, owner_id, owner_email, active_version, visibility,
// tb_kv, tb_rows, tb_versions, or tb_webhooks (preserving live apps such as `meal`).
func (s *WorkspaceService) BackfillWorkspaces() error {
	if s == nil || s.app == nil {
		return nil
	}
	officialWS, err := s.EnsureOfficialWorkspace()
	if err != nil {
		return fmt.Errorf("ensure official workspace: %w", err)
	}

	type userSeed struct {
		email string
		name  string
	}
	users := make(map[string]userSeed)

	// 1. Collect users from existing tb_user_profiles.
	if profiles, pErr := s.app.FindRecordsByFilter(schema.ColUserProfiles, "", "", 10000, 0); pErr == nil {
		for _, p := range profiles {
			uid := strings.TrimSpace(p.GetString("user_id"))
			if uid == "" || strings.HasPrefix(uid, "superuser:") {
				continue
			}
			users[uid] = userSeed{
				email: strings.TrimSpace(p.GetString("email")),
				name:  strings.TrimSpace(p.GetString("name")),
			}
		}
	}

	// 2. Collect users from local PocketBase users collection (if present).
	if localUsers, uErr := s.app.FindRecordsByFilter("users", "", "", 10000, 0); uErr == nil {
		for _, u := range localUsers {
			uid := strings.TrimSpace(u.Id)
			if uid == "" {
				continue
			}
			if _, exists := users[uid]; !exists {
				users[uid] = userSeed{
					email: strings.TrimSpace(u.Email()),
					name:  strings.TrimSpace(u.GetString("name")),
				}
			}
		}
	}

	// 3. Collect non-superuser owners from existing tb_tools.
	allTools, err := s.app.FindRecordsByFilter(schema.ColTools, "", "", 10000, 0)
	if err != nil {
		return fmt.Errorf("scan tools for workspace backfill: %w", err)
	}
	for _, t := range allTools {
		oid := strings.TrimSpace(t.GetString("owner_id"))
		if oid == "" || strings.HasPrefix(oid, "superuser:") {
			continue
		}
		if _, exists := users[oid]; !exists {
			users[oid] = userSeed{
				email: strings.TrimSpace(t.GetString("owner_email")),
				name:  strings.TrimSpace(t.GetString("owner_name")),
			}
		}
	}

	// 4. Backfill missing profiles & personal workspaces for every non-superuser.
	personalWSByUser := make(map[string]string, len(users))
	for uid, seed := range users {
		_, _ = s.svc.EnsureUserProfile(&auth.Actor{
			ID:    uid,
			Email: seed.email,
			Name:  seed.name,
			Role:  "user",
		}, "")
		ws, wsErr := s.EnsurePersonalWorkspace(uid, seed.name)
		if wsErr != nil {
			return fmt.Errorf("ensure personal workspace for %s: %w", uid, wsErr)
		}
		personalWSByUser[uid] = ws.Id
	}

	// 5. Backfill workspace_id ONLY for tools where workspace_id == "".
	updatedAny := false
	for _, t := range allTools {
		if strings.TrimSpace(t.GetString("workspace_id")) != "" {
			continue
		}
		oid := strings.TrimSpace(t.GetString("owner_id"))
		targetWSID := officialWS.Id
		if oid != "" && !strings.HasPrefix(oid, "superuser:") {
			if wsID, ok := personalWSByUser[oid]; ok && wsID != "" {
				targetWSID = wsID
			} else if ws, wsErr := s.EnsurePersonalWorkspace(oid, t.GetString("owner_name")); wsErr == nil && ws != nil {
				targetWSID = ws.Id
			}
		}
		t.Set("workspace_id", targetWSID)
		if saveErr := s.app.Save(t); saveErr != nil {
			return fmt.Errorf("backfill tool %s workspace_id: %w", t.GetString("slug"), saveErr)
		}
		updatedAny = true
	}
	if updatedAny {
		s.svc.BumpCatalogVersion()
	}
	return nil
}

// WorkspaceRole returns actor's RBAC role in workspaceID ("owner"|"admin"|"developer"|"viewer"|"")
// and satisfies notify.AccessChecker.
func (s *WorkspaceService) WorkspaceRole(actor *auth.Actor, workspaceID string) (string, error) {
	if s == nil || s.app == nil || actor == nil {
		return "", nil
	}
	wsID := strings.TrimSpace(workspaceID)
	if wsID == "" || strings.TrimSpace(actor.ID) == "" {
		return "", nil
	}
	if !actor.AllowsWorkspace(wsID) {
		return "", nil
	}
	rec, err := s.app.FindFirstRecordByFilter(
		schema.ColWorkspaceMembers,
		"workspace_id = {:ws} && user_id = {:uid}",
		dbx.Params{"ws": wsID, "uid": actor.ID},
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return strings.ToLower(strings.TrimSpace(rec.GetString("role"))), nil
}

// CanViewWorkspace reports whether actor can view workspace info and members.
func (s *WorkspaceService) CanViewWorkspace(actor *auth.Actor, workspaceID string) bool {
	if actor == nil || strings.TrimSpace(workspaceID) == "" {
		return false
	}
	if !actor.AllowsWorkspace(workspaceID) {
		return false
	}
	if actor.IsAdmin {
		return true
	}
	role, err := s.WorkspaceRole(actor, workspaceID)
	return err == nil && role != ""
}

// CanPublishInWorkspace reports whether actor can create/publish tools inside workspaceID.
func (s *WorkspaceService) CanPublishInWorkspace(actor *auth.Actor, workspaceID string) bool {
	if actor == nil || strings.TrimSpace(workspaceID) == "" {
		return false
	}
	if !actor.AllowsWorkspace(workspaceID) {
		return false
	}
	if actor.IsAdmin {
		return true
	}
	role, err := s.WorkspaceRole(actor, workspaceID)
	return err == nil && workspaceRoleRank(role) >= workspaceRoleRank(WorkspaceRoleDeveloper)
}

// CanManageWorkspace reports whether actor can manage workspace metadata, members, and workspace connections.
func (s *WorkspaceService) CanManageWorkspace(actor *auth.Actor, workspaceID string) bool {
	if actor == nil || strings.TrimSpace(workspaceID) == "" {
		return false
	}
	if !actor.AllowsWorkspace(workspaceID) {
		return false
	}
	if actor.IsAdmin {
		return true
	}
	role, err := s.WorkspaceRole(actor, workspaceID)
	return err == nil && workspaceRoleRank(role) >= workspaceRoleRank(WorkspaceRoleAdmin)
}

// CanViewTool reports whether actor (possibly nil for guests) can view a tool.
// In v2.0, Workspace membership (`viewer` and above) and Platform Admin are the sole RBAC authorities.
func (s *WorkspaceService) CanViewTool(actor *auth.Actor, toolRec *core.Record) bool {
	if toolRec == nil {
		return false
	}
	if toolRec.GetString("visibility") == "public" {
		return true
	}
	if actor == nil {
		return false
	}
	if !actor.AllowsSlug(toolRec.GetString("slug")) {
		return false
	}
	wsID := strings.TrimSpace(toolRec.GetString("workspace_id"))
	if !actor.AllowsWorkspace(wsID) {
		return false
	}
	if actor.IsAdmin {
		return true
	}
	if wsID == "" {
		return false
	}
	role, err := s.WorkspaceRole(actor, wsID)
	return err == nil && role != ""
}

// CanManageTool reports whether actor can update/publish/manage a tool.
// In v2.0, Workspace RBAC (`owner`/`admin`/`developer`) and Platform Admin are the sole authorities.
func (s *WorkspaceService) CanManageTool(actor *auth.Actor, toolRec *core.Record) bool {
	if actor == nil || toolRec == nil {
		return false
	}
	if !actor.AllowsSlug(toolRec.GetString("slug")) {
		return false
	}
	wsID := strings.TrimSpace(toolRec.GetString("workspace_id"))
	if !actor.AllowsWorkspace(wsID) {
		return false
	}
	if actor.IsAdmin {
		return true
	}
	if wsID == "" {
		return false
	}
	role, err := s.WorkspaceRole(actor, wsID)
	return err == nil && workspaceRoleRank(role) >= workspaceRoleRank(WorkspaceRoleDeveloper)
}

// CanDeleteTool reports whether actor can delete a tool or transition it to sunsetting/offline
// per v2.0 Workspace RBAC: platform_admin / WS owner / WS admin always; WS developer only if created_by == actor.ID.
func (s *WorkspaceService) CanDeleteTool(actor *auth.Actor, toolRec *core.Record) bool {
	if actor == nil || toolRec == nil {
		return false
	}
	if !actor.AllowsSlug(toolRec.GetString("slug")) {
		return false
	}
	wsID := strings.TrimSpace(toolRec.GetString("workspace_id"))
	if !actor.AllowsWorkspace(wsID) {
		return false
	}
	if actor.IsAdmin {
		return true
	}
	if wsID == "" {
		return false
	}
	role, err := s.WorkspaceRole(actor, wsID)
	if err != nil {
		return false
	}
	switch role {
	case WorkspaceRoleOwner, WorkspaceRoleAdmin:
		return true
	case WorkspaceRoleDeveloper:
		creator := strings.TrimSpace(toolRec.GetString("created_by"))
		if creator == "" {
			creator = strings.TrimSpace(toolRec.GetString("owner_id"))
		}
		return creator != "" && creator == actor.ID
	default:
		return false
	}
}

// FindWorkspaceRecord resolves a workspace by either PocketBase record ID or slug.
func (s *WorkspaceService) FindWorkspaceRecord(idOrSlug string) (*core.Record, error) {
	key := strings.TrimSpace(idOrSlug)
	if key == "" {
		return nil, sql.ErrNoRows
	}
	if rec, err := s.app.FindRecordById(schema.ColWorkspaces, key); err == nil && rec != nil {
		return rec, nil
	}
	return s.app.FindFirstRecordByFilter(
		schema.ColWorkspaces,
		"slug = {:slug}",
		dbx.Params{"slug": strings.ToLower(key)},
	)
}

// ResolveActorDefaultWorkspaceID returns actor's default workspace ID (personal workspace, or official for superuser).
func (s *WorkspaceService) ResolveActorDefaultWorkspaceID(actor *auth.Actor) string {
	if s == nil || s.app == nil || actor == nil {
		return ""
	}
	if strings.TrimSpace(actor.WorkspaceID) != "" {
		return strings.TrimSpace(actor.WorkspaceID)
	}
	if strings.TrimSpace(actor.ID) == "" {
		if ws, err := s.EnsureOfficialWorkspace(); err == nil && ws != nil {
			return ws.Id
		}
		return ""
	}
	ws, err := s.EnsurePersonalWorkspace(actor.ID, actor.Name)
	if err == nil && ws != nil {
		return ws.Id
	}
	return ""
}

// ListWorkspaces lists explicit workspaces accessible to actor (or all workspaces when includeAll && actor.IsAdmin).
func (s *WorkspaceService) ListWorkspaces(actor *auth.Actor, includeAll bool) ([]WorkspaceDTO, error) {
	if actor == nil {
		return nil, ErrForbidden
	}

	// Ensure personal workspace exists for regular users and official workspace exists for admins.
	if strings.TrimSpace(actor.ID) != "" {
		_, _ = s.EnsurePersonalWorkspace(actor.ID, actor.Name)
	}
	var officialWS *core.Record
	if actor.IsAdmin {
		officialWS, _ = s.EnsureOfficialWorkspace()
	}

	// Build actor's membership map.
	roleByWS := make(map[string]string)
	if memberships, err := s.app.FindRecordsByFilter(
		schema.ColWorkspaceMembers,
		"user_id = {:uid}",
		"",
		500,
		0,
		dbx.Params{"uid": actor.ID},
	); err == nil {
		for _, m := range memberships {
			roleByWS[m.GetString("workspace_id")] = m.GetString("role")
		}
	}

	var records []*core.Record
	if includeAll && actor.IsAdmin && strings.TrimSpace(actor.WorkspaceID) == "" {
		var err error
		records, err = s.app.FindRecordsByFilter(schema.ColWorkspaces, "", "-is_system,+kind,+name", 500, 0)
		if err != nil {
			return nil, err
		}
	} else {
		seen := make(map[string]struct{})
		if strings.TrimSpace(actor.WorkspaceID) != "" {
			if rec, err := s.FindWorkspaceRecord(actor.WorkspaceID); err == nil && rec != nil {
				if s.CanViewWorkspace(actor, rec.Id) {
					records = append(records, rec)
					seen[rec.Id] = struct{}{}
				}
			}
		} else {
			for wsID := range roleByWS {
				if rec, err := s.app.FindRecordById(schema.ColWorkspaces, wsID); err == nil && rec != nil {
					records = append(records, rec)
					seen[rec.Id] = struct{}{}
				}
			}
			if actor.IsAdmin && officialWS != nil {
				if _, ok := seen[officialWS.Id]; !ok {
					records = append(records, officialWS)
					seen[officialWS.Id] = struct{}{}
				}
			}
		}
	}

	sort.SliceStable(records, func(i, j int) bool {
		a, b := records[i], records[j]
		aPersonal := a.GetString("kind") == WorkspaceKindPersonal && a.GetString("owner_user_id") == actor.ID
		bPersonal := b.GetString("kind") == WorkspaceKindPersonal && b.GetString("owner_user_id") == actor.ID
		if aPersonal != bPersonal {
			return aPersonal
		}
		if a.GetBool("is_system") != b.GetBool("is_system") {
			return a.GetBool("is_system")
		}
		return strings.ToLower(a.GetString("name")) < strings.ToLower(b.GetString("name"))
	})

	memberCounts, toolCounts := s.batchWorkspaceCounts(records)
	out := make([]WorkspaceDTO, 0, len(records))
	for _, rec := range records {
		myRole := roleByWS[rec.Id]
		if myRole == "" && actor.IsAdmin {
			myRole = WorkspaceRoleOwner
		}
		out = append(out, recordToWorkspaceDTO(rec, myRole, memberCounts[rec.Id], toolCounts[rec.Id]))
	}
	return out, nil
}

// GetWorkspace returns one workspace by ID or slug if actor is a member or platform admin.
func (s *WorkspaceService) GetWorkspace(idOrSlug string, actor *auth.Actor) (*WorkspaceDTO, error) {
	if actor == nil {
		return nil, ErrForbidden
	}
	rec, err := s.FindWorkspaceRecord(idOrSlug)
	if err != nil {
		return nil, err
	}
	if !s.CanViewWorkspace(actor, rec.Id) {
		return nil, ErrForbidden
	}
	role, _ := s.WorkspaceRole(actor, rec.Id)
	if role == "" && actor.IsAdmin {
		role = WorkspaceRoleOwner
	}
	memberCounts, toolCounts := s.batchWorkspaceCounts([]*core.Record{rec})
	dto := recordToWorkspaceDTO(rec, role, memberCounts[rec.Id], toolCounts[rec.Id])
	return &dto, nil
}

// CreateWorkspace creates a new team workspace and assigns actor as its initial owner.
func (s *WorkspaceService) CreateWorkspace(in CreateWorkspaceInput, actor *auth.Actor) (*WorkspaceDTO, error) {
	if actor == nil || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
		return nil, ErrForbidden
	}
	slug, err := NormalizeWorkspaceSlug(in.Slug)
	if err != nil {
		return nil, err
	}
	if slug == OfficialWorkspaceSlug {
		return nil, fmt.Errorf("%w: slug %q 为系统保留空间标识", ErrConflict, slug)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 120 {
		return nil, fmt.Errorf("%w: 工作空间名称长度需在 1 到 120 个字符之间", ErrValidation)
	}
	desc := strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(desc) > 500 {
		return nil, fmt.Errorf("%w: 工作空间描述不能超过 500 个字符", ErrValidation)
	}

	if _, dupErr := s.app.FindFirstRecordByFilter(
		schema.ColWorkspaces,
		"slug = {:slug}",
		dbx.Params{"slug": slug},
	); dupErr == nil {
		return nil, fmt.Errorf("%w: 工作空间标识 %q 已被占用", ErrConflict, slug)
	} else if !errors.Is(dupErr, sql.ErrNoRows) {
		return nil, dupErr
	}

	_, _ = s.svc.EnsureUserProfile(actor, "")

	wsCol, err := s.app.FindCollectionByNameOrId(schema.ColWorkspaces)
	if err != nil {
		return nil, err
	}
	wsRec := core.NewRecord(wsCol)
	wsRec.Set("slug", slug)
	wsRec.Set("name", name)
	wsRec.Set("description", desc)
	wsRec.Set("kind", WorkspaceKindTeam)
	wsRec.Set("owner_user_id", actor.ID)
	wsRec.Set("is_system", false)
	if err := s.app.Save(wsRec); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, fmt.Errorf("%w: 工作空间标识 %q 已被占用", ErrConflict, slug)
		}
		return nil, err
	}

	if err := s.ensureWorkspaceMemberRow(wsRec.Id, actor.ID, WorkspaceRoleOwner, actor.ID); err != nil {
		_ = s.app.Delete(wsRec)
		return nil, err
	}

	dto := recordToWorkspaceDTO(wsRec, WorkspaceRoleOwner, 1, 0)
	return &dto, nil
}

// UpdateWorkspace updates a workspace's name and/or description (requires WS owner/admin or platform admin).
func (s *WorkspaceService) UpdateWorkspace(idOrSlug string, in UpdateWorkspaceInput, actor *auth.Actor) (*WorkspaceDTO, error) {
	if actor == nil {
		return nil, ErrForbidden
	}
	rec, err := s.FindWorkspaceRecord(idOrSlug)
	if err != nil {
		return nil, err
	}
	if !s.CanManageWorkspace(actor, rec.Id) {
		return nil, ErrForbidden
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" || utf8.RuneCountInString(name) > 120 {
			return nil, fmt.Errorf("%w: 工作空间名称长度需在 1 到 120 个字符之间", ErrValidation)
		}
		rec.Set("name", name)
	}
	if in.Description != nil {
		desc := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(desc) > 500 {
			return nil, fmt.Errorf("%w: 工作空间描述不能超过 500 个字符", ErrValidation)
		}
		rec.Set("description", desc)
	}
	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	role, _ := s.WorkspaceRole(actor, rec.Id)
	if role == "" && actor.IsAdmin {
		role = WorkspaceRoleOwner
	}
	memberCounts, toolCounts := s.batchWorkspaceCounts([]*core.Record{rec})
	dto := recordToWorkspaceDTO(rec, role, memberCounts[rec.Id], toolCounts[rec.Id])
	return &dto, nil
}

// DeleteWorkspace removes an empty, non-system team workspace (requires WS owner or platform admin).
func (s *WorkspaceService) DeleteWorkspace(idOrSlug string, actor *auth.Actor) error {
	if actor == nil {
		return ErrForbidden
	}
	rec, err := s.FindWorkspaceRecord(idOrSlug)
	if err != nil {
		return err
	}
	if !actor.AllowsWorkspace(rec.Id) {
		return ErrForbidden
	}
	if !actor.IsAdmin {
		role, rErr := s.WorkspaceRole(actor, rec.Id)
		if rErr != nil || role != WorkspaceRoleOwner {
			return fmt.Errorf("%w: 只有工作空间 owner 或平台管理员可以删除工作空间", ErrForbidden)
		}
	}
	if rec.GetBool("is_system") || rec.GetString("kind") == WorkspaceKindPersonal {
		return fmt.Errorf("%w: 系统空间与个人空间不可删除", ErrConflict)
	}
	toolCnt, err := s.app.CountRecords(schema.ColTools, dbx.HashExp{"workspace_id": rec.Id})
	if err != nil {
		return err
	}
	if toolCnt > 0 {
		return fmt.Errorf("%w: 该工作空间下仍有 %d 个微应用，请先迁移或删除后再删除空间", ErrConflict, toolCnt)
	}
	if _, colErr := s.app.FindCollectionByNameOrId(schema.ColConnections); colErr == nil {
		connCnt, cErr := s.app.CountRecords(schema.ColConnections, dbx.HashExp{
			"scope":        "workspace",
			"workspace_id": rec.Id,
		})
		if cErr != nil {
			return cErr
		}
		if connCnt > 0 {
			return fmt.Errorf("%w: 该工作空间下仍有 %d 个通知通道连接器，请先删除连接器后再删除空间", ErrConflict, connCnt)
		}
	}

	if members, mErr := s.app.FindRecordsByFilter(
		schema.ColWorkspaceMembers,
		"workspace_id = {:ws}",
		"",
		5000,
		0,
		dbx.Params{"ws": rec.Id},
	); mErr == nil {
		for _, m := range members {
			_ = s.app.Delete(m)
		}
	}
	return s.app.Delete(rec)
}

// ListWorkspaceMembers lists all members of a workspace with profile metadata.
func (s *WorkspaceService) ListWorkspaceMembers(idOrSlug string, actor *auth.Actor) ([]WorkspaceMemberDTO, error) {
	if actor == nil {
		return nil, ErrForbidden
	}
	ws, err := s.FindWorkspaceRecord(idOrSlug)
	if err != nil {
		return nil, err
	}
	if !s.CanViewWorkspace(actor, ws.Id) {
		return nil, ErrForbidden
	}
	members, err := s.app.FindRecordsByFilter(
		schema.ColWorkspaceMembers,
		"workspace_id = {:ws}",
		"+created",
		500,
		0,
		dbx.Params{"ws": ws.Id},
	)
	if err != nil {
		return nil, err
	}
	out := make([]WorkspaceMemberDTO, 0, len(members))
	for _, m := range members {
		out = append(out, s.memberRecordToDTO(m))
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := workspaceRoleRank(out[i].Role), workspaceRoleRank(out[j].Role)
		if ri != rj {
			return ri > rj
		}
		return out[i].Created < out[j].Created
	})
	return out, nil
}

// AddWorkspaceMember adds a user (resolved by user_id or email) to a team workspace.
func (s *WorkspaceService) AddWorkspaceMember(idOrSlug string, in AddWorkspaceMemberInput, actor *auth.Actor) (*WorkspaceMemberDTO, error) {
	if actor == nil {
		return nil, ErrForbidden
	}
	ws, err := s.FindWorkspaceRecord(idOrSlug)
	if err != nil {
		return nil, err
	}
	if !s.CanManageWorkspace(actor, ws.Id) {
		return nil, ErrForbidden
	}
	if ws.GetString("kind") == WorkspaceKindPersonal {
		return nil, fmt.Errorf("%w: 个人空间不支持添加协作成员，请先创建团队空间", ErrValidation)
	}
	role, err := NormalizeWorkspaceRole(in.Role)
	if err != nil {
		return nil, err
	}
	actorRole, _ := s.WorkspaceRole(actor, ws.Id)
	if !actor.IsAdmin && actorRole != WorkspaceRoleOwner && role == WorkspaceRoleOwner {
		return nil, fmt.Errorf("%w: 仅工作空间 owner 或平台管理员可授予 owner 角色", ErrForbidden)
	}

	targetUserID, err := s.resolveUserIDForMembership(in.UserID, in.Email)
	if err != nil {
		return nil, err
	}

	if _, dupErr := s.app.FindFirstRecordByFilter(
		schema.ColWorkspaceMembers,
		"workspace_id = {:ws} && user_id = {:uid}",
		dbx.Params{"ws": ws.Id, "uid": targetUserID},
	); dupErr == nil {
		return nil, fmt.Errorf("%w: 该用户已是当前工作空间成员", ErrConflict)
	} else if !errors.Is(dupErr, sql.ErrNoRows) {
		return nil, dupErr
	}

	col, err := s.app.FindCollectionByNameOrId(schema.ColWorkspaceMembers)
	if err != nil {
		return nil, err
	}
	rec := core.NewRecord(col)
	rec.Set("workspace_id", ws.Id)
	rec.Set("user_id", targetUserID)
	rec.Set("role", role)
	rec.Set("invited_by", actor.ID)
	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	dto := s.memberRecordToDTO(rec)
	return &dto, nil
}

// UpdateWorkspaceMember changes an existing workspace member's RBAC role.
func (s *WorkspaceService) UpdateWorkspaceMember(idOrSlug, targetUserID, rawRole string, actor *auth.Actor) (*WorkspaceMemberDTO, error) {
	if actor == nil {
		return nil, ErrForbidden
	}
	ws, err := s.FindWorkspaceRecord(idOrSlug)
	if err != nil {
		return nil, err
	}
	if !s.CanManageWorkspace(actor, ws.Id) {
		return nil, ErrForbidden
	}
	if ws.GetString("kind") == WorkspaceKindPersonal {
		return nil, fmt.Errorf("%w: 不可修改个人空间的成员角色", ErrValidation)
	}
	newRole, err := NormalizeWorkspaceRole(rawRole)
	if err != nil {
		return nil, err
	}
	uid := strings.TrimSpace(targetUserID)
	memberRec, err := s.app.FindFirstRecordByFilter(
		schema.ColWorkspaceMembers,
		"workspace_id = {:ws} && user_id = {:uid}",
		dbx.Params{"ws": ws.Id, "uid": uid},
	)
	if err != nil {
		return nil, err
	}

	oldRole := strings.ToLower(strings.TrimSpace(memberRec.GetString("role")))
	actorRole, _ := s.WorkspaceRole(actor, ws.Id)
	if !actor.IsAdmin && actorRole != WorkspaceRoleOwner {
		if oldRole == WorkspaceRoleOwner || newRole == WorkspaceRoleOwner {
			return nil, fmt.Errorf("%w: 管理员无权修改 owner 角色或提升为 owner", ErrForbidden)
		}
	}
	if oldRole == WorkspaceRoleOwner && newRole != WorkspaceRoleOwner {
		ownerCount, cErr := s.app.CountRecords(schema.ColWorkspaceMembers, dbx.HashExp{
			"workspace_id": ws.Id,
			"role":         WorkspaceRoleOwner,
		})
		if cErr != nil {
			return nil, cErr
		}
		if ownerCount <= 1 {
			return nil, fmt.Errorf("%w: 禁止降级工作空间的最后一位 owner", ErrConflict)
		}
	}

	memberRec.Set("role", newRole)
	if err := s.app.Save(memberRec); err != nil {
		return nil, err
	}
	dto := s.memberRecordToDTO(memberRec)
	return &dto, nil
}

// RemoveWorkspaceMember removes a member from a team workspace, protecting the last owner.
func (s *WorkspaceService) RemoveWorkspaceMember(idOrSlug, targetUserID string, actor *auth.Actor) error {
	if actor == nil {
		return ErrForbidden
	}
	ws, err := s.FindWorkspaceRecord(idOrSlug)
	if err != nil {
		return err
	}
	if !s.CanManageWorkspace(actor, ws.Id) {
		return ErrForbidden
	}
	if ws.GetString("kind") == WorkspaceKindPersonal {
		return fmt.Errorf("%w: 不可移除个人空间的所有者", ErrValidation)
	}
	uid := strings.TrimSpace(targetUserID)
	memberRec, err := s.app.FindFirstRecordByFilter(
		schema.ColWorkspaceMembers,
		"workspace_id = {:ws} && user_id = {:uid}",
		dbx.Params{"ws": ws.Id, "uid": uid},
	)
	if err != nil {
		return err
	}

	targetRole := strings.ToLower(strings.TrimSpace(memberRec.GetString("role")))
	actorRole, _ := s.WorkspaceRole(actor, ws.Id)
	if !actor.IsAdmin && actorRole != WorkspaceRoleOwner && targetRole == WorkspaceRoleOwner {
		return fmt.Errorf("%w: 管理员无权移除工作空间 owner", ErrForbidden)
	}
	if targetRole == WorkspaceRoleOwner {
		ownerCount, cErr := s.app.CountRecords(schema.ColWorkspaceMembers, dbx.HashExp{
			"workspace_id": ws.Id,
			"role":         WorkspaceRoleOwner,
		})
		if cErr != nil {
			return cErr
		}
		if ownerCount <= 1 {
			return fmt.Errorf("%w: 禁止移除工作空间的最后一位 owner", ErrConflict)
		}
	}
	return s.app.Delete(memberRec)
}

func (s *WorkspaceService) resolveUserIDForMembership(rawUserID, rawEmail string) (string, error) {
	if uid := strings.TrimSpace(rawUserID); uid != "" {
		if prof, err := s.app.FindFirstRecordByFilter(schema.ColUserProfiles, "user_id = {:uid}", dbx.Params{"uid": uid}); err == nil && prof != nil {
			return uid, nil
		}
		if localUser, err := s.app.FindRecordById("users", uid); err == nil && localUser != nil {
			_, _ = s.svc.EnsureUserProfile(&auth.Actor{ID: localUser.Id, Email: localUser.Email(), Name: localUser.GetString("name"), Role: "user"}, "")
			return localUser.Id, nil
		}
		return "", sql.ErrNoRows
	}

	email := strings.ToLower(strings.TrimSpace(rawEmail))
	if email == "" {
		return "", fmt.Errorf("%w: 请提供 user_id 或 email", ErrValidation)
	}

	var matchedUserID string
	if err := s.app.DB().NewQuery(
		"SELECT user_id FROM "+schema.ColUserProfiles+" WHERE LOWER(email) = {:email} LIMIT 1",
	).Bind(dbx.Params{"email": email}).Row(&matchedUserID); err == nil && matchedUserID != "" {
		return matchedUserID, nil
	}

	if localUser, err := s.app.FindAuthRecordByEmail("users", email); err == nil && localUser != nil {
		_, _ = s.svc.EnsureUserProfile(&auth.Actor{ID: localUser.Id, Email: localUser.Email(), Name: localUser.GetString("name"), Role: "user"}, "")
		return localUser.Id, nil
	}
	return "", sql.ErrNoRows
}

func (s *WorkspaceService) memberRecordToDTO(m *core.Record) WorkspaceMemberDTO {
	uid := m.GetString("user_id")
	dto := WorkspaceMemberDTO{
		ID:          m.Id,
		WorkspaceID: m.GetString("workspace_id"),
		UserID:      uid,
		Role:        m.GetString("role"),
		Created:     m.GetDateTime("created").String(),
		Updated:     m.GetDateTime("updated").String(),
	}
	if prof, err := s.app.FindFirstRecordByFilter(schema.ColUserProfiles, "user_id = {:uid}", dbx.Params{"uid": uid}); err == nil && prof != nil {
		dto.Email = prof.GetString("email")
		dto.Name = prof.GetString("name")
		dto.Handle = prof.GetString("handle")
		dto.Avatar = prof.GetString("avatar_url")
	}
	if dto.Name == "" {
		if dto.Handle != "" {
			dto.Name = dto.Handle
		} else if dto.Email != "" {
			dto.Name = strings.Split(dto.Email, "@")[0]
		} else {
			dto.Name = uid
		}
	}
	return dto
}

func (s *WorkspaceService) batchWorkspaceCounts(records []*core.Record) (map[string]int, map[string]int) {
	memberCounts := make(map[string]int, len(records))
	toolCounts := make(map[string]int, len(records))
	if s == nil || s.app == nil || s.app.DB() == nil || len(records) == 0 {
		return memberCounts, toolCounts
	}

	ids := make([]string, len(records))
	for i, r := range records {
		ids[i] = r.Id
	}
	inExpr, params := buildSlugInClause("w", ids)

	type countRow struct {
		WorkspaceID string `db:"workspace_id"`
		Cnt         int    `db:"cnt"`
	}
	var mRows []countRow
	if err := s.app.DB().NewQuery(
		fmt.Sprintf("SELECT workspace_id, COUNT(*) AS cnt FROM %s WHERE workspace_id IN (%s) GROUP BY workspace_id", schema.ColWorkspaceMembers, inExpr),
	).Bind(params).All(&mRows); err == nil {
		for _, r := range mRows {
			memberCounts[r.WorkspaceID] = r.Cnt
		}
	}

	var tRows []countRow
	if err := s.app.DB().NewQuery(
		fmt.Sprintf("SELECT workspace_id, COUNT(*) AS cnt FROM %s WHERE workspace_id IN (%s) GROUP BY workspace_id", schema.ColTools, inExpr),
	).Bind(params).All(&tRows); err == nil {
		for _, r := range tRows {
			toolCounts[r.WorkspaceID] = r.Cnt
		}
	}
	return memberCounts, toolCounts
}

func (s *WorkspaceService) listMemberWorkspaceIDs(userID string) []string {
	if s == nil || s.app == nil || strings.TrimSpace(userID) == "" {
		return nil
	}
	members, err := s.app.FindRecordsByFilter(
		schema.ColWorkspaceMembers,
		"user_id = {:uid}",
		"",
		500,
		0,
		dbx.Params{"uid": userID},
	)
	if err != nil {
		return nil
	}
	ids := make([]string, 0, len(members))
	for _, m := range members {
		if wsID := strings.TrimSpace(m.GetString("workspace_id")); wsID != "" {
			ids = append(ids, wsID)
		}
	}
	return ids
}

type workspaceBrief struct {
	slug string
	name string
}

func (s *WorkspaceService) batchWorkspaceBriefs(workspaceIDs []string) map[string]workspaceBrief {
	out := make(map[string]workspaceBrief, len(workspaceIDs))
	if s == nil || s.app == nil || s.app.DB() == nil || len(workspaceIDs) == 0 {
		return out
	}
	uniq := make([]string, 0, len(workspaceIDs))
	seen := make(map[string]struct{}, len(workspaceIDs))
	for _, id := range workspaceIDs {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; !ok {
			seen[trimmed] = struct{}{}
			uniq = append(uniq, trimmed)
		}
	}
	if len(uniq) == 0 {
		return out
	}

	type row struct {
		ID   string `db:"id"`
		Slug string `db:"slug"`
		Name string `db:"name"`
	}
	for start := 0; start < len(uniq); start += batchQuerySlugChunk {
		end := start + batchQuerySlugChunk
		if end > len(uniq) {
			end = len(uniq)
		}
		inExpr, params := buildSlugInClause("ws", uniq[start:end])
		var rows []row
		if err := s.app.DB().NewQuery(
			fmt.Sprintf("SELECT id, slug, name FROM %s WHERE id IN (%s)", schema.ColWorkspaces, inExpr),
		).Bind(params).All(&rows); err == nil {
			for _, r := range rows {
				out[r.ID] = workspaceBrief{slug: r.Slug, name: r.Name}
			}
		}
	}
	return out
}

func parseWorkspacePrivateHosts(rec *core.Record) []string {
	if rec == nil {
		return []string{}
	}
	var hosts []string
	_ = rec.UnmarshalJSONField("private_host_allowlist", &hosts)
	if len(hosts) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(hosts))
	out := make([]string, 0, len(hosts))
	for _, raw := range hosts {
		h := strings.ToLower(strings.TrimRight(strings.TrimSpace(raw), "."))
		if h == "" || IsHardBlockedPrivateHost(h) {
			continue
		}
		if _, dup := seen[h]; dup {
			continue
		}
		seen[h] = struct{}{}
		out = append(out, h)
	}
	sort.Strings(out)
	return out
}

func intersectPrivateHosts(workspaceHosts, platformPool []string) []string {
	if len(workspaceHosts) == 0 || len(platformPool) == 0 {
		return []string{}
	}
	poolSet := make(map[string]struct{}, len(platformPool))
	for _, h := range platformPool {
		norm := strings.ToLower(strings.TrimRight(strings.TrimSpace(h), "."))
		if norm == "" || IsHardBlockedPrivateHost(norm) {
			continue
		}
		poolSet[norm] = struct{}{}
	}
	out := make([]string, 0, len(workspaceHosts))
	seen := make(map[string]struct{}, len(workspaceHosts))
	for _, h := range workspaceHosts {
		norm := strings.ToLower(strings.TrimRight(strings.TrimSpace(h), "."))
		if norm == "" || IsHardBlockedPrivateHost(norm) {
			continue
		}
		if _, ok := poolSet[norm]; !ok {
			continue
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	sort.Strings(out)
	return out
}

// ResolveEffectivePrivateHosts returns the effective private hosts allowed for workspaceID:
// the intersection of workspace grants and the live platform private host pool (with hard-blocked targets stripped).
func (s *WorkspaceService) ResolveEffectivePrivateHosts(workspaceID string) []string {
	if s == nil || s.app == nil || s.svc == nil {
		return nil
	}
	wsID := strings.TrimSpace(workspaceID)
	if wsID == "" {
		return nil
	}
	pool := s.svc.GetJobsPrivateHostAllowlist()
	if len(pool) == 0 {
		return nil
	}
	rec, err := s.app.FindRecordById(schema.ColWorkspaces, wsID)
	if err != nil || rec == nil {
		return nil
	}
	eff := intersectPrivateHosts(parseWorkspacePrivateHosts(rec), pool)
	if len(eff) == 0 {
		return nil
	}
	return eff
}

// GetWorkspacePrivateHosts returns a workspace's granted private hosts and effective allowlist.
func (s *WorkspaceService) GetWorkspacePrivateHosts(idOrSlug string, actor *auth.Actor) (*WorkspacePrivateHostsDTO, error) {
	if actor == nil {
		return nil, ErrForbidden
	}
	rec, err := s.FindWorkspaceRecord(idOrSlug)
	if err != nil {
		return nil, err
	}
	if !s.CanViewWorkspace(actor, rec.Id) {
		return nil, ErrForbidden
	}
	pool := s.svc.GetJobsPrivateHostAllowlist()
	if pool == nil {
		pool = []string{}
	}
	granted := parseWorkspacePrivateHosts(rec)
	effective := intersectPrivateHosts(granted, pool)
	isPlatformAdmin := actor.IsAdmin && !actor.IsScopedToken() && strings.TrimSpace(actor.WorkspaceID) == ""

	dto := &WorkspacePrivateHostsDTO{
		WorkspaceID:    rec.Id,
		WorkspaceSlug:  rec.GetString("slug"),
		PrivateHosts:   granted,
		EffectiveHosts: effective,
		CanManage:      isPlatformAdmin,
	}
	if isPlatformAdmin {
		dto.PlatformPool = pool
	}
	return dto, nil
}

// SetWorkspacePrivateHosts updates a workspace's granted private hosts (Platform Admin only).
// Every requested host must already exist in the platform private host pool and must not be hard-blocked.
func (s *WorkspaceService) SetWorkspacePrivateHosts(idOrSlug string, rawHosts []string, actor *auth.Actor) (*WorkspacePrivateHostsDTO, error) {
	if actor == nil || !actor.IsAdmin || actor.IsScopedToken() || strings.TrimSpace(actor.WorkspaceID) != "" {
		return nil, fmt.Errorf("%w: 仅平台管理员可分配工作空间内网主机白名单", ErrForbidden)
	}
	rec, err := s.FindWorkspaceRecord(idOrSlug)
	if err != nil {
		return nil, err
	}
	normHosts, err := NormalizePrivateHostList(rawHosts, "private_hosts")
	if err != nil {
		return nil, err
	}
	pool := s.svc.GetJobsPrivateHostAllowlist()
	poolSet := make(map[string]struct{}, len(pool))
	for _, h := range pool {
		poolSet[strings.ToLower(strings.TrimRight(strings.TrimSpace(h), "."))] = struct{}{}
	}
	for _, h := range normHosts {
		if _, ok := poolSet[h]; !ok {
			return nil, fmt.Errorf("%w: 主机 %q 不在平台内网主机池（platform_private_host_allowlist）中，请先在平台设置中添加", ErrValidation, h)
		}
	}

	rec.Set("private_host_allowlist", normHosts)
	if err := s.app.Save(rec); err != nil {
		return nil, err
	}
	effective := intersectPrivateHosts(normHosts, pool)
	return &WorkspacePrivateHostsDTO{
		WorkspaceID:    rec.Id,
		WorkspaceSlug:  rec.GetString("slug"),
		PrivateHosts:   normHosts,
		EffectiveHosts: effective,
		PlatformPool:   pool,
		CanManage:      true,
	}, nil
}

func recordToWorkspaceDTO(rec *core.Record, myRole string, memberCount, toolCount int) WorkspaceDTO {
	privHosts := parseWorkspacePrivateHosts(rec)
	if len(privHosts) == 0 {
		privHosts = nil
	}
	return WorkspaceDTO{
		ID:                   rec.Id,
		Slug:                 rec.GetString("slug"),
		Name:                 rec.GetString("name"),
		Description:          rec.GetString("description"),
		Kind:                 rec.GetString("kind"),
		OwnerUserID:          rec.GetString("owner_user_id"),
		IsSystem:             rec.GetBool("is_system"),
		MaxTools:             rec.GetInt("max_tools"),
		MaxVersions:          rec.GetInt("max_versions"),
		MaxBlobBytes:         int64(rec.GetInt("max_blob_bytes")),
		PrivateHostAllowlist: privHosts,
		MyRole:               myRole,
		MemberCount:          memberCount,
		ToolCount:            toolCount,
		Created:              rec.GetDateTime("created").String(),
		Updated:              rec.GetDateTime("updated").String(),
	}
}
