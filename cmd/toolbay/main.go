package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/Sivan757/toolbay/internal/api"
	"github.com/Sivan757/toolbay/internal/auth"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/events"
	"github.com/Sivan757/toolbay/internal/functions"
	"github.com/Sivan757/toolbay/internal/jobs"
	"github.com/Sivan757/toolbay/internal/mcp"
	"github.com/Sivan757/toolbay/internal/notify"
	"github.com/Sivan757/toolbay/internal/oauth"
	"github.com/Sivan757/toolbay/internal/sandboxjs"
	"github.com/Sivan757/toolbay/internal/schema"
	"github.com/Sivan757/toolbay/internal/seed"
	"github.com/Sivan757/toolbay/internal/service"
	"github.com/Sivan757/toolbay/internal/token"
	"github.com/Sivan757/toolbay/internal/urlresolver"
	"github.com/Sivan757/toolbay/internal/webui"
	"github.com/Sivan757/toolbay/internal/workflows"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	// Default to running PocketBase `serve` on configured ports & data dir when invoked directly.
	if len(os.Args) == 1 {
		os.Args = []string{
			os.Args[0],
			"serve",
			fmt.Sprintf("--http=0.0.0.0:%d", cfg.Port),
			fmt.Sprintf("--dir=%s", cfg.DataDir),
		}
	}

	app := pocketbase.NewWithConfig(pocketbase.Config{
		DefaultDataDir: cfg.DataDir,
		DBConnect:      schema.DBConnect,
	})
	app.RootCmd.Version = config.AppVersion

	casStore, err := cas.New(filepath.Join(cfg.DataDir, "cas"))
	if err != nil {
		log.Fatalf("failed to initialize CAS store: %v", err)
	}

	urlResolver := urlresolver.NewFromConfig(cfg, fmt.Sprintf("http://127.0.0.1:%d", cfg.SandboxPort))
	svc := service.NewWithOptions(app, casStore, service.OptionsFromConfig(cfg, urlResolver))
	authProvider := auth.NewProvider(app, cfg.AuthPBURL)
	signer := token.NewSigner(cfg.Secret)
	authProvider.SetSessionSigner(signer)

	var (
		sandboxSrv *http.Server
		notifySvc  *notify.Service
		jobsSvc    *jobs.Service
		fnSvc      *functions.Service
		wfSvc      *workflows.Service
	)

	app.OnBootstrap().BindFunc(func(e *core.BootstrapEvent) error {
		if err := e.Next(); err != nil {
			return err
		}
		if err := schema.EnsureSchema(app, cfg); err != nil {
			return fmt.Errorf("ensure schema: %w", err)
		}
		if err := svc.BootstrapWorkspaces(); err != nil {
			return fmt.Errorf("backfill workspaces: %w", err)
		}
		if err := svc.BootstrapOIDCProviders(cfg); err != nil {
			return fmt.Errorf("bootstrap oidc providers: %w", err)
		}
		if cfg.SeedDemos {
			if err := seed.EnsureDemos(svc); err != nil {
				return fmt.Errorf("seed demos: %w", err)
			}
		}
		return nil
	})

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		// Prewarm shared QuickJS Wasm compilation cache asynchronously to eliminate first-request latency spike.
		go func() {
			prewarmCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := sandboxjs.Prewarm(prewarmCtx); err != nil {
				log.Printf("ToolBay sandboxjs prewarm warning: %v", err)
			}
		}()

		sharedSandboxEngine := sandboxjs.NewEngine()
		notifySvc = notify.NewService(app, notify.ServiceOptions{
			Secret:               cfg.Secret,
			AllowPrivateWebhooks: cfg.AllowPrivateWebhooks,
			TickInterval:         notify.ClampTickSeconds(cfg.NotifyTickSeconds),
			Access:               svc,
			PrivateHostProvider: func(scope, workspaceID string) []string {
				if scope == "platform" {
					return svc.GetJobsPrivateHostAllowlist()
				}
				return svc.ResolveEffectivePrivateHosts(workspaceID)
			},
			ToolURLBuilder: urlResolver.ToolURL,
		})
		jobsSvc = jobs.NewService(app, jobs.ServiceOptions{
			Secret:                                cfg.Secret,
			Enabled:                               cfg.JobsEnabled,
			RuntimeProfile:                        cfg.RuntimeProfile,
			MinIntervalMinutes:                    cfg.JobsMinIntervalMinutes,
			MaxConcurrent:                         cfg.JobsMaxConcurrent,
			MaxMemoryMB:                           cfg.JobsMaxMemoryMB,
			MaxTimeoutSeconds:                     cfg.JobsMaxTimeoutSeconds,
			MaxPerTool:                            cfg.JobsMaxPerTool,
			TickInterval:                          time.Duration(cfg.JobsTickSeconds) * time.Second,
			PrivateHostAllowlistProvider:          svc.GetJobsPrivateHostAllowlist,
			WorkspacePrivateHostAllowlistProvider: svc.ResolveEffectivePrivateHosts,
			Engine:                                sharedSandboxEngine,
			Access:                                svc,
			Data:                                  svc,
			EventEmitter:                          svc.PublishDomainEvent,
		})
		fnSvc = functions.NewService(app, functions.ServiceOptions{
			Secret:                   cfg.Secret,
			Enabled:                  cfg.FnEnabled,
			RuntimeProfile:           cfg.RuntimeProfile,
			MaxConcurrent:            cfg.FnMaxConcurrent,
			MaxMemoryMB:              cfg.FnMaxMemoryMB,
			MaxTimeoutSeconds:        cfg.FnMaxTimeoutSeconds,
			MaxPerTool:               cfg.FnMaxPerTool,
			StreamIdleTimeoutSeconds: cfg.StreamIdleTimeoutSeconds,
			StreamMaxDurationSeconds: cfg.StreamMaxDurationSeconds,
			Access:                   svc,
			Data:                     svc,
			Connections:              notifySvc,
			EventEmitter:             svc.PublishDomainEvent,
		})
		wfSvc = workflows.NewService(app, workflows.ServiceOptions{
			Secret:            cfg.Secret,
			Enabled:           cfg.WorkflowEnabled,
			RuntimeProfile:    cfg.RuntimeProfile,
			MaxPerTool:        cfg.WorkflowMaxPerTool,
			MaxConcurrent:     cfg.WorkflowMaxConcurrent,
			MaxTimeoutSeconds: cfg.FnMaxTimeoutSeconds,
			MaxMemoryMB:       cfg.FnMaxMemoryMB,
			Access:            svc,
			Data:              svc,
			Connections:       notifySvc,
			EventEmitter:      svc.PublishDomainEvent,
		})
		svc.SetScriptActionExecutor(fnSvc.ExecuteScriptAction)
		svc.EventBus().Subscribe(func(ev events.Event) {
			notifySvc.EmitEvent(ev.ToolID, ev.ToolSlug, ev.Name, ev.Data)
		})
		svc.SetToolDeleteHook(func(toolID string) {
			notifySvc.DeleteToolNotifications(toolID)
			jobsSvc.DeleteToolJobs(toolID)
			fnSvc.DeleteToolFunctions(toolID)
			wfSvc.DeleteToolWorkflows(toolID)
		})

		gzipHandler := apis.GzipWithConfig(apis.GzipConfig{MinLength: 512})
		se.Router.BindFunc(func(e *core.RequestEvent) error {
			p := e.Request.URL.Path
			if (strings.HasPrefix(p, "/api/toolbay/") || strings.HasPrefix(p, "/api/v2/")) &&
				!strings.HasSuffix(p, "/backup") &&
				!strings.HasSuffix(p, "/bundle") &&
				!strings.Contains(p, "/thumbnail") &&
				!strings.Contains(p, "/og-image") &&
				!strings.Contains(strings.ToLower(e.Request.Header.Get("Accept")), "text/event-stream") {
				return gzipHandler.Func(e)
			}
			return e.Next()
		})

		oauthStore := oauth.NewStore()
		api.RegisterManagementRoutesWithStore(se.Router, svc, authProvider, signer, cfg, oauthStore)
		api.RegisterNotificationRoutes(se.Router, notifySvc, authProvider, svc)
		api.RegisterJobsRoutes(se.Router, jobsSvc, authProvider, svc)
		api.RegisterFunctionsRoutes(se.Router, fnSvc, authProvider, svc)
		api.RegisterWorkflowsRoutes(se.Router, wfSvc, authProvider, svc)
		api.RegisterStudioSEORoutes(se.Router, svc, cfg)
		mcp.RegisterMCPRoutesWithOptions(se.Router, svc, authProvider, cfg, mcp.RouteOptions{
			NotifyService:         notifySvc,
			GatewayFunctionRunner: fnSvc.ExecuteGatewayFunction,
		})

		// Serve embedded ToolBay Studio SPA without shadowing PocketBase /_/ or API/MCP routes.
		staticHandler := apis.Static(webui.DistFS(), true)
		se.Router.GET("/{path...}", func(e *core.RequestEvent) error {
			p := e.Request.URL.Path
			if strings.HasPrefix(p, "/api/") {
				return e.NotFoundError("not found", nil)
			}
			if strings.HasPrefix(p, "/skill/") {
				return e.NotFoundError("not found", nil)
			}
			if strings.HasPrefix(p, "/_/") || p == "/_" || p == "/mcp" || strings.HasPrefix(p, "/mcp/") {
				return e.Next()
			}
			if strings.HasPrefix(p, "/assets/") {
				e.Response.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else if strings.HasSuffix(p, ".png") || strings.HasSuffix(p, ".webp") || strings.HasSuffix(p, ".ico") {
				e.Response.Header().Set("Cache-Control", "public, max-age=604800")
			} else if p == "/sw.js" {
				e.Response.Header().Set("Content-Type", "application/javascript; charset=utf-8")
				e.Response.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
				e.Response.Header().Set("Service-Worker-Allowed", "/")
			} else if p == "/manifest.webmanifest" {
				e.Response.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
				e.Response.Header().Set("Cache-Control", "public, max-age=3600")
			} else if p == "/" || p == "/index.html" || p == "/console" || strings.HasPrefix(p, "/console/") || strings.HasPrefix(p, "/apps/") || p == "/mcp-guide" {
				if raw, readErr := fs.ReadFile(webui.DistFS(), "index.html"); readErr == nil {
					rendered, renderedGz, etag := api.RenderStudioIndexHTMLWithPrecompressed(raw, svc, cfg, e.Request)
					e.Response.Header().Set("Content-Type", "text/html; charset=utf-8")
					e.Response.Header().Set("Cache-Control", "no-cache")
					e.Response.Header().Set("ETag", etag)
					e.Response.Header().Add("Vary", "Accept-Encoding")
					if api.MatchesETag(e.Request.Header.Get("If-None-Match"), etag) {
						e.Response.WriteHeader(http.StatusNotModified)
						return nil
					}
					if len(renderedGz) > 0 && strings.Contains(strings.ToLower(e.Request.Header.Get("Accept-Encoding")), "gzip") {
						e.Response.Header().Set("Content-Encoding", "gzip")
						e.Response.WriteHeader(http.StatusOK)
						if r := e.Request; r.Method != http.MethodHead {
							_, writeErr := e.Response.Write(renderedGz)
							return writeErr
						}
						return nil
					}
					e.Response.WriteHeader(http.StatusOK)
					if e.Request.Method != http.MethodHead {
						_, writeErr := e.Response.Write(rendered)
						return writeErr
					}
					return nil
				}
				e.Response.Header().Set("Cache-Control", "no-cache")
			}
			if api.ServePrecompressedStatic(webui.DistFS(), p, e.Response, e.Request) {
				return nil
			}
			return staticHandler(e)
		})

		sandboxAddr := fmt.Sprintf("0.0.0.0:%d", cfg.SandboxPort)
		wildcardArg := cfg.SandboxWildcardDomain
		if wildcardArg != "" && cfg.SandboxWildcardScheme != "" {
			wildcardArg = cfg.SandboxWildcardScheme + "://" + wildcardArg
		}
		sandboxSrv = api.NewSandboxServerWithOptions(sandboxAddr, svc, signer, api.SandboxOptions{
			WildcardDomain:   wildcardArg,
			StudioURL:        cfg.StudioURL,
			CustomDomains:    cfg.CustomDomains,
			GitHubToken:      cfg.GitHubToken,
			AuthProvider:     authProvider,
			FunctionsService: fnSvc,
			OAuthStore:       oauthStore,
		})
		go func() {
			log.Printf("ToolBay Sandbox listening on http://%s", sandboxAddr)
			if err := sandboxSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("ToolBay Sandbox server error: %v", err)
			}
		}()

		svc.StartBackgroundWorkers(context.Background())
		if notifySvc != nil {
			notifySvc.Start(context.Background())
		}
		if jobsSvc != nil {
			jobsSvc.Start(context.Background())
		}
		if fnSvc != nil {
			fnSvc.Start(context.Background())
		}
		if wfSvc != nil {
			wfSvc.Start(context.Background())
		}

		return se.Next()
	})

	app.OnTerminate().BindFunc(func(te *core.TerminateEvent) error {
		if wfSvc != nil {
			wfSvc.Stop()
		}
		if fnSvc != nil {
			fnSvc.Stop()
		}
		if jobsSvc != nil {
			jobsSvc.Stop()
		}
		if notifySvc != nil {
			notifySvc.Stop()
		}
		svc.StopBackgroundWorkers()
		if sandboxSrv != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = sandboxSrv.Shutdown(ctx)
		}
		return te.Next()
	})

	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}
