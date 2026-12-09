# Product Roadmap

This roadmap outlines the past foundation, current **v0.4.0 (OSS v1.0 Ready)** baseline, and upcoming milestones for **兔贝 ToolBay**. Priorities may adjust based on community feedback.

## `v0.4.0` — OSS v1.0 Ready *(Current)*

Focused on single-node reliability, operational self-sufficiency, and turnkey open-source distribution:

- **Single-Node Performance & Reliability**:
  - Batched analytics flush to reduce SQLite write amplification under concurrent sandbox traffic.
  - Safe CAS orphan garbage collection (`cas/` unreferenced blob cleanup).
  - Consistent online SQLite hot backups via `VACUUM INTO`.
- **Operations CLI & Admin Web UI**:
  - `toolbay admin status`, `toolbay admin gc`, and `toolbay admin backup` subcommands.
  - Studio Admin Panel **系统存储与维护** (System Storage & Maintenance) dashboard.
- **Official Distribution & CI/CD**:
  - Multi-arch official container image (`ghcr.io/sivan757/toolbay:latest`).
  - Root [`docker-compose.yml`](docker-compose.yml) and [`Makefile`](Makefile) developer workflows.
  - Automated CI testing and release pipelines.
- **Bilingual OSS Documentation**:
  - Flagship English & Chinese READMEs ([`README.md`](README.md), [`README_zh.md`](README_zh.md)), [`CONTRIBUTING.md`](CONTRIBUTING.md), [`SECURITY.md`](SECURITY.md), [`ROADMAP.md`](ROADMAP.md), and [`CHANGELOG.md`](CHANGELOG.md).

---

## `v0.5.0` / `v1.1` — Enterprise & Team Intranet Sharing

Designed for teams and organizations running ToolBay across shared internal networks:

- **Enterprise Authentication**: OIDC / SSO / LDAP integration alongside built-in local and shared PocketBase accounts.
- **Workspaces & Template Registry**: Team/workspace-scoped permissions, shared base-template publishing, and one-click pulling/cloning workflows across teams.
- **Storage & Database Flexibility**: Optional per-app SQLite database isolation or PostgreSQL adapter for high-concurrency deployments.
- **Governance & Compliance**: Structured audit logging for management/data mutations and configurable per-workspace quota enforcement.

---

## `v1.2+` — Extensibility & Multi-Node Scale

- **Plugins & Webhooks**: Lifecycle webhooks (publish, rollback, feedback, sunset) and custom extension hooks.
- **Scheduled Edge / Workers**: Lightweight cron triggers and server-side sandboxed worker actions for hosted micro-apps.
- **Multi-Node Storage Backends**: S3-compatible object storage adapter for CAS blobs to support horizontal scaling.

---

Have a feature request or architecture suggestion? Check [`CONTRIBUTING.md`](CONTRIBUTING.md) or open a discussion/issue on GitHub.
