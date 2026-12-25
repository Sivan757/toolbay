package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/router"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/service"
)

func activeRuntimeProfile(cfg *config.Config) string {
	if cfg == nil {
		return config.RuntimeProfileStrict
	}
	return config.ParseRuntimeProfile(cfg.RuntimeProfile)
}

func registerManagementAdminRoutes(
	adminGroup *router.RouterGroup[*core.RequestEvent],
	svc *service.Service,
	antiSpam *AntiSpam,
	cfg *config.Config,
) {
	adminGroup.GET("/settings", func(e *core.RequestEvent) error {
		settings := svc.GetRuntimeSettings()
		privHosts := settings.JobsPrivateHostAllowlist
		if privHosts == nil {
			privHosts = []string{}
		}
		return e.JSON(http.StatusOK, map[string]any{
			"runtime_profile":                activeRuntimeProfile(cfg),
			"require_invite":                 settings.RequireInvite,
			"default_max_tools":              settings.DefaultMaxTools,
			"default_max_versions":           settings.DefaultMaxVersions,
			"jobs_private_host_allowlist":    privHosts,
			"platform_private_host_allowlist": privHosts,
			"turnstile_enabled":              antiSpam.TurnstileEnabled(),
			"turnstile_site_key":             antiSpam.TurnstileSiteKey(),
		})
	})

	adminGroup.PATCH("/settings", func(e *core.RequestEvent) error {
		var in service.UpdateRuntimeSettingsInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 16*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		settings, err := svc.UpdateRuntimeSettings(in)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		privHosts := settings.JobsPrivateHostAllowlist
		if privHosts == nil {
			privHosts = []string{}
		}
		return e.JSON(http.StatusOK, map[string]any{
			"runtime_profile":                activeRuntimeProfile(cfg),
			"require_invite":                 settings.RequireInvite,
			"default_max_tools":              settings.DefaultMaxTools,
			"default_max_versions":           settings.DefaultMaxVersions,
			"jobs_private_host_allowlist":    privHosts,
			"platform_private_host_allowlist": privHosts,
			"turnstile_enabled":              antiSpam.TurnstileEnabled(),
			"turnstile_site_key":             antiSpam.TurnstileSiteKey(),
		})
	})

	adminGroup.GET("/invites", func(e *core.RequestEvent) error {
		items, err := svc.ListInviteCodes()
		if err != nil {
			return e.InternalServerError("failed to list invite codes", err)
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	adminGroup.POST("/invites", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		var in service.CreateInviteCodeInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 32*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		item, err := svc.CreateInviteCode(in, actor.ID)
		if err != nil {
			return e.BadRequestError(err.Error(), err)
		}
		return e.JSON(http.StatusCreated, map[string]any{"item": item})
	})

	adminGroup.PATCH("/invites/{id}", func(e *core.RequestEvent) error {
		id := e.Request.PathValue("id")
		var in service.UpdateInviteCodeInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 32*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		item, err := svc.UpdateInviteCode(id, in)
		if err != nil {
			return handleServiceError(e, err, "invite code not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"item": item})
	})

	adminGroup.DELETE("/invites/{id}", func(e *core.RequestEvent) error {
		id := e.Request.PathValue("id")
		if err := svc.DeleteInviteCode(id); err != nil {
			return handleServiceError(e, err, "invite code not found")
		}
		return e.JSON(http.StatusOK, map[string]bool{"deleted": true})
	})

	adminGroup.GET("/users", func(e *core.RequestEvent) error {
		items, err := svc.ListUserProfiles()
		if err != nil {
			return e.InternalServerError("failed to list user profiles", err)
		}
		return e.JSON(http.StatusOK, map[string]any{"items": items})
	})

	adminGroup.PATCH("/users/{userId}", func(e *core.RequestEvent) error {
		userID := e.Request.PathValue("userId")
		var in service.UpdateUserProfileQuotaInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 16*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		item, err := svc.UpdateUserProfileQuota(userID, in)
		if err != nil {
			return handleServiceError(e, err, "user profile not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"item": item})
	})

	adminGroup.PATCH("/workspaces/{id}/quota", func(e *core.RequestEvent) error {
		wsRef := e.Request.PathValue("id")
		var in service.UpdateWorkspaceQuotaInput
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 16*1024)).Decode(&in); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		ws, err := svc.UpdateWorkspaceQuota(wsRef, in)
		if err != nil {
			return handleServiceError(e, err, "workspace not found")
		}
		return e.JSON(http.StatusOK, map[string]any{"workspace": ws})
	})

	adminGroup.PATCH("/workspaces/{id}/private-hosts", func(e *core.RequestEvent) error {
		actor := ActorFromEvent(e)
		wsRef := e.Request.PathValue("id")
		var body struct {
			PrivateHosts []string `json:"private_hosts"`
		}
		if err := json.NewDecoder(io.LimitReader(e.Request.Body, 32*1024)).Decode(&body); err != nil {
			return e.BadRequestError("invalid JSON payload", err)
		}
		dto, err := svc.SetWorkspacePrivateHosts(wsRef, body.PrivateHosts, actor)
		if err != nil {
			return handleServiceError(e, err, "workspace not found")
		}
		return e.JSON(http.StatusOK, dto)
	})

	adminGroup.GET("/runtime-stats", func(e *core.RequestEvent) error {
		hours := 24
		if raw := strings.TrimSpace(e.Request.URL.Query().Get("hours")); raw != "" {
			if parsed, err := strconv.Atoi(raw); err == nil {
				hours = parsed
			}
		}
		stats, err := svc.GetAdminRuntimeStats(hours, activeRuntimeProfile(cfg))
		if err != nil {
			return e.InternalServerError("failed to collect runtime telemetry", err)
		}
		return e.JSON(http.StatusOK, stats)
	})

	adminGroup.GET("/system", func(e *core.RequestEvent) error {
		stats, err := svc.GetSystemHealthStats()
		if err != nil {
			return e.InternalServerError("failed to collect system health stats", err)
		}
		return e.JSON(http.StatusOK, stats)
	})

	adminGroup.POST("/gc", func(e *core.RequestEvent) error {
		minAge := 15 * time.Minute
		if q := strings.TrimSpace(e.Request.URL.Query().Get("min_age_minutes")); q != "" {
			mins, err := strconv.Atoi(q)
			if err != nil || mins < 0 {
				return e.BadRequestError("invalid min_age_minutes query parameter", err)
			}
			minAge = time.Duration(mins) * time.Minute
		} else if e.Request.Body != nil {
			rawBody, readErr := io.ReadAll(io.LimitReader(e.Request.Body, 4096))
			if readErr == nil && len(strings.TrimSpace(string(rawBody))) > 0 {
				var body struct {
					MinAgeMinutes *int `json:"min_age_minutes"`
				}
				if err := json.Unmarshal(rawBody, &body); err != nil {
					return e.BadRequestError("invalid JSON payload", err)
				}
				if body.MinAgeMinutes != nil {
					if *body.MinAgeMinutes < 0 {
						return e.BadRequestError("min_age_minutes must be >= 0", nil)
					}
					minAge = time.Duration(*body.MinAgeMinutes) * time.Minute
				}
			}
		}

		res, err := svc.RunCASGC(minAge)
		if err != nil {
			return e.InternalServerError("failed to run CAS garbage collection", err)
		}
		return e.JSON(http.StatusOK, res)
	})

	adminGroup.GET("/backup", func(e *core.RequestEvent) error {
		tmpDir, err := os.MkdirTemp("", "toolbay-backup-*")
		if err != nil {
			return e.InternalServerError("failed to allocate backup workspace", err)
		}
		defer os.RemoveAll(tmpDir)

		filename := fmt.Sprintf("toolbay-backup-%s.db", time.Now().UTC().Format("20060102-150405"))
		snapPath := filepath.Join(tmpDir, filename)
		if err := svc.CreateDBBackupSnapshot(snapPath); err != nil {
			return e.InternalServerError("failed to create database backup", err)
		}

		f, err := os.Open(snapPath)
		if err != nil {
			return e.InternalServerError("failed to open database backup", err)
		}
		defer f.Close()

		if info, statErr := f.Stat(); statErr == nil {
			e.Response.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
		}
		e.Response.Header().Set("Content-Type", "application/octet-stream")
		e.Response.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		e.Response.Header().Set("Cache-Control", "no-store")
		e.Response.WriteHeader(http.StatusOK)
		_, err = io.Copy(e.Response, f)
		return err
	})
}
