# Security Policy

Security is a core design pillar of **兔贝 ToolBay**, especially because the platform hosts user-supplied and AI-generated HTML/JS bundles.

## Security Architecture Overview

1. **Dual-Origin Sandbox Isolation**
   - The Studio Control Plane, user accounts, and management APIs run on `TOOLBAY_PORT` (default `:6080`).
   - Hosted micro-apps and runtime data endpoints (`/_data/{slug}/*`) run on a separate origin (`TOOLBAY_SANDBOX_PORT`, default `:6081`) with cookieless execution, preventing hosted XSS from reading Studio sessions.
   - For stricter browser isolation in production, configure `TOOLBAY_SANDBOX_WILDCARD_DOMAIN` so every app runs on its own origin (`https://{slug}.app.<domain>/`).

2. **Strict Content Security Policy (CSP) & Static Bundle Scanning**
   - Uploaded HTML and ZIP bundles are scanned by [`internal/scanner/scanner.go`](internal/scanner/scanner.go) for external HTTP(S) URLs and risky patterns (`password_input`, `external_form_action`, `cookie_access`, `top_navigation`, `dynamic_eval`).
   - ZIP ingestion blocks Zip-Slip path traversal and enforces bundle size/file-count caps (`10 MiB` HTML, `20 MiB` / `200` files ZIP).
   - The sandbox serves strict CSP headers (`connect-src 'self'`, `base-uri 'none'`, `object-src 'none'`) by default to prevent data exfiltration from intranets. External CDN loading is opt-in per tool.

3. **Content-Addressed Storage (CAS) Integrity**
   - Every static asset is stored and verified by its SHA-256 digest in `cas/`, eliminating mutable file tampering across immutable versions.

4. **Scoped Runtime Tokens & Access Controls**
   - Hosted apps receive an HMAC-SHA256 signed `X-ToolBay-Token` scoped strictly to their own `{slug}`, preventing cross-tool reads or writes on `/_data/{slug}/*`.
   - Management routes enforce ownership checks (`can_manage`) and admin guards; public tools support `private` link-only visibility, `4–32` character passcodes, and read-only mode (`data_readonly` / `archived` / `sunsetting`).
   - Registration and sandbox write endpoints are protected by IP rate limits and Cloudflare Turnstile (with an automatic built-in Proof-of-Work challenge fallback).

5. **Non-Sensitive Data Guidance**
   - ToolBay is built for lightweight tools, internal utilities, and rapid prototyping. **Do not store sensitive credentials, government IDs, payment secrets, or regulated PII inside hosted micro-apps or their KV/table storage.**
   - Always set a strong `TOOLBAY_ADMIN_PASSWORD` and keep `TOOLBAY_SECRET` private in production deployments.

## Supported Versions

| Version | Supported |
| :--- | :--- |
| `0.4.x` | Yes |
| `< 0.4.0` | No (please upgrade to `0.4.x`) |

## Reporting a Vulnerability

Please **do not** disclose security vulnerabilities in public GitHub Issues or pull requests.

To report a security issue responsibly:

1. Open a private **GitHub Security Advisory** via:
   `https://github.com/Sivan757/toolbay/security/advisories/new`
2. Include a clear description of the vulnerability, affected component/version, reproduction steps or proof-of-concept, and any suggested remediation.

We will acknowledge receipt, investigate the issue, and coordinate a fix and release advisory before public disclosure.
