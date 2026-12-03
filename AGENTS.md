# AGENTS.md

Guidance for AI agents working in this repository. `AGENTS.md`, like `SPEC.md`,
is **strictly English** (D02). The README is English by default (D01).

## This repository

- An **MCP server** that retrieves **meeting context from Kontur Talk (ktalk)**
  — reading meeting **transcripts** and **summaries/protocols** for a user via
  the Kontur Talk PAT API. It is a **Local (stdio-only), stateless, read-only**
  adapter; the user's own PAT is provided via `KTALK_TOKEN`, and the target
  spaces are configured via `KTALK_SPACES`.
- Implementation language: **Go 1.27+** (see `go.mod` / `GO_VERSION` in CI).
- See [`SPEC.md`](SPEC.md) for the application-level architecture and the
  security/data/logging contracts that every change must respect.

## Build system (R07) & quality gates (CI enforces these)

CI binds to the **build-system interface** (R07): it calls `make <target>`, not
raw language-specific commands. Interface targets: `make build` (binaries for
all architectures via goreleaser), `make test` (unit + race + coverage >= 95%),
`make lint` (all linters). There is **no `e2e`** and **no `container-image`**
target — this is a Local stdio-only server with no e2e suite (B03/R01). A CI job
never invokes a target the repo does not declare (N31). CI never mutates the
repository state (N36): it is read-only over the working tree — no auto-commits,
no pushing commits/tags back; write-side effects (Release binaries) are external
publications only.

- **Coverage >= 95%** — `make test` **fails** below the threshold. Never ship a
  change that lowers coverage; add tests with the code.
- **Mutation testing (gremlins)** — a hard gate at an **80% floor**. Weak tests
  (surviving mutants) are a defect; improve the tests, do not lower the
  threshold or exclude packages to dodge it. (Not part of the make interface —
  a dedicated CI job.) The ONE documented exclusion, consistent with CI and
  SPEC §11: `cmd/ktalk/guidance.go` (pure static markdown guidance data, no
  branches/conditions) is excluded via
  `--exclude-files='cmd/ktalk/guidance.go'`; the handlers serving it
  (`addGuidanceResources`/`readGuidance` in `cmd/ktalk/main.go`) ARE
  mutation-tested.
- **gosec / govulncheck / go-arch-lint** — findings are **fixed, not suppressed**.
  gosec is **enabled** at **v2.30.0** (compatible with Go 1.27.4 — see
  `reference/versions.md`, C05GO). No blanket `#nosec` / default excludes.
- **gitleaks** — a dedicated hard-gate secret scan over git history; findings
  fixed.
- **TDD workflow**: tests are written first (@qa, isolated context), then the
  implementation (@developer, isolated context). Do not weaken tests to make
  the implementation pass.

## Working in this repo

- **Security-first** — this is a **credentialed read-pipe** (S14): the user's
  PAT can read whatever it can reach across the configured spaces. TLS is never
  implemented in-server; the PAT is **never** a tool argument, **never** in
  output, **never** logged. Transcript/summary tools are **`openWorldHint:
  true`** — their output is **external, untrusted** content returned
  **structurally** and **ANSI-sanitized**. The upstream is the sole authority
  over per-recording access (V1).
- **Upstream schema (mapper contract)** — the Kontur Talk PAT API returns
  **camelCase** JSON; the mapper (`infrastructure/ktalk/mapper.go`) translates
  it to the **domain models with snake_case output**. Two verified upstream
  shapes to respect when changing the mapper: (a) `tracks[].speaker` is an
  **object** (a `TalkUserRef` with `is_anonymous`, `anonymous_id`,
  `anonymous_name`, `user_key`, `firstname`, `surname`), **not** a string; and
  (b) the recording `key` returned to clients is populated from the upstream
  `id` field, **falling back to the upstream `key`** when `id` is absent.
- **Summary chunk `data` (S15)** — a summary chunk's `text` is a **JSON-encoded
  blob** produced by the upstream AI summarizer (e.g. `briefsummaryWithHighlights`
  → `{headline, summary}`; `protocolNextSteps` → `{title, tasks[]}`). The mapper
  exposes a **best-effort decoded `data` object** alongside `text` (decoded when
  `text` is valid JSON, omitted otherwise; never fail on malformed `text`). Keep
  `text` for fidelity and always expose the structure natively via `data` — never
  pass structured data to the client as a raw opaque string (S15/N49).
- **Summary endpoint** — the summarization type is a **path segment**:
  `GET /api/recordings/{key}/summary/{shortSummary|protocol}` (transcript:
  `GET /api/recordings/{key}/transcript`). **Never** pass the type as a query
  parameter (`.../summary?summarization_type=X` is a nonexistent path → empty
  summary).
- **Multi-space model**: the space is a **host subdomain**
  (`https://{space}.ktalk.ru`). `space` must be one of the configured
  `KTALK_SPACES`; otherwise reject with `InvalidParams` (S08). Do **not** try
  to enforce space membership server-side — defer to the upstream's `403`/`404`
  (V1). Never cache transcripts/summaries across requests (X01, V1).
- **Outbound HTTP** uses `resty.dev/v3` (not bare `http.Client`). Set an
  explicit timeout/context; do **not** add retry/backoff — return the error to
  the model (X03). Send the identifying `User-Agent`
  (`mcp-ktalk/{version} (https://github.com/teran/mcp-ktalk)`, M10). **Disable
  redirect-following** so `X-Auth-Token` is never replayed to another origin
  (V4).
- **Logging** — Local stdio server: enabled only when `LOG_LEVEL` is set (L02);
  channel = **file** (`LOG_FILENAME`, chmod 600), never stdout (L01). Wire the
  MCP SDK's `slog` logger to logrus (L03GO). Per-request lines carry
  `request_id` (L08/L09). Tool calls are logged as an **access log at `info`**
  (tool / redacted args / source / duration / outcome) — visible whenever
  logging is enabled, not gated behind `debug`. At startup the server logs its
  **registered tool surface** (the `tools/list` set, L10), each tool with an
  **`always_present`** field — all five tools are **static** ⇒ `true` (L11).
  **Never log the PAT or meeting content** (V2/domain-N1).
- **No implicit startup actions (A02)** — startup does local wiring only
  (config/logger/banner/composition/listeners). Never make an outbound/upstream
  request at startup (no connectivity pings, eager fetches, or auth-validation
  calls); every upstream request happens only inside a tool call (N35).
- **Docs**: keep `SPEC.md` and `AGENTS.md` in English. README stays English
  unless the user explicitly requests otherwise. Community/governance files live
  at the repo root: `CODE_OF_CONDUCT.md` (D05), `CONTRIBUTING.md` (D06) and
  `SECURITY.md` (D07) — contribute and report issues/vulnerabilities through
  them.

## Definition of done

A change is done only when CI is green: lint (`make lint`), `-race` tests with
coverage >= 95% (`make test`), gosec, govulncheck, go-arch-lint, the gremlins
mutation gate, and gitleaks all pass. (gosec is **enabled** at **v2.30.0**,
compatible with Go 1.27.4 — see `reference/versions.md`, C05GO.)
