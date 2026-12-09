# Changelog

All notable changes to **兔贝 ToolBay** are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.4.1] - 2026-12-09

### Added
- **Full-Stack SEO & Public Discovery**:
  - Added per-tool `allow_index` toggle across REST API, Studio Web UI, CLI (`--allow-index true|false`), and `SKILL.md` (with zero-migration `seo_noindex` storage).
  - Automatic sandbox runtime injection for missing `<meta name="description">`, prioritized `<link rel="canonical">`, Open Graph / Twitter Card metadata, and `WebApplication` / `SoftwareApplication` JSON-LD.
  - Strict `X-Robots-Tag: noindex, nofollow` and `<meta name="robots">` isolation on private, passcode-protected, preview, historical (`/v/<n>/`), sunsetting, offline (`410`), and `allow_index=false` pages.
  - Pure-Go `1200×630` dynamic Open Graph card renderer (`/_sdk/og/{slug}.png`, `/_sdk/og/default.png`, `/og-default.png`, plus UTF-8 `/_sdk/og/{slug}.svg`) with `404` privacy guard for non-indexable tools.
  - Studio `/robots.txt`, dynamic `/sitemap.xml`, server-rendered category hub `/explore` & `/explore/{category}`, and `<noscript>` + JSON-LD SSR injection for `/`.
- **CLI Release**: Bumped `toolbay-cli` to `v0.4.1` with `--allow-index` support on `deploy` and `share`.

## [0.4.0] - OSS v1.0 Ready

### Added
- **Single-Node Maintenance & Hot Backup**:
  - Batched analytics flushing to reduce SQLite write contention on high-traffic sandboxes.
  - CAS orphan garbage collection to reclaim disk space from pruned or deleted micro-app versions.
  - Consistent online SQLite hot backup powered by `VACUUM INTO`.
  - Admin CLI commands (`toolbay admin status`, `toolbay admin gc`, `toolbay admin backup`) and Studio Admin Web UI **系统存储与维护** panel.
- **Official Container & Developer Tooling**:
  - Official multi-arch Docker image published to `ghcr.io/sivan757/toolbay:latest`.
  - Root `docker-compose.yml` and `Makefile` for standardized self-hosting and source builds.
  - GitHub Actions CI/CD workflows for automated tests, builds, and container releases.
- **Open-Source Documentation Suite**:
  - Rewrote [`README.md`](README.md) and added [`README_zh.md`](README_zh.md) with architecture Mermaid diagram, `TOOLBAY_*` configuration reference, quick-start guides, and maintenance instructions.
  - Added [`CONTRIBUTING.md`](CONTRIBUTING.md), [`SECURITY.md`](SECURITY.md), [`ROADMAP.md`](ROADMAP.md), and [`CHANGELOG.md`](CHANGELOG.md).

### Changed
- Aligned `toolbay-cli` and embedded Agent Skill distribution to `v0.4.0`.

## [0.3.0] - Graceful Sunset, Opt-In Remix & Rebrand

### Added
- **Graceful Sunset Lifecycle**: Added `active`, `archived`, `sunsetting` (1–30 day grace period), and `offline` (`410 Gone`) states with Shadow DOM notice banners, `GET /_data/{slug}/backup` full JSON export, and `409` delete protection (`requires_sunset: true`) with explicit `--force` override.
- **Opt-In Remixing**: Added `allow_remix` flag (default `false`) and `toolbay remix` cloning workflow.
- **Custom Domain Routing**: Added `TOOLBAY_CUSTOM_DOMAINS` (`host=slug`) mapping exposed via `/api/toolbay/public/config` and honored by Studio & CLI.
- **Official Single-Word Micro-Apps**: Added `home`, `lab`, `terms`, and `privacy` seeded micro-apps plus mandatory registration disclaimer/terms acceptance.
- **Brand & UX Polish**: Rebranded to **兔贝 ToolBay** with sculpted studio logo assets, automatic sandbox favicon fallback (`/_sdk/favicon.png`, `/favicon.ico`), and collapsible floating feedback pill.

## [0.2.0] - Multi-User Auth, CLI + OAuth2, Analytics & Security Hardening

### Added
- **Multi-User & Ownership Isolation**: Self-registration and per-owner tool/data/token isolation backed by built-in PocketBase `users` or optional shared `TOOLBAY_AUTH_PB_URL`.
- **Wildcard Subdomain Sandbox**: Added `TOOLBAY_SANDBOX_WILDCARD_DOMAIN` for per-app origin isolation (`https://{slug}.<domain>/`) and immutable asset caching.
- **CLI & Agent Skill**: Published zero-dependency `toolbay-cli` with OAuth2 PKCE + headless `--device` login, `toolbay skill install`, and canonical [`skills/toolbay/SKILL.md`](skills/toolbay/SKILL.md).
- **Sharing & Analytics**: Added `4–32` char passcode protection, `data_readonly` mode, built-in PV/UV analytics, `ToolBay.track(event)`, and versioned `ToolBay.feedback()` workflows.
- **Anti-Spam & Quotas**: Added Cloudflare Turnstile with built-in HMAC PoW fallback, optional invite codes (`TOOLBAY_REQUIRE_INVITE`), per-user tool/version quotas, and Admin Panel management.

## [0.1.0] - Initial Release

### Added
- **Core Platform**: Single-binary Go server built on PocketBase (`v0.40.6`) and pure-Go SQLite (`CGO_ENABLED=0`).
- **Dual-Port Isolation**: Control Plane (`:6080`) with React Studio UI and Cookieless Sandbox Runtime (`:6081`).
- **CAS Immutable Storage**: SHA-256 content-addressed storage for HTML and ZIP bundles with instant version preview and rollback.
- **Zero-Backend Data SDK**: Auto-injected `window.ToolBay` SDK (`ToolBay.kv`, `ToolBay.table`) backed by tool-scoped HMAC tokens (`/_data/{slug}/*`) and Studio Data Hub.
- **Security & AI Integration**: Static security/external-URL scanner, strict CSP (`connect-src 'self'`), and Streamable HTTP JSON-RPC 2.0 MCP server (`/mcp`).
