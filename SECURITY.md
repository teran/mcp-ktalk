# Security Policy

This MCP server is developed and tested largely by AI agents with minimal human
review, so security is enforced automatically by CI (lint, coverage, mutation,
gosec, govulncheck, gitleaks). The security baseline is described in `SPEC.md`
(S01–S14) — the single source of truth for the security contracts this
repository must honour.

> **Domain note:** this server is a **credentialed read-pipe** for meeting
> content (transcripts/summaries) via the user's own Kontur Talk PAT. It is a
> **Local (stdio-only), stateless, read-only** adapter. Treat meeting content
> and the PAT as sensitive; they are **never** logged or persisted. See the
> domain security audit (S14) in `SPEC.md`.

## Reporting a Vulnerability

Please **do not** open a public issue for a security vulnerability.

Report vulnerabilities privately to the maintainers at
<EMAIL — replace with the maintainers' contact address>.

Please include:

- the affected version(s) and how you detected the issue;
- a minimal, reproducible description of the vulnerability;
- the potential impact and, if known, a suggested fix;
- the `KTALK_SPACES` / configuration context in which it occurs (if relevant).

## What happens next

1. The maintainers acknowledge the report within <N — e.g. 5> business days.
2. The issue is triaged: severity, affected versions, and a fix plan.
3. A fix is developed **test-first** and lands through the normal CI gates.
4. Once a fix is available, the vulnerability is disclosed and (if appropriate)
   a `v*` release is published.

We ask that you **do not** disclose the vulnerability publicly until a fix has
been released or the maintainers explicitly agree otherwise (responsible
disclosure).

## Supported Versions

| Version | Supported          |
|---------|--------------------|
| <latest — e.g. 0.x> | ✅ |

Only the latest release line is supported. Older versions are not patched;
upgrade to a supported version.

## Security Baseline

- **TLS** is never implemented inside the server; upstream calls use HTTPS with
  verification on and redirect-following disabled (the `X-Auth-Token` is never
  replayed to another origin).
- **Secrets** (the PAT) are never leaked into tool output or logs
  (annotation-based redaction, `secret:true`).
- **Meeting content** (transcripts/summaries) is **never logged or persisted**;
  it is returned as untrusted, ANSI-sanitized structured output.
- **Filesystem** access: none — this is a stateless adapter; `ALLOW_DIRS` is
  not applicable.
- **Open-world tools** (`ktalk_get_transcript`, `ktalk_get_summary`,
  `ktalk_get_meeting_context`) treat their output as untrusted data and are
  isolated from secrets.
- **Multi-space**: `space` must be a configured `KTALK_SPACES` subdomain;
  the upstream is the sole authority over per-recording access.
- **Destructive tools**: none at this stage; any future mutating/delete tool
  requires human confirmation (HITL, S12).

See `SPEC.md` for the full domain-specific security audit (S14).
