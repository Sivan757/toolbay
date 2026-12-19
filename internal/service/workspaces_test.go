package service

import (
	"errors"
	"testing"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/schema"
)

func TestBackfillWorkspacesProtectsSuperuserMealAndPreservesData(t *testing.T) {
	svc := newTestService(t)
	app := svc.App()

	toolsCol, err := app.FindCollectionByNameOrId(schema.ColTools)
	if err != nil {
		t.Fatalf("find tools col: %v", err)
	}
	// Simulate pre-v2.0 schema where tb_tools.workspace_id was nullable so legacy empty rows can be seeded.
	if tf, ok := toolsCol.Fields.GetByName("workspace_id").(*core.TextField); ok && tf != nil && tf.Required {
		tf.Required = false
		if err := app.Save(toolsCol); err != nil {
			t.Fatalf("relax workspace_id for legacy seed: %v", err)
		}
	}

	// Simulate pre-v0.11 live `meal` app owned by superuser with empty workspace_id.
	mealRec := core.NewRecord(toolsCol)
	mealRec.Set("slug", "meal")
	mealRec.Set("name", "拼好饭")
	mealRec.Set("description", "团队拼好饭点餐")
	mealRec.Set("category", "效率工具")
	mealRec.Set("owner_id", "superuser:wg7ltx60ufkeggn")
	mealRec.Set("owner_name", "系统管理员")
	mealRec.Set("owner_email", "admin@zealwon.com")
	mealRec.Set("visibility", "public")
	mealRec.Set("active_version", 3)
	mealRec.Set("latest_version", 3)
	mealRec.Set("strict_csp", true)
	mealRec.Set("workspace_id", "")
	if err := app.Save(mealRec); err != nil {
		t.Fatalf("save legacy meal tool: %v", err)
	}

	// Seed legacy `meal` KV (`config.days = [1, 2, 4]`) and `orders` rows.
	if _, err := svc.SetKV("meal", "config", map[string]any{"days": []int{1, 2, 4}}, "admin@zealwon.com"); err != nil {
		t.Fatalf("seed meal kv: %v", err)
	}
	if _, err := svc.AddRow("meal", "orders", map[string]any{"user": "张三", "dish": "黄焖鸡"}, "visitor:1"); err != nil {
		t.Fatalf("seed meal row: %v", err)
	}

	// Also seed a legacy normal-user tool without workspace_id or user profile.
	aliceTool := core.NewRecord(toolsCol)
	aliceTool.Set("slug", "alice-legacy")
	aliceTool.Set("name", "Alice Legacy")
	aliceTool.Set("owner_id", "user_alice_legacy")
	aliceTool.Set("owner_name", "Alice")
	aliceTool.Set("owner_email", "alice@example.com")
	aliceTool.Set("visibility", "private")
	aliceTool.Set("active_version", 1)
	aliceTool.Set("latest_version", 1)
	aliceTool.Set("workspace_id", "")
	if err := app.Save(aliceTool); err != nil {
		t.Fatalf("save legacy alice tool: %v", err)
	}

	// Run BackfillWorkspaces twice to verify idempotency.
	if err := svc.BackfillWorkspaces(); err != nil {
		t.Fatalf("first BackfillWorkspaces: %v", err)
	}
	if err := svc.BackfillWorkspaces(); err != nil {
		t.Fatalf("second BackfillWorkspaces: %v", err)
	}

	officialWS, err := svc.FindWorkspaceRecord(OfficialWorkspaceSlug)
	if err != nil {
		t.Fatalf("find official workspace: %v", err)
	}
	if !officialWS.GetBool("is_system") || officialWS.GetString("kind") != WorkspaceKindTeam {
		t.Fatalf("unexpected official workspace: kind=%s is_system=%v", officialWS.GetString("kind"), officialWS.GetBool("is_system"))
	}

	// Verify `meal` landed in `official` without touching slug, owner_id, owner_email, active_version, visibility, KV, or rows.
	reloadedMeal, err := svc.FindToolRecord("meal")
	if err != nil {
		t.Fatalf("reload meal: %v", err)
	}
	if reloadedMeal.GetString("workspace_id") != officialWS.Id {
		t.Fatalf("expected meal workspace_id=%s, got %s", officialWS.Id, reloadedMeal.GetString("workspace_id"))
	}
	if reloadedMeal.GetString("slug") != "meal" ||
		reloadedMeal.GetString("owner_id") != "superuser:wg7ltx60ufkeggn" ||
		reloadedMeal.GetString("owner_email") != "admin@zealwon.com" ||
		reloadedMeal.GetInt("active_version") != 3 ||
		reloadedMeal.GetString("visibility") != "public" {
		t.Fatalf("backfill mutated invariant meal fields: %+v", reloadedMeal.PublicExport())
	}

	kvEntries, err := svc.ListKV("meal")
	if err != nil || len(kvEntries) != 1 || kvEntries[0].Key != "config" {
		t.Fatalf("expected meal KV config untouched, got %+v err=%v", kvEntries, err)
	}
	rows, err := svc.ListRows("meal", "orders", 10)
	if err != nil || len(rows) != 1 {
		t.Fatalf("expected meal orders row untouched, got %+v err=%v", rows, err)
	}

	// Verify Alice's legacy tool was placed in her personal workspace with profile + membership backfilled.
	reloadedAlice, err := svc.FindToolRecord("alice-legacy")
	if err != nil {
		t.Fatalf("reload alice-legacy: %v", err)
	}
	aliceWSID := reloadedAlice.GetString("workspace_id")
	if aliceWSID == "" || aliceWSID == officialWS.Id {
		t.Fatalf("expected alice-legacy in personal workspace, got %q", aliceWSID)
	}
	aliceWS, err := svc.FindWorkspaceRecord(aliceWSID)
	if err != nil || aliceWS.GetString("kind") != WorkspaceKindPersonal || aliceWS.GetString("owner_user_id") != "user_alice_legacy" {
		t.Fatalf("unexpected alice personal workspace: %+v err=%v", aliceWS, err)
	}

	// OIDC/platform admin can manage `meal` and transfer it to a team workspace seamlessly.
	oidcAdmin := &auth.Actor{ID: "usr_oidc_admin", Email: "boss@zealwon.com", Name: "Boss", Role: "admin", IsAdmin: true}
	if !svc.CanManageTool(oidcAdmin, reloadedMeal) {
		t.Fatal("expected platform_admin to manage official/meal tool")
	}
	teamWS, err := svc.CreateWorkspace(CreateWorkspaceInput{Slug: "zealwon-ops", Name: "Zealwon Ops"}, oidcAdmin)
	if err != nil {
		t.Fatalf("create team ws: %v", err)
	}
	moved, err := svc.UpdateTool("meal", UpdateToolInput{WorkspaceID: &teamWS.ID}, oidcAdmin)
	if err != nil {
		t.Fatalf("transfer meal to team workspace: %v", err)
	}
	if moved.WorkspaceID != teamWS.ID || moved.WorkspaceSlug != "zealwon-ops" {
		t.Fatalf("expected meal moved to zealwon-ops, got ws_id=%s ws_slug=%s", moved.WorkspaceID, moved.WorkspaceSlug)
	}
}

func TestWorkspacesRBACMatrixAndMemberGuards(t *testing.T) {
	svc := newTestService(t)

	owner := &auth.Actor{ID: "u_owner", Email: "owner@example.com", Name: "Owner", Role: "user"}
	wsAdmin := &auth.Actor{ID: "u_admin", Email: "wsadmin@example.com", Name: "WSAdmin", Role: "user"}
	dev := &auth.Actor{ID: "u_dev", Email: "dev@example.com", Name: "Dev", Role: "user"}
	viewer := &auth.Actor{ID: "u_viewer", Email: "viewer@example.com", Name: "Viewer", Role: "user"}
	outsider := &auth.Actor{ID: "u_out", Email: "out@example.com", Name: "Outsider", Role: "user"}
	platAdmin := &auth.Actor{ID: "u_plat", Email: "plat@example.com", Name: "PlatformAdmin", Role: "admin", IsAdmin: true}

	for _, a := range []*auth.Actor{owner, wsAdmin, dev, viewer, outsider, platAdmin} {
		if _, err := svc.EnsureUserProfile(a, ""); err != nil {
			t.Fatalf("EnsureUserProfile %s: %v", a.ID, err)
		}
	}

	ws, err := svc.CreateWorkspace(CreateWorkspaceInput{
		Slug:        "team-alpha",
		Name:        "Team Alpha",
		Description: "Collaboration workspace",
	}, owner)
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if ws.Kind != WorkspaceKindTeam || ws.MyRole != WorkspaceRoleOwner {
		t.Fatalf("unexpected created workspace: %+v", ws)
	}

	// Duplicate slug returns ErrConflict.
	if _, err := svc.CreateWorkspace(CreateWorkspaceInput{Slug: "team-alpha", Name: "Dup"}, owner); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict on duplicate slug, got %v", err)
	}

	// Add members with distinct RBAC roles.
	if _, err := svc.AddWorkspaceMember(ws.Slug, AddWorkspaceMemberInput{Email: "wsadmin@example.com", Role: WorkspaceRoleAdmin}, owner); err != nil {
		t.Fatalf("add wsAdmin: %v", err)
	}
	if _, err := svc.AddWorkspaceMember(ws.Slug, AddWorkspaceMemberInput{Email: "dev@example.com", Role: WorkspaceRoleDeveloper}, owner); err != nil {
		t.Fatalf("add dev: %v", err)
	}
	if _, err := svc.AddWorkspaceMember(ws.Slug, AddWorkspaceMemberInput{Email: "viewer@example.com", Role: WorkspaceRoleViewer}, wsAdmin); err != nil {
		t.Fatalf("add viewer by wsAdmin: %v", err)
	}

	// WS admin cannot promote someone to owner or modify/remove owner.
	if _, err := svc.UpdateWorkspaceMember(ws.Slug, dev.ID, WorkspaceRoleOwner, wsAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected wsAdmin promote-to-owner forbidden, got %v", err)
	}
	if err := svc.RemoveWorkspaceMember(ws.Slug, owner.ID, wsAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected wsAdmin remove owner forbidden, got %v", err)
	}
	// Even owner cannot remove or demote the last owner.
	if err := svc.RemoveWorkspaceMember(ws.Slug, owner.ID, owner); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict removing last owner, got %v", err)
	}
	if _, err := svc.UpdateWorkspaceMember(ws.Slug, owner.ID, WorkspaceRoleAdmin, owner); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict demoting last owner, got %v", err)
	}

	// Publish a private tool inside team-alpha by owner, and another by dev.
	html := []byte(`<!doctype html><html><body>hello</body></html>`)
	ownerTool, _, err := svc.Publish(PublishInput{
		Slug:          "alpha-owner-app",
		Name:          "Owner App",
		Visibility:    "private",
		WorkspaceSlug: ws.Slug,
		HTMLBytes:     html,
		Activate:      true,
	}, owner)
	if err != nil {
		t.Fatalf("owner publish in team ws: %v", err)
	}
	if ownerTool.WorkspaceID != ws.ID || ownerTool.WorkspaceSlug != ws.Slug {
		t.Fatalf("expected tool bound to team-alpha, got %+v", ownerTool)
	}

	devTool, _, err := svc.Publish(PublishInput{
		Slug:        "alpha-dev-app",
		Name:        "Dev App",
		Visibility:  "private",
		WorkspaceID: ws.ID,
		HTMLBytes:   html,
		Activate:    true,
	}, dev)
	if err != nil {
		t.Fatalf("dev publish in team ws: %v", err)
	}

	// Viewer cannot publish into workspace.
	if _, _, err := svc.Publish(PublishInput{
		Slug:        "alpha-viewer-app",
		Name:        "Viewer App",
		Visibility:  "private",
		WorkspaceID: ws.ID,
		HTMLBytes:   html,
		Activate:    true,
	}, viewer); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected viewer publish forbidden, got %v", err)
	}

	// Viewer CAN view private team tool, CANNOT manage it; Outsider CANNOT view it.
	if got, err := svc.GetTool("alpha-owner-app", viewer); err != nil || got.CanManage {
		t.Fatalf("expected viewer to view private tool with can_manage=false, got=%+v err=%v", got, err)
	}
	if _, err := svc.GetTool("alpha-owner-app", outsider); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected outsider GetTool forbidden, got %v", err)
	}
	if _, err := svc.ListToolsWithWorkspace(outsider, "all", ws.Slug); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected outsider workspace listing forbidden, got %v", err)
	}

	// Dev CAN update owner's tool in team workspace, CANNOT delete or sunset owner's tool,
	// CAN delete their own tool!
	newName := "Updated By Dev"
	if _, err := svc.UpdateTool("alpha-owner-app", UpdateToolInput{Name: &newName}, dev); err != nil {
		t.Fatalf("expected dev to update workspace tool: %v", err)
	}
	if err := svc.DeleteTool("alpha-owner-app", dev); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected dev deleting teammate's tool to be forbidden, got %v", err)
	}
	if _, err := svc.SetLifecycle("alpha-owner-app", SetLifecycleInput{Status: LifecycleSunsetting}, dev); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected dev sunsetting teammate's tool to be forbidden, got %v", err)
	}
	if err := svc.DeleteTool(devTool.Slug, dev); err != nil {
		t.Fatalf("expected dev to delete own tool: %v", err)
	}

	// WS admin CAN delete owner's tool in workspace, CANNOT delete workspace itself.
	if err := svc.DeleteWorkspace(ws.Slug, wsAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected wsAdmin delete workspace forbidden, got %v", err)
	}
	// Owner cannot delete non-empty workspace (ErrConflict).
	if err := svc.DeleteWorkspace(ws.Slug, owner); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict deleting non-empty workspace, got %v", err)
	}

	// Workspace-scoped API token restricts access to that workspace only.
	personalTool, _, err := svc.Publish(PublishInput{
		Slug:       "owner-personal-app",
		Name:       "Personal App",
		Visibility: "private",
		HTMLBytes:  html,
		Activate:   true,
	}, owner)
	if err != nil {
		t.Fatalf("owner personal publish: %v", err)
	}
	if personalTool.WorkspaceID == "" || personalTool.WorkspaceID == ws.ID {
		t.Fatalf("expected personal tool in personal workspace, got %+v", personalTool)
	}
	wsTokRes, err := svc.CreateAPITokenWithWorkspace("Alpha Token", []string{"deploy", "read"}, nil, ws.Slug, owner)
	if err != nil {
		t.Fatalf("CreateAPITokenWithWorkspace: %v", err)
	}
	wsTokActor, err := svc.ValidateAPIToken(wsTokRes.RawToken)
	if err != nil {
		t.Fatalf("ValidateAPIToken: %v", err)
	}
	if wsTokActor.WorkspaceID != ws.ID {
		t.Fatalf("expected token actor workspace_id=%s, got %s", ws.ID, wsTokActor.WorkspaceID)
	}
	tokTools, err := svc.ListTools(wsTokActor, "all")
	if err != nil || len(tokTools) != 1 || tokTools[0].Slug != "alpha-owner-app" {
		t.Fatalf("expected workspace token to list only alpha-owner-app, got %+v err=%v", tokTools, err)
	}
	if _, err := svc.GetTool("owner-personal-app", wsTokActor); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected workspace token blocked from other workspace tool, got %v", err)
	}

	// WS admin deletes remaining tool, then owner deletes empty workspace cleanly.
	if err := svc.DeleteTool("alpha-owner-app", wsAdmin); err != nil {
		t.Fatalf("expected wsAdmin to delete workspace tool: %v", err)
	}
	if err := svc.DeleteWorkspace(ws.Slug, owner); err != nil {
		t.Fatalf("expected owner to delete empty workspace: %v", err)
	}
	// Official & personal workspaces cannot be deleted even by platform admin.
	officialWS, _ := svc.EnsureOfficialWorkspace()
	if err := svc.DeleteWorkspace(officialWS.Id, platAdmin); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected official workspace delete rejected with ErrConflict, got %v", err)
	}
	// Verify member rows were cleaned up on workspace deletion.
	remMembers, _ := svc.App().CountRecords(schema.ColWorkspaceMembers, dbx.HashExp{"workspace_id": ws.ID})
	if remMembers != 0 {
		t.Fatalf("expected 0 remaining members for deleted workspace, got %d", remMembers)
	}

	// Compile-time check that *Service satisfies notify.AccessChecker method signatures.
	var _ interface {
		WorkspaceRole(actor *auth.Actor, workspaceID string) (string, error)
		CanViewTool(actor *auth.Actor, toolRec *core.Record) bool
		CanManageTool(actor *auth.Actor, toolRec *core.Record) bool
	} = svc
}

func TestConsoleOverviewWorkspaceIsolationAndDeleteWorkspaceConnectionGuard(t *testing.T) {
	svc := newTestService(t)
	owner := &auth.Actor{ID: "u_iso_owner", Email: "iso@example.com", Name: "IsoOwner", Role: "user"}
	admin := &auth.Actor{ID: "u_iso_admin", Email: "isoadm@example.com", Name: "IsoAdmin", Role: "admin", IsAdmin: true}
	_, _ = svc.EnsureUserProfile(owner, "")
	_, _ = svc.EnsureUserProfile(admin, "")

	wsA, err := svc.CreateWorkspace(CreateWorkspaceInput{Slug: "ws-iso-a", Name: "WS Iso A"}, owner)
	if err != nil {
		t.Fatalf("create wsA: %v", err)
	}
	wsB, err := svc.CreateWorkspace(CreateWorkspaceInput{Slug: "ws-iso-b", Name: "WS Iso B"}, owner)
	if err != nil {
		t.Fatalf("create wsB: %v", err)
	}

	html := []byte(`<!doctype html><html><body>ok</body></html>`)
	if _, _, err := svc.Publish(PublishInput{Slug: "iso-app-a", Name: "App A", Visibility: "private", WorkspaceID: wsA.ID, HTMLBytes: html, Activate: true}, owner); err != nil {
		t.Fatalf("publish app A: %v", err)
	}
	if _, _, err := svc.Publish(PublishInput{Slug: "iso-app-b", Name: "App B", Visibility: "private", WorkspaceID: wsB.ID, HTMLBytes: html, Activate: true}, owner); err != nil {
		t.Fatalf("publish app B: %v", err)
	}

	// Workspace-scoped owner token sees ONLY wsA in GetConsoleOverview.
	wsTokRes, err := svc.CreateAPITokenWithWorkspace("WS-A Token", []string{"read", "deploy"}, nil, wsA.ID, owner)
	if err != nil {
		t.Fatalf("create wsA token: %v", err)
	}
	wsActor, err := svc.ValidateAPIToken(wsTokRes.RawToken)
	if err != nil {
		t.Fatalf("validate wsA token: %v", err)
	}
	ov, err := svc.GetConsoleOverview(wsActor, 7)
	if err != nil {
		t.Fatalf("GetConsoleOverview(wsActor): %v", err)
	}
	if len(ov.Tools) != 1 || ov.Tools[0].Slug != "iso-app-a" || ov.Totals.ToolCount != 1 {
		t.Fatalf("expected only iso-app-a in workspace-scoped overview, got %+v", ov.Tools)
	}

	// Workspace-scoped admin token also MUST NOT leak tools from other workspaces.
	adminWsTokRes, err := svc.CreateAPITokenWithWorkspace("Admin WS-A Token", []string{"read", "deploy"}, nil, wsA.ID, admin)
	if err != nil {
		t.Fatalf("create admin wsA token: %v", err)
	}
	adminWsActor, err := svc.ValidateAPIToken(adminWsTokRes.RawToken)
	if err != nil {
		t.Fatalf("validate admin wsA token: %v", err)
	}
	adminOv, err := svc.GetConsoleOverview(adminWsActor, 7)
	if err != nil {
		t.Fatalf("GetConsoleOverview(adminWsActor): %v", err)
	}
	if len(adminOv.Tools) != 1 || adminOv.Tools[0].Slug != "iso-app-a" {
		t.Fatalf("expected workspace-scoped admin overview isolated to wsA, got %+v", adminOv.Tools)
	}

	// DeleteWorkspace MUST fail with ErrConflict if a workspace-scoped tb_connections row still exists.
	wsEmpty, err := svc.CreateWorkspace(CreateWorkspaceInput{Slug: "ws-conn-guard", Name: "WS Conn Guard"}, owner)
	if err != nil {
		t.Fatalf("create wsEmpty: %v", err)
	}
	connCol, err := svc.App().FindCollectionByNameOrId(schema.ColConnections)
	if err != nil {
		t.Fatalf("find tb_connections: %v", err)
	}
	connRec := core.NewRecord(connCol)
	connRec.Set("name", "Team Feishu")
	connRec.Set("scope", "workspace")
	connRec.Set("workspace_id", wsEmpty.ID)
	connRec.Set("owner_id", owner.ID)
	connRec.Set("owner_name", owner.Name)
	connRec.Set("provider_type", "feishu_webhook")
	connRec.Set("config_enc", "enc:v1:stub")
	connRec.Set("enabled", true)
	if err := svc.App().Save(connRec); err != nil {
		t.Fatalf("save workspace connection: %v", err)
	}

	if err := svc.DeleteWorkspace(wsEmpty.Slug, owner); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict deleting workspace with active connections, got %v", err)
	}
	if err := svc.App().Delete(connRec); err != nil {
		t.Fatalf("delete workspace connection: %v", err)
	}
	if err := svc.DeleteWorkspace(wsEmpty.Slug, owner); err != nil {
		t.Fatalf("expected DeleteWorkspace to succeed after removing connection, got %v", err)
	}
}

func TestConsoleOverviewRespectsTeamWorkspaceAndFilter(t *testing.T) {
	svc := newTestService(t)

	owner := &auth.Actor{ID: "ov-owner", Email: "ov-owner@example.com", Name: "Owner"}
	dev := &auth.Actor{ID: "ov-dev", Email: "ov-dev@example.com", Name: "Dev"}
	viewer := &auth.Actor{ID: "ov-viewer", Email: "ov-viewer@example.com", Name: "Viewer"}
	outsider := &auth.Actor{ID: "ov-outsider", Email: "ov-outsider@example.com", Name: "Outsider"}

	for _, a := range []*auth.Actor{owner, dev, viewer, outsider} {
		if _, err := svc.EnsureUserProfile(a, ""); err != nil {
			t.Fatalf("ensure profile %s: %v", a.ID, err)
		}
	}

	personalWS, err := svc.EnsurePersonalWorkspace(owner.ID, owner.Name)
	if err != nil {
		t.Fatalf("ensure personal ws: %v", err)
	}
	teamWS, err := svc.CreateWorkspace(CreateWorkspaceInput{Name: "Data Team", Slug: "data-team"}, owner)
	if err != nil {
		t.Fatalf("create team ws: %v", err)
	}
	if _, err := svc.AddWorkspaceMember(teamWS.ID, AddWorkspaceMemberInput{UserID: dev.ID, Role: WorkspaceRoleDeveloper}, owner); err != nil {
		t.Fatalf("add developer: %v", err)
	}
	if _, err := svc.AddWorkspaceMember(teamWS.ID, AddWorkspaceMemberInput{UserID: viewer.ID, Role: WorkspaceRoleViewer}, owner); err != nil {
		t.Fatalf("add viewer: %v", err)
	}

	if _, _, err := svc.Publish(PublishInput{
		Slug:        "owner-personal-app",
		Name:        "Owner Personal App",
		Visibility:  "private",
		WorkspaceID: personalWS.Id,
		SourceType:  "html",
		HTMLBytes:   []byte("<!doctype html><html><body>personal</body></html>"),
		Activate:    true,
	}, owner); err != nil {
		t.Fatalf("publish personal app: %v", err)
	}

	if _, _, err := svc.Publish(PublishInput{
		Slug:        "team-shared-app",
		Name:        "Team Shared App",
		Visibility:  "private",
		WorkspaceID: teamWS.ID,
		SourceType:  "html",
		HTMLBytes:   []byte("<!doctype html><html><body>team</body></html>"),
		Activate:    true,
	}, owner); err != nil {
		t.Fatalf("publish team app: %v", err)
	}

	// Developer in team workspace must see team-shared-app in both unfiltered and workspace-filtered overview.
	devAll, err := svc.GetConsoleOverview(dev, 7)
	if err != nil {
		t.Fatalf("dev overview all: %v", err)
	}
	if devAll.Totals.ToolCount != 1 || len(devAll.Tools) != 1 || devAll.Tools[0].Slug != "team-shared-app" {
		t.Fatalf("expected dev to see 1 manageable team tool, got count=%d tools=%+v", devAll.Totals.ToolCount, devAll.Tools)
	}

	// Owner filtered by team workspace sees only the team tool, whereas unfiltered sees both (2 tools).
	ownerAll, err := svc.GetConsoleOverview(owner, 7)
	if err != nil {
		t.Fatalf("owner overview all: %v", err)
	}
	if ownerAll.Totals.ToolCount != 2 {
		t.Fatalf("expected owner unfiltered tool count=2, got %d", ownerAll.Totals.ToolCount)
	}
	ownerTeam, err := svc.GetConsoleOverviewWithWorkspace(owner, 7, teamWS.Slug)
	if err != nil {
		t.Fatalf("owner overview team: %v", err)
	}
	if ownerTeam.Totals.ToolCount != 1 || len(ownerTeam.Tools) != 1 || ownerTeam.Tools[0].Slug != "team-shared-app" {
		t.Fatalf("expected owner team-scoped tool count=1, got %d (%+v)", ownerTeam.Totals.ToolCount, ownerTeam.Tools)
	}

	// Viewer can view workspace (0 manageable tools), while outsider gets ErrForbidden.
	viewerTeam, err := svc.GetConsoleOverviewWithWorkspace(viewer, 7, teamWS.ID)
	if err != nil {
		t.Fatalf("viewer overview team: %v", err)
	}
	if viewerTeam.Totals.ToolCount != 0 {
		t.Fatalf("expected viewer manageable tool count=0, got %d", viewerTeam.Totals.ToolCount)
	}
	if _, err := svc.GetConsoleOverviewWithWorkspace(outsider, 7, teamWS.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected outsider ErrForbidden, got %v", err)
	}
}

func TestPublishAllowRemixContinuity(t *testing.T) {
	svc := newTestService(t)
	owner := &auth.Actor{ID: "rmx-pub-owner", Email: "rmx-pub@example.com", Name: "Creator"}
	if _, err := svc.EnsureUserProfile(owner, ""); err != nil {
		t.Fatalf("ensure profile: %v", err)
	}

	allowTrue := true
	toolV1, _, err := svc.Publish(PublishInput{
		Slug:       "remixable-starter",
		Name:       "Remixable Starter",
		Visibility: "public",
		AllowRemix: &allowTrue,
		SourceType: "html",
		HTMLBytes:  []byte("<!doctype html><html><body>v1</body></html>"),
		Activate:   true,
	}, owner)
	if err != nil {
		t.Fatalf("publish v1: %v", err)
	}
	if !toolV1.AllowRemix {
		t.Fatalf("expected v1 allow_remix=true")
	}

	// Publishing v2 without specifying AllowRemix must preserve allow_remix=true.
	toolV2, _, err := svc.Publish(PublishInput{
		Slug:       "remixable-starter",
		Name:       "Remixable Starter",
		Visibility: "public",
		SourceType: "html",
		HTMLBytes:  []byte("<!doctype html><html><body>v2</body></html>"),
		Activate:   true,
	}, owner)
	if err != nil {
		t.Fatalf("publish v2: %v", err)
	}
	if !toolV2.AllowRemix {
		t.Fatalf("expected v2 to preserve allow_remix=true")
	}
}

func TestWorkspaceQuotaIsolatesTeamFromPersonalQuota(t *testing.T) {
	svc := newTestService(t)
	svc.ConfigureQuotas(1, 5, false)

	member := &auth.Actor{ID: "u_ws_q_1", Email: "m1@example.com", Name: "Member1", Role: "user"}
	// Fill member's personal workspace quota (1/1).
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "personal-app-1",
		Name:       "Personal 1",
		Visibility: "private",
		HTMLBytes:  []byte("<html><body>p1</body></html>"),
		Activate:   true,
	}, member); err != nil {
		t.Fatalf("publish personal app 1: %v", err)
	}
	if _, _, err := svc.Publish(PublishInput{
		Slug:       "personal-app-2",
		Name:       "Personal 2",
		Visibility: "private",
		HTMLBytes:  []byte("<html><body>p2</body></html>"),
		Activate:   true,
	}, member); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("expected ErrQuotaExceeded in personal workspace at 1/1, got %v", err)
	}

	// Create a team workspace with max_tools=2 and verify member can publish 2 apps into the team workspace
	// even though their personal workspace is already full.
	teamWS, err := svc.CreateWorkspace(CreateWorkspaceInput{Slug: "team-quota-ws", Name: "Team Quota"}, member)
	if err != nil {
		t.Fatalf("create team workspace: %v", err)
	}
	maxTwo := 2
	updatedWS, err := svc.UpdateWorkspaceQuota(teamWS.ID, UpdateWorkspaceQuotaInput{MaxTools: &maxTwo})
	if err != nil || updatedWS.MaxTools != 2 {
		t.Fatalf("UpdateWorkspaceQuota: ws=%+v err=%v", updatedWS, err)
	}
	for i, slug := range []string{"team-q-app-1", "team-q-app-2"} {
		toolDTO, _, err := svc.Publish(PublishInput{
			Slug:        slug,
			Name:        slug,
			Visibility:  "private",
			WorkspaceID: teamWS.ID,
			HTMLBytes:   []byte("<html><body>team</body></html>"),
			Activate:    true,
		}, member)
		if err != nil {
			t.Fatalf("publish team app #%d (%s): %v", i+1, slug, err)
		}
		if toolDTO.CreatedBy != member.ID || toolDTO.WorkspaceID != teamWS.ID {
			t.Fatalf("expected created_by=%s workspace_id=%s, got %+v", member.ID, teamWS.ID, toolDTO)
		}
	}
	if _, _, err := svc.Publish(PublishInput{
		Slug:        "team-q-app-3",
		Name:        "Team App 3",
		Visibility:  "private",
		WorkspaceID: teamWS.ID,
		HTMLBytes:   []byte("<html><body>team3</body></html>"),
		Activate:    true,
	}, member); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("expected ErrQuotaExceeded at 2/2 in team workspace, got %v", err)
	}
}
