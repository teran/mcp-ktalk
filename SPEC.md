# mcp-ktalk — SPEC

> **AI-Generated Content** — This specification, like the rest of this
> repository, has been produced with the assistance of an artificial
> intelligence. It should be reviewed by a human before being treated as
> authoritative for a production system.

**Status:** Implemented / CI-green. This document is the authoritative
application-level specification for the `mcp-ktalk` MCP server: what it does,
how it is built, how it is secured, and how it is operated. It is written
against the team's MCP-server criteria registry (`common.md` + `go.md`) and the
associated conformance checklist (`spec-conformance.md`). Criteria codes in
this document (e.g. `M02`, `S14`) resolve against that registry.

---

## 1. Overview

`mcp-ktalk` is a [Model Context Protocol](https://modelcontextprotocol.io)
server that lets a model-driven client retrieve **meeting context from Kontur
Talk (ktalk)** — Kontur's meeting/telephony product — by reading meeting
**transcripts** (расшифровка) and **summaries / protocols** (итоги / протокол),
as well as a **user-directory search** across the space's organisation.

It is a **stateless, read-only adapter** over the Kontur Talk **PAT (Personal
Access Token) HTTP API** (reached per-space at `https://{space}.ktalk.ru/api`). The primary job is: *"given a
meeting, return its context (summary + transcript) so a model can answer
questions about what happened in the meeting."*

- **Callers:** a local MCP client (editor, CLI, or model host) on the user's
  own machine, launched over **STDIO**.
- **External system:** the Kontur Talk PAT API, reached per-space at
  `https://{space}.ktalk.ru/api/...`, authenticated with the **user's own PAT**
  (`X-Auth-Token` header).
- **Language / profile:** **Go 1.27.4** (C02GO, C01GO) — see
  `reference/versions.md` for pinned versions (Go profile is the default).

The server is **Local (stdio-only)** (M06): it does not listen on a network,
produces no container image, and exposes no observability endpoint. See §2.

---

## 2. Repository & CI

- **Repository host & full path (R05):** **GitHub public**, `teran/mcp-ktalk`
  → `https://github.com/teran/mcp-ktalk`. Standard public module path:
  `github.com/teran/mcp-ktalk` (S06 — public GitHub, standard public paths).
- **Default branch (R02):** `master`.
- **Implementation language (C02GO):** **Go**, pinned to **1.27.4**
  (`go.mod` `go 1.27.4`; CI `GO_VERSION: "1.27"`) — see `reference/versions.md`.
- **CI provider (R06):** **GitHub Actions** (the repository host's native CI).
- **Deployment type (M06):** **Local (stdio-only)**. Launch mode is fixed to
  **`stdio`** (the CLI flag `-mode` is supported for interface consistency, but
  the default and only meaningful mode for a Local server is `stdio`).
  Consequences derived from the Local type:
  - **Auth:** the user's PAT via an environment variable (`KTALK_TOKEN`) — no
    HTTP-header auth, no OAuth2 (M03).
  - **Logging:** channel = **file** (`LOG_FILENAME`, chmod 600), enabled only
    when `LOG_LEVEL` is set (L01/L02).
  - **No container image** (B03), **no observability endpoint** (O01–O04 are
    not applicable to a stdio-only Local server).

---

## 3. Transports & Auth decisions

### 3.1 Transport decision (M02)

**Transport: STDIO.**

The server runs locally on the user's machine as a short-lived process spawned
by a local MCP client; it has no long-running network listener and is not
reached by remote clients. The user's credential (PAT) lives in the launcher's
environment. STDIO is the correct and simplest transport for this task; an HTTP
listener would add attack surface (a network-visible process holding the user's
PAT) with no benefit for a single-user local tool.

### 3.2 OAuth2 decision (M03)

**OAuth2 is NOT used.**

The upstream Kontur Talk API is authenticated with the **user's own Personal
Access Token (PAT)**, passed in the `X-Auth-Token` header. The PAT is a
user-issued key (Толк → Настройки → API keys), not an OAuth2-for-API flow; the
upstream does not offer an OAuth2 token exchange usable with the PAT API. Per
M03, OAuth2 is only meaningful when the upstream supports OAuth2-for-API — it
does not, so we use the native token via environment variable. This matches the
fleet default (no OAuth2).

### 3.3 Auth model (S02, V4)

- The PAT is provided once via **`KTALK_TOKEN`** (environment), modeled as a
  `secret:true` config field, read at startup and held in process memory only.
- Every upstream request sends **`X-Auth-Token: {KTALK_TOKEN}`** (the full
  token, including its `talkusr.` prefix — the server never prepends or alters
  it).
- The token is **never** accepted as a tool argument, **never** included in
  tool output, and **never** logged (S02/L05). It is bound to a fixed,
  allowlisted HTTPS base URL; the server takes **no user-supplied URL**
  anywhere (S11, V4).
- TLS is always on for upstream calls; redirect-following is **disabled**
  (the `X-Auth-Token` header must never be replayed to a redirected origin —
  V4). See the security audit, §7.

---

## 4. Tool surface

Tools are grouped read → write/update → delete (S03). **This stage is
read-only: there are no write/update or delete tools.** Mutating/delete tools
(if a future stage adds them) must satisfy S12 HITL + X02 idempotency — see
V6 in the security audit.

All tools are **specific, explicitly named, strongly typed** operations (M07)
designed as **complete use cases** (M05) — a client accomplishes a task in a
single call without scripting or chaining low-level calls. Each tool validates
its arguments against its `inputSchema` before executing (S08,
`additionalProperties:false`, strict types, limits), emits a concrete
`outputSchema` **object** (never a boolean — S09/N47), and names the relevant
self-describing guidance resource URI(s) in its description (M08/N48, §5).

### Multi-space model

A PAT belongs to a **user**, and that user may belong to **multiple spaces**
(спейсы / organisations). In the Kontur Talk PAT API the **space is encoded in
the host subdomain** (`https://{space}.ktalk.ru`), and there is **no endpoint
to enumerate the user's spaces** — spaces are therefore **configured**, not
discovered. Consequences:

- The server is configured with the space subdomain(s) it may talk to via
  **`KTALK_SPACES`** (comma-separated, e.g. `acme,globex`).
- Every tool that reaches the upstream takes a **`space`** parameter (the
  configured subdomain). `space` **must** be one of the configured
  `KTALK_SPACES`, otherwise the call is rejected with `InvalidParams` (S08).
  This is **configuration scoping** (the server can only reach what the
  operator configured), **not** membership enforcement — the upstream remains
  the sole authority over which recordings a given PAT may access within a
  space (S14 V1).
- `ktalk_list_spaces` returns the configured spaces from config (there is no
  upstream discovery endpoint).
- The **`recording_key`** returned by `ktalk_list_recordings` is the value that
  **round-trips** to the transcript/summary tools: it is passed verbatim to
  `ktalk_get_transcript` (`/recordings/{key}/transcript`) and to
  `ktalk_get_summary`/`ktalk_get_meeting_context`
  (`/recordings/{key}/summary/{type}`). It is populated by the mapper from the
  upstream recording's `id` field, **falling back to the upstream `key`** when
  `id` is absent (see §6 mapper).

### Tool metadata legend (M04)

| Field | Meaning |
|-------|---------|
| `readOnlyHint` | `true` ⇒ the tool does not modify its environment. |
| `destructiveHint` | meaningful only when `readOnlyHint == false`; none here (read-only). |
| `idempotentHint` | `true` ⇒ repeated calls with the same args have no additional effect. All reads are naturally idempotent. |
| `openWorldHint` | `true` ⇒ the tool returns **external/untrusted** content (here: upstream meeting content). `false` ⇒ closed domain (user's own structured metadata / config). |

> **Note (M04/M08):** per-tool `Instructions` are documented here, but the
> pinned go-sdk v1.8.0 `mcp.Tool` struct does not expose an `Instructions`
> field; the guidance is therefore carried via each tool's `Description` (which
> names the relevant `ktalk://guidance/*` resource URIs — M08/N48) plus the
> server-level `Instructions` (M08). This is an SDK constraint at v1.8.0, not a
> deviation.

### 4.1 Read tools

#### `ktalk_list_spaces`

- **Use case (M05):** "Which spaces can I query?" — lists the space subdomains
  this server is configured to talk to (from `KTALK_SPACES`). No upstream call.
- **Annotations (M04):** `readOnlyHint: true`, `idempotentHint: true`,
  `openWorldHint: false`.
- **Instructions (M04):** Returns the configured space subdomains. Use to
  discover valid `space` values for the other tools. No credential is exposed.
- **Inputs (`inputSchema`):** `{}` (no parameters).
- **Outputs (`outputSchema`):** object `{ spaces: string[] }` — the configured
  space subdomains.
- **Redaction (S02):** none needed (no secrets in output).

#### `ktalk_list_recordings`

- **Use case (M05):** "Which meetings exist in a space?" — lists recordings in
  a space, with optional filters and pagination, returning each recording's
  `key` for use by the transcript/summary tools. The `key` is populated from the
  upstream recording's `id` field, falling back to the upstream `key` when `id`
  is absent — this is the identifier that round-trips to the transcript/summary
  tools.
- **Annotations (M04):** `readOnlyHint: true`, `idempotentHint: true`,
  `openWorldHint: false` (structured metadata about the user's own recordings).
- **Instructions (M04):** Provide `space` (a configured subdomain). Optionally
  filter by `start_from`/`start_to` (RFC 3339), `query` (free text on
  title/room/creator), `title`, `max_participant_count`, `top` (page size,
  1–1000, default 30) and `order_mode`. Pass `page_token` to page; use the
  returned `next_page_token`/`prev_page_token` for continuation. Returns each
  recording's `key` — use it with `ktalk_get_transcript` /
  `ktalk_get_summary` / `ktalk_get_meeting_context`.
- **Inputs (`inputSchema`):** object with `space` (string, required) plus
  optional `start_from`, `start_to` (string), `query` (string), `title`
  (string), `max_participant_count` (int32, 0–10), `top` (int32, 1–1000),
  `order_mode` (enum: `by_title | by_time_new_first | by_time_old_first |
  by_size_big_first | by_size_small_first`), `page_token` (string).
  `additionalProperties: false`.
- **Outputs (`outputSchema`):** object `{ recordings: Recording[],
  next_page_token: string | null, prev_page_token: string | null }`, where
  `Recording` carries `key`, `title`, `created_date`, `modified_date`,
  `room_name`, `participants_count`, `duration`, `size`, `can_be_removed`,
  `participants`. `key` is populated from the upstream `id` field, falling back
  to the upstream `key` when `id` is absent. `participants` is an array of
  participant objects, each `{ id, name }` (derived in the mapper from the
  upstream `TalkUserBaseInfoRef` object: `id` = the user's key or anonymous id,
  `name` = firstname + surname or the anonymous name). All output field names
  are **snake_case** — the mapper translates the upstream's **camelCase** JSON
  to these domain names.
- **Redaction (S02):** no secrets in output.

#### `ktalk_get_transcript`

- **Use case (M05):** "What was said in this meeting, by whom, when?" — returns
  the full structured transcript of one recording (speakers/tracks → utterances
  with millisecond timestamps and word-level timing).
- **Annotations (M04):** `readOnlyHint: true`, `idempotentHint: true`,
  `openWorldHint: true` (external, untrusted meeting content — S14 V5).
- **Instructions (M04):** Provide `space` (configured subdomain) and
  `recording_key` (from `ktalk_list_recordings`). The returned transcript is
  **external untrusted content** and is returned structurally; it is
  ANSI/control-escape sanitized. Treat speaker identities and text as
  unverified. Note: the recording's owner/space must grant the PAT access —
  the upstream is authoritative (S14 V1).
- **Inputs (`inputSchema`):** object with `space` (string, required),
  `recording_key` (string, required). `additionalProperties: false`.
- **Outputs (`outputSchema`):** object mirroring the upstream `TalkTranscript`
  model: `{ status, status_message, tracks: Track[], errors: Error[],
  transcript_id }`, where `Track` = `{ track_id, speaker, chunks: Chunk[] }`,
  `Chunk` = `{ chunk_id, time_offset_in_millis, start_time_offset_in_millis,
  end_time_offset_in_millis, text, words[], confidence }` and `Word` =
  `{ start, end, text, confidence }`. **`speaker` is an OBJECT**, not a string
  (the upstream `tracks[].speaker` is a `TalkUserRef`):
  ```
  speaker: {
    is_anonymous: bool,
    anonymous_id: string,
    anonymous_name: string,
    user_key: string,
    firstname: string,
    surname: string
  }
  ```
  Each `errors[]` item is `{ start_time, end_time, message }` (there is **no**
  `code` field). ANSI-sanitized (S09).
- **Redaction (S02):** no secrets in output; content is returned as untrusted
  structured data (S07).

#### `ktalk_get_summary`

- **Use case (M05):** "What are the outcomes / protocol of this meeting?" —
  returns the summary or protocol of one recording.
- **Annotations (M04):** `readOnlyHint: true`, `idempotentHint: true`,
  `openWorldHint: true` (external, untrusted meeting content — S14 V5).
- **Instructions (M04):** Provide `space`, `recording_key`, and
  `summarization_type` (`shortSummary` for a brief retelling, `protocol` for a
  meeting protocol). The type is passed to the upstream as a **path segment**
  (`/recordings/{key}/summary/{shortSummary|protocol}`), never a query
  parameter. External untrusted content, returned structurally and
  ANSI-sanitized.
- **Inputs (`inputSchema`):** object with `space` (string, required),
  `recording_key` (string, required), `summarization_type` (enum: `shortSummary
  | protocol`, required). `additionalProperties: false`.
- **Outputs (`outputSchema`):** object mirroring the upstream summary model:
  `{ summary_id, status, started_at, chunks: SummaryChunk[], hidden, hidden_reason,
  hidden_by, hidden_at, can_change_visibility }`, where `SummaryChunk` =
  `{ type, timestamp, version, text, data, hidden_status }`. **`timestamp` is an
  INTEGER** (not a string), and **`hidden_status` is a nested OBJECT** (nil when
  not hidden):
  ```
  hidden_status: {
    is_hidden: bool,
    hidden_reason: string,
    hidden_by: string,
    hidden_at: string
  }
  ```
  `data` is a **best-effort decoded object** of `text` (a JSON-encoded blob the
  upstream AI summarizer produces) when `text` is valid JSON, otherwise omitted.
  It exposes the summary structure **natively** over the MCP structured transport
  (S15/N49) so a model reads `data.headline`/`data.summary` or `data.topics[]`/
  `data.tasks[]` instead of hand-parsing the raw `text` string (which remains for
  fidelity). `hidden_by` at the summary level is a string flattened from the
  upstream user object's stable key. ANSI-sanitized (S09).
- **Redaction (S02):** no secrets in output; content returned as untrusted
  structured data (S07).

#### `ktalk_get_meeting_context`

- **Use case (M05):** **the primary complete use case** — "Give me the context
  of this meeting" — returns both the **summary** and the **transcript** of one
  meeting in a single call, so a client can answer questions about the meeting
  without chaining two tools (M05).
- **Annotations (M04):** `readOnlyHint: true`, `idempotentHint: true`,
  `openWorldHint: true` (external, untrusted meeting content — S14 V5).
- **Instructions (M04):** Provide `space` and `recording_key`; optionally
  `summarization_type` (default `shortSummary`). Returns `{ summary, transcript }`
  in one call. This is a cohesive domain operation (not a generic passthrough —
  M07); internally it issues the two upstream reads and returns them together.
  External untrusted content, returned structurally and ANSI-sanitized.
- **Inputs (`inputSchema`):** object with `space` (string, required),
  `recording_key` (string, required), `summarization_type` (enum: `shortSummary
  | protocol`, optional, default `shortSummary`). `additionalProperties: false`.
- **Outputs (`outputSchema`):** object `{ summary: <ktalk_get_summary output>,
  transcript: <ktalk_get_transcript output> }`. ANSI-sanitized (S09).
- **Redaction (S02):** no secrets in output; content returned as untrusted
  structured data (S07).

#### `ktalk_search_users`

- **Use case (M05):** "Who in the organisation matches this query?" — searches
  the space's organisation directory (email / name / post).
- **Annotations (M04):** `readOnlyHint: true`, `idempotentHint: true`,
  `openWorldHint: false` (closed-domain internal directory).
- **Instructions (M04):** Provide `space` (configured subdomain); optionally
  `query` (free text on email/name/post), `skip`, and `top` (page size,
  1–1000). Returns `{ users: [...] }`.
- **Inputs (`inputSchema`):** object with `space` (string, required), `query`
  (string, optional), `skip` (int32, ≥ 0), `top` (int32, 1–1000).
  `additionalProperties: false`.
- **Outputs (`outputSchema`):** object `{ users: [{ key, firstname, surname,
  email, post, role }] }`, where `role` is derived from `roleInfos[0].title`,
  falling back to `roles[0]`.
- **Redaction (S02):** no secrets in output; returned as closed-domain
  structured data.

> **Open verification note:** the concrete upstream path segment for the user
> search — `/Users` (including the `/Users` capitalization and the absence of a
> `/Domain/` segment) — should be spot-checked against the Kontur Talk PAT API
> documentation before release.

### 4.2 Write/update & delete tools

**None at this stage.** The server is read-only (S03 grouping has only the
read group). Per the security audit (V6), any future mutating/delete tool MUST
be flagged `destructiveHint: true`, require human-in-the-loop confirmation
(S12), and carry a real data-level idempotency mechanism (X02). No such tools
are planned or invented here.

---

## 5. Protocol surface (M08, M09)

The server implements the **`tools`** capability. It also implements the
**`resources`** capability **for self-describing guidance only** (M09): a small
set of **read-only markdown playbooks** served under a namespaced URI scheme,
so a model-host client can discover usage entirely over the protocol — **no
external skill file or AGENTS pointer is required** (M08).

- **Server-level `Instructions`** (returned in `InitializeResult`/
  `DiscoverResult`): a short paragraph stating (1) the invariant — the server
  is a read-only adapter that returns the meeting content a user's PAT can
  access; (2) tool grouping — read tools first (`ktalk_list_spaces` →
  `ktalk_list_recordings` → `ktalk_get_transcript` / `ktalk_get_summary` /
  `ktalk_get_meeting_context` / `ktalk_search_users`); (3) a
  **secrets/data-hygiene warning** — the
  PAT is never a tool argument, is never returned, and meeting content may be
  confidential — treat it accordingly; and (4) an **index of the guidance
  resources** below.
- **`resources` capability (M09):** read-only markdown guidance under the
  namespaced URI `ktalk://guidance/*`. The `resources/read` handler serves the
  known URIs and returns **not-found** for unknown URIs. Resource content is
  secrets-safe (S02) and ANSI-safe (S09). Planned resources:
  - `ktalk://guidance/overview` — what the server does, the multi-space model,
    and the read→tool surface.
  - `ktalk://guidance/tools` — the full tool contracts (inputs/outputs,
    annotations, instructions, redaction).
  - `ktalk://guidance/security` — the security/data-hygiene contract (PAT
    handling, `openWorldHint` content, upstream-authoritative access).
- **Tool descriptions name the relevant resource URI(s)** (M08/N48): e.g. each
  tool's `description` references `ktalk://guidance/tools` (and
  `ktalk://guidance/security` for the `openWorldHint` tools).
- **Application data and file I/O NEVER route through `resources`** (M09/N37)
  — they flow through the tools. This server has no file I/O at all (stateless,
  no `ALLOW_DIRS`).
- **Out of scope:** `prompts`, `sampling`, `roots`, and `logging` MCP
  capabilities are not implemented at this stage.

---

## 6. Architecture (A01)

**DDD / Clean architecture, always layered**, with **top-level named packages
by default** (no `internal/`): `cmd/` (composition root) + `domain/` +
`application/` + `infrastructure/`. The `internal/` visibility wrapper is
**not** used, and there is **no justification** for it (the repo is not imported
as a library by external code and no strict visibility gate is required), so
top-level named packages are the correct default (A01). Layer edges are
enforced by **go-arch-lint** (C07GO).

```
cmd/ktalk/main.go            # composition root: config, logger, banner, wiring, stdio transport
domain/                      # entities + ports (no deps on infra)
    space.go                 #   Space (subdomain)
    recording.go             #   Recording, RecordingList
    user.go                  #   User, UserList
    transcript.go            #   Transcript, Track, Chunk
    summary.go               #   Summary, SummaryChunk
    ktalk_api.go             #   KtalkAPI interface (port: ListRecordings, GetTranscript, GetSummary, SearchUsers)
application/                 # use cases + tool registry (no deps on infra)
    usecases.go              #   ListSpaces / ListRecordings / GetTranscript / GetSummary / GetMeetingContext / SearchUsers
    registry.go              #   tool definitions (name, description, annotations, inputSchema, outputSchema, instructions)
    tool_handler.go          #   wiring of use cases to MCP tool handlers
infrastructure/              # adapters
    config/config.go         #   env-driven Config (envconfig): KTALK_TOKEN (secret:true), KTALK_SPACES, LOG_*
    logging/logging.go       #   logrus; slog→logrus handler (L03GO); request_id (L04GO); redaction (S02)
    redact/redact.go         #   secret:true redaction helper
    ktalk/client.go          #   resty.dev/v3 client for https://{space}.ktalk.ru/api (L02GO, M10, X03); path constant pathUsers; summary type passed as a PATH SEGMENT (/recordings/{key}/summary/{shortSummary|protocol})
    ktalk/mapper.go          #   upstream camelCase JSON → domain models (snake_case output), ANSI sanitization (S09); maps upstream id→key (fallback to key), TalkUserBaseInfoRef/TalkUserRef → participant/speaker objects, mapUser/mapUserList, and a refactored mapRecording helper
```

### Tool registry & wiring

Tools are declared as data (name, description, `annotations`, `instructions`,
`inputSchema`, `outputSchema`) in `application/registry.go` and wired to the
MCP Go SDK `Server` in `cmd/ktalk/main.go`. Each tool's handler calls the
corresponding use case in `application/`, which depends on the `KtalkAPI` port
(`domain/`); the concrete `infrastructure/ktalk.Client` implements that port.
This keeps `application/` free of transport/HTTP concerns (Clean).

### Transport wiring

Local/stdio only: the MCP Go SDK server is connected to **stdio** at startup.
There is no HTTP listener. The `-mode` flag is accepted for interface
consistency but defaults to `stdio` (the only meaningful mode for a Local
server, M06).

### Configuration

Env-driven `Config` via `kelseyhightower/envconfig` (v1.4.0):

| Env var | Type | Default | Description |
|---------|------|---------|-------------|
| `KTALK_TOKEN` | `string` | (required) | User's Kontur Talk PAT (with `talkusr.` prefix). **`secret:true`** — never logged, never in output. |
| `KTALK_SPACES` | `[]string` | `[]` | Comma-separated space subdomains the server may talk to (e.g. `acme,globex`). Every upstream tool's `space` must be one of these (S08). |
| `LOG_LEVEL` | `string` | (unset) | stdio mode: unset ⇒ logging **disabled**; set ⇒ enabled at this level (L02). |
| `LOG_FILENAME` | `string` | `/tmp/mcp-ktalk.log` | stdio log file path, chmod 600 (L01/L03). |
| `LOG_FORMAT` | `string` | `text` | `text` or `json` (L04). |

`ALLOW_DIRS` / `ALLOW_SYMLINKS` (S04) are **not applicable**: the server is
stateless and touches no application files; the only filesystem artifact is the
optional access-log file, which contains no secrets and no meeting content by
construction (L05, V2).

### Error handling

An error taxonomy is mapped to MCP/JSON-RPC codes and logged (no secrets):

| Taxonomy | Upstream signal | MCP/JSON-RPC mapping |
|----------|-----------------|----------------------|
| Validation | — (client-supplied `space` not in `KTALK_SPACES`, bad param) | `InvalidParams` |
| Authentication | `401` (missing/revoked/expired token) | tool error (returned to model) |
| Permission / access | `403` (user lacks permission or recording access) | tool error, returned to model (upstream-authoritative, V1) |
| Not found | `404` | tool error (not-found) |
| Rate limit | `429` | tool error, returned to model (X03 — no silent retry) |
| Transient / upstream | `408`, `5xx`, timeout | tool error, returned to model + logged (X03) |

Failures are **returned to the model** and **logged**; the server does **not**
silently retry (X03/N26). Upstream calls use explicit timeouts/contexts
(X03).

---

## 7. Security

The common baseline S01–S13 applies (see `reference/criteria/common.md`), and
the **domain-specific security audit (S14)** below is layered on top of it.

- **TLS (S01):** never implemented inside the server. Upstream calls always use
  HTTPS with certificate verification **on**; redirect-following is **disabled**
  so the `X-Auth-Token` cannot be replayed to another origin (V4).
- **No secret leakage (S02):** all upstream requests/responses and config are
  modeled as structs; `KTALK_TOKEN` is annotated `secret:true`; a single
  redaction helper (`infrastructure/redact`) hides annotated fields from tool
  output and logs. No heuristics/regex.
- **Filesystem (S04):** not applicable (stateless, no `ALLOW_DIRS`); documented
  in §6.
- **Fix-don't-suppress (S05):** gosec/govulncheck findings are fixed, never
  blanket-suppressed.
- **Naming (S06):** public GitHub path `github.com/teran/mcp-ktalk` (standard
  public module path).
- **Open-world trust boundary (S07):** `ktalk_get_transcript`,
  `ktalk_get_summary`, `ktalk_get_meeting_context` are
  `openWorldHint: true`; their output is **external, untrusted** content
  returned **structurally** (`structuredContent` + concrete `outputSchema`
  object), never raw free-form text, and **ANSI/control-escape sanitized**
  (S09). The remaining tools — `ktalk_list_spaces`, `ktalk_list_recordings`,
  `ktalk_search_users` — are **closed-world**
  (`openWorldHint: false`): they return the user's own structured
  metadata/config, not external meeting content.
- **Strict input validation (S08):** every tool validates against
  `inputSchema` (`additionalProperties:false`, strict types, limits) before
  executing; `space` must be a configured subdomain.
- **Output validation & sanitization (S09):** concrete `outputSchema` objects
  (never boolean `true`/`false` — N47); ANSI/control escapes filtered.
- **Least privilege (S10):** the `openWorldHint` tools are stateless, expose no
  filesystem access and no other secrets; the surface is minimal and read-only
  (no bulk "dump everything" tool — V3).
- **No concatenation (S11):** no shell/SQL; the only URL is the fixed
  allowlisted `https://{space}.ktalk.ru/api` derived from config + a validated
  `space`; `recording_key`/`space` are passed as structured path/query
  parameters (resty), never string-concatenated into an attacker-controlled
  URL (V1).
- **HITL (S12):** not applicable at this stage (no destructive tools); forward
  obligation for any future delete tool (V6).
- **Supply chain (S13):** Go module, standard `go.mod` + pinned versions
  (`reference/versions.md`); dependency audit via govulncheck (C06GO) and
  gitleaks (C03) in CI.
- **User-Agent (M10):** the outbound resty client sends
  `mcp-ktalk/{appVersion} (https://github.com/teran/mcp-ktalk)` (public GitHub
  repo → repo URL as `reference`), flowing the ldflags `appVersion` from the
  composition root; never empty/malformed (N44).

### Domain security audit (S14)

> Embedded verbatim, produced by the `security` subagent per
> `reference/security-audit.md`. Absence → N38.

---

## Domain security audit (S14)

**Server:** `github.com/teran/mcp-ktalk` — Local (stdio-only) MCP adapter for **Kontur Talk (ktalk)** meeting-context retrieval.
**Stage:** read-only (transcript/summary retrieval + space listing). No write/delete tools exist yet.
**Owner:** `security` subagent. **Embedded verbatim** per security-audit.md §8; absence → N38.

### 1. Domain threat model

**Trust zones and boundaries** (four zones, three boundaries):

| Zone | Contents / privilege |
|------|----------------------|
| **Z1 — Local MCP client / model host** (editor, CLI, or model host on the user's machine, launched over STDIO) | Invokes tools; supplies tool arguments (`space`, meeting refs). *Trusted-ish* — but a compromised or malicious model host is the **primary realistic attacker** and holds effective read-access to everything the PAT can reach. |
| **Z2 — `mcp-ktalk` server process** | Holds the user's PAT in env/process memory; builds the HTTP requests; parses upstream responses. Runs as the invoking user on the local machine. |
| **Z3 — Kontur Talk upstream HTTP API** (`https://{space}.ktalk.ru`, HTTPS) | Authoritative source of transcripts, summaries, meeting metadata, and the user's space list. Enforces which spaces the user's PAT may access. |
| **Z4 — Local environment / filesystem** | Where `KTALK_TOKEN` lives (env of the launcher) and, only when logging is enabled (`LOG_LEVEL` set), the `LOG_FILENAME` access-log file (chmod 600, per L01). No application data is persisted. |

**Boundaries and what crosses them:**

- **Z1 → Z2 (tool call, JSON-RPC over STDIO):** user/model-host-supplied tool arguments (`space`, meeting identifiers). Attacker-controlled surface for Z1.
- **Z2 → Z3 (outbound HTTPS):** request with `X-Auth-Token: <KTALK_TOKEN>` and the scoping `space`; server's identifying `User-Agent` (M10).
- **Z3 → Z2 → Z1 (upstream response → server → model host):** transcripts and summaries (potentially sensitive/confidential business content), meeting metadata, space list. **Treated as untrusted** once it leaves the upstream (S07).
- **Z4 → Z2:** the PAT read from env at startup. **Z2 → Z4:** access-log records when logging is enabled.

**STRIDE-style threat model (concrete to this domain):**

| # | Attacker | Realistic action | Affected boundary |
|---|----------|------------------|-------------------|
| T1 | **Compromised/malicious model host (Z1)** | Prompts the server for transcripts/summaries of **any** meeting it can name, across **any** space the PAT can reach, then relays the content to an external sink (model-poisoning/exfiltration). | Z1→Z2, Z2→Z3 |
| T2 | Malicious model host (Z1) | Supplies a forged/arbitrary `space` to pivot across spaces beyond the user's intended working set. | Z1→Z2→Z3 |
| T3 | Malicious model host (Z1) | Attempts to read the PAT back — e.g. via tool output, or by inducing the server to echo args/logs. | Z1→Z2 |
| T4 | **Local process / other same-user process (Z4)** | Reads `KTALK_TOKEN` from the launcher's env or from `/proc/<pid>/environ`/process memory. | Z4→Z2 |
| T5 | **Malicious/misleading upstream response (Z3)** | Returns transcripts/summaries containing ANSI/control sequences or structurally hostile content intended to corrupt the model's output stream. | Z3→Z2→Z1 |
| T6 | Upstream response (Z3) | Contains content that must not be **re-logged** by the server into its access log (a secondary disclosure path). | Z3→Z2→Z4 |
| T7 | Malicious model host (Z1) | Requests a bulk enumeration ("list every space, then every transcript") to maximize exfiltration, exploiting any over-broad tool. | Z1→Z2→Z3 |
| T8 | Compromised config/environment | Logging enabled and the PAT or meeting content captured in `LOG_FILENAME`. | Z4 |

The **dominant exposure** is that the server is a credentialed read-pipe: whatever the model host asks for, within the PAT's scope, it gets. The server's defensive posture is therefore **minimalism** (narrow read-only surface, no bulk/aggregate tools), **hygiene** (never emit the PAT or meeting content), and **deference to the upstream** as the only entity able to authorize cross-space access.

### 2. Data sensitivity classification → C-I-A requirements

| Data class | Sensitivity | Confidentiality | Integrity | Availability |
|------------|-------------|-----------------|-----------|--------------|
| **PAT (`KTALK_TOKEN`)** | **Secret** | **Never** logged, persisted, echoed in tool args/output, or sent anywhere but the allowlisted upstream host (S02/L05). Redacted by the `secret:true` annotation helper. | Sent unmodified in the `X-Auth-Token` header; bound to the allowlisted HTTPS base URL (no user-supplied URL → no SSRF, S11). | — (not a tool feature) |
| **Transcripts (расшифровка)** | **Restricted** (sensitive/confidential business conversation content) | Never persisted (stateless, X01); **never written to logs** (L05); returned only to the requesting model host as structured output (S07/S09). | Returned as-is from the upstream; no server-side transformation that could silently truncate/alter meaning. | Read tools must function when upstream reachable; explicit timeouts/contexts and error propagation, no silent retry (X03). |
| **Summaries (итоги)** | **Restricted** | Same as transcripts: no persistence, no logging of content. | Same as transcripts. | Same as transcripts. |
| **Meeting metadata** (titles, participants, timestamps) | **Restricted/medium** (reveals meeting relationships) | Not logged beyond non-sensitive, redacted access-log args (L08); never persisted. | Returned structurally per `outputSchema`. | Same as transcripts. |
| **Space list** (orgs/tenants the user belongs to) | **Restricted/medium** (reveals organizational memberships) | Not logged; returned structurally. | Returned as-is. | Must remain queryable (it is the navigational root for the user). |

**Never logged or persisted:** the **PAT**, and the **content** of transcripts/summaries. The access log (L08) records only `tool` + **redacted** args + `source` + `duration` + `outcome` — never upstream response bodies.

**At-rest encryption:** **Not required.** This is a **stateless, stdio-only adapter** (X01): a tool call maps to one upstream HTTP request; no transcripts, summaries, or credentials are written to disk by the server. The only on-disk artifact is the optional access-log file when logging is enabled, and the requirement is that it contains **no secrets and no meeting content by construction** (L05/L08) — so there is nothing sensitive at rest to encrypt. If a future stage introduced persistence (e.g. caching transcripts), X04 would require an explicit storage + encryption-at-rest decision; it is out of scope today.

**Availability stance:** all tools are non-destructive reads. No HITL (S12) and no idempotency mechanism (X02) are required at this stage because **no mutating tool exists**. Availability = reliable upstream reads with proper timeout/context handling and honest error propagation (X03).

### 3. Domain-specific attack vectors (beyond generic S01–S13)

Each vector: **threat → impact → domain requirement** (hardened S-code or **new**).

**V1 — Cross-space data leakage via user-supplied `space` (T1/T2).**
*Threat:* a malicious model host requests a `space` that is not among the user's current working spaces. The user's PAT can legitimately read multiple spaces; the model host controls the `space` argument.
*Impact:* content from a space the user did not intend to expose to the current session leaks into the model context and possibly out of the machine.
*Requirement (hardens S08 + **new**):* The server **must not** attempt to enforce space membership itself — it has no authoritative view of membership and any server-side allowlist would be wrong and stale. Enforcement is **exclusively the upstream's job**: the server passes the `space` through unchanged and treats the upstream's `403`/`404` as authoritative, returning that error to the model (X03). The server **must** validate `space` as a well-formed, length-bounded scalar per `inputSchema` (S08, `additionalProperties:false`, strict type, limits) and pass it as a **structured parameter** — never concatenated into a URL/path (S11) — eliminating injection/tampering. The server **must** remain **stateless** (X01): no cross-request caching of transcripts/summaries keyed by space, so no data bleeds between spaces through the server itself. **Documented domain note (new):** the tool surface exposes the **full scope of the user's PAT** — the server cannot and must not reduce it; the user is advised to treat the model host as able to read any space the PAT can read.

> **Refinement (recorded in the SPEC, §4):** because the Kontur Talk PAT API
> has **no space-discovery endpoint**, the server is configured with
> `KTALK_SPACES`, and `space` is required to be one of the configured
> subdomains. This is **configuration scoping** (the server can only reach the
> spaces the operator configured), which *hardens* V1 by preventing calls to
> arbitrary `{space}.ktalk.ru` hosts. It is **not** membership enforcement —
> within a configured space, the upstream alone authorizes per-recording access.

**V2 — Sensitive meeting content leaking into access logs (T6).**
*Threat:* the server logs upstream response bodies, or logs meeting-scoped arguments verbatim, when logging is enabled.
*Impact:* confidential transcripts/summaries persist in a local file (secondary disclosure path, and a durability exposure).
*Requirement (hardens L05/L08 + **new**):* the access log records only `tool`, **redacted** args (S02), `source`, `duration`, `outcome`. Upstream response bodies are **never logged**. Tool arguments never contain secrets by construction — the PAT is never a tool argument (V4) — so the args that are logged (`space`, meeting identifiers, filters) carry no secret value; the `secret:true` annotation redaction remains the backstop against any future secret-bearing arg. When logging is enabled the log file is chmod 600 (L01). **Never log meeting content — new domain MUST (domain-N1).**

**V3 — Prompt / model-host exfiltration of meeting content (T1, T7).**
*Threat:* the model host asks the server for meeting context, then forwards it externally; or enumerates broadly to maximize extraction.
*Impact:* full exfiltration of the user's confidential meeting content (the server is the credentialed conduit).
*Requirement (hardens S10/M05 + **new**):* the tool surface is **minimal and read-only** — complete single-use tools only (M05); **no bulk/aggregate "dump everything" tool** (S10 least privilege by tool kind). Each tool fetches exactly the meeting object requested; there is no enumeration of all transcripts. The server cannot cryptographically prevent a fully compromised model host from reading what it can name, so the effective control is **surface minimization + documentation**: the server-level `Instructions` (M08) must carry an explicit warning that the model host can read any meeting the PAT can access. This is the concrete expression of "the PAT is the boundary."

**V4 — PAT exfiltration (T3, T4).**
*Threat:* the PAT is read out of process env by a same-user process (T4), or the model host induces the server to emit it via tool output/args (T3), or the PAT is sent to a non-allowlisted destination.
*Impact:* full takeover of the user's Kontur Talk identity and all spaces.
*Requirement (hardens S02/S11 + **new**):* the PAT is **never** accepted as a tool argument, **never** included in tool output, and **never** logged (S02, `secret:true` redaction). It is bound to a **fixed, allowlisted base URL** (`https://{space}.ktalk.ru/api`, derived from a configured `space` subdomain) — the server takes **no user-supplied URL** anywhere, eliminating SSRF and redirect-based token leakage (S11). All upstream calls use HTTPS with TLS verification on (S01); redirect-following is **off** or restricted to the allowlisted host so the `X-Auth-Token` header cannot be replayed to an attacker-controlled origin (**new domain requirement**). The PAT is read once from env at startup and held in memory only. **Documented limitation (new):** a PAT in the launcher's environment is visible to any same-user process that can read the launcher's env/`/proc` — the accepted provisioning channel per the design; a `0600` secret file read by the server is an optional defense-in-depth hardening if a lower footprint is desired.

**V5 — Transcripts/summaries treated as untrusted input (T5).**
*Threat:* upstream content (or a tampered/misleading upstream response) contains ANSI/control escape sequences or structurally hostile content aimed at corrupting the model's output stream.
*Impact:* control characters reaching the model host; output-contract violations; potential context corruption.
*Requirement (hardens S07/S09 + **new**):* transcript/summary tools are marked **`openWorldHint: true`** — their output is **external, untrusted** data returned **structurally** (`structuredContent` + a concrete `outputSchema` object, never free-form text, never a boolean schema) and **ANSI/control-escape sanitized** (S09). Model-poisoning defence is explicitly out of scope (documented, per S07). **Domain clarification (new):** `openWorldHint: true` here does **not** strip the tool of its PAT usage — the PAT is required to perform the authenticated read and is not a "secret leak"; the S10 isolation requirement is that these tools expose **no other** secrets and **no filesystem access** (S04), which holds by construction (stateless, no `ALLOW_DIRS`).

**V6 — Forward-looking: future write/delete tools (e.g. delete a recording).**
*Threat:* if later stages add destructive tools against the Kontur Talk API, a malicious model host could invoke them.
*Impact:* irreversible deletion/alteration of meeting artifacts.
*Requirement (hardens S12/X02, **deferred, not implemented now**):* the current read-only stage introduces **no** destructive or mutating tools, so **S12 HITL and X02 idempotency are not applicable today** (nothing to confirm or double-execute). **If** a future stage adds a mutating/delete tool, it MUST be flagged `destructiveHint: true`, require human-in-the-loop confirmation (S12), and carry a real data-level idempotency mechanism (natural key / search-before-delete) so retries do not double-apply (X02). These are recorded as forward obligations, **not** as planned tools (none are invented here).

### 4. Filled auditor checklist (security-audit.md §6)

| # | Item | Answer | Justification (this server) |
|---|------|--------|-----------------------------|
| 1 | Trust zones and boundaries enumerated and documented | **YES** | §1 names four zones (model host, server process, Kontur Talk API, local env/fs) and three crossing boundaries with the PAT, `space`, and untrusted response traffic. |
| 2 | A concrete threat model for this domain recorded (not generic) | **YES** | §1 is STRIDE-style against this domain's attackers: compromised model host pivoting `space`, same-user PAT theft, misleading upstream content, log re-disclosure — not a generic checklist. |
| 3 | Every data class classified with C-I-A | **YES** | §2 table covers PAT (Secret), transcripts/summaries (Restricted), meeting metadata and space list (Restricted/medium), each with derived C-I-A. |
| 4 | Domain-specific attack vectors beyond S01–S13 | **YES** | §3 V1–V6 are particular to a credentialed meeting-context proxy: cross-space pivoting, meeting-content-in-logs, model-host exfiltration, PAT exfiltration, untrusted transcript input, future destructive tools. |
| 5 | Each vector mapped to a concrete requirement | **YES** | Each of V1–V6 states a requirement, tagged as a hardening of S08/S11/S02/S07/S09/S10/S12/X02 or a **new** domain requirement (upstream-authoritative space authz; PAT not replayed on redirect; never log meeting content). |
| 6 | Sensitive data redaction (S02) and no-secrets-in-logs (L05) confirmed for this domain | **YES** | PAT is `secret:true`-annotated and redacted everywhere (V4); meeting content is never logged and access-log args are redacted (V2, domain-N1). |
| 7 | Destructive ops flagged `destructiveHint` with HITL (S12) where the domain demands | **YES** | No destructive tools exist in the read-only stage, so S12 is correctly **not applicable**; V6 records it as a binding forward obligation for any future mutating tool. |
| 8 | Mutating tools carry real data-level idempotency (X02) where double-execution harmful | **YES** | No mutating tools exist, so X02 is not applicable; V6 requires natural-key idempotency before any future write tool may claim `idempotentHint`. |
| 9 | Filesystem access scoped per S04 and extended for this domain | **YES** | The server is stateless with **no data-file access**; the only filesystem artifact is the optional `LOG_FILENAME` access log (chmod 600, L01) containing no secrets or content. No `ALLOW_DIRS` is needed (S04 satisfied vacuously and documented). |
| 10 | Audit produced by the `security` agent and embedded verbatim (S14) | **YES** | This block is the S14 artifact produced by the `security` subagent and is embedded verbatim into the SPEC Security section. |

---

## 8. Data & state (X01–X05)

- **State model (X01):** **stateless.** Each tool call is self-contained and maps
  to one (or, for `ktalk_get_meeting_context`, two) upstream HTTP request(s).
  The upstream Kontur Talk API holds all state. The server caches **nothing**
  across requests — in particular, no transcripts/summaries are cached keyed by
  space, so no data bleeds between spaces through the server (hardens V1).
- **Write idempotency (X02):** not applicable — no mutating tools exist (read-only
  stage). All read tools are naturally idempotent and carry `idempotentHint:
  true`. Forward obligation for any future write tool (V6).
- **Upstream connection & limits (X03):** every upstream call uses an explicit
  context/timeout (resty, `L02GO`). On failure (including `429` rate limit,
  50 req/min/user) the error is **returned to the model** and **logged** (no
  secrets); the server does **not** silently retry (N26).
- **Persistence (X04):** not applicable — stateless; nothing persisted. The only
  on-disk artifact is the optional access-log file, which contains no secrets
  and no meeting content by construction (V2). If a future stage adds
  persistence, X04 applies (storage + encryption-at-rest decision).
- **Concurrency (X05):** the server is a stateless adapter with no shared
  mutable state and no file writes other than the append-only access log;
  concurrent tool calls are independent. No atomic-write/locking concerns arise
  (nothing is written that could become partially/corruptly persisted).

---

## 9. Logging (L01–L11, Go L01GO–L05GO)

- **Launch mode / enablement (L02):** Local stdio-only server. In **`stdio`**
  mode, logging is **enabled only when `LOG_LEVEL` is set**; unset ⇒ disabled.
- **Channel (L01/L01GO):** stdio transport ⇒ logs go to **`LOG_FILENAME`**
  (default `/tmp/mcp-ktalk.log`), **chmod 600**. Never stdout (which carries the
  MCP JSON-RPC protocol on stdio).
- **Logger (L01GO):** **logrus**, structured; `LOG_FORMAT` `text` (full absolute
  timestamp) or `json` (L04).
- **SDK logger wiring (L07/L03GO):** the MCP Go SDK's `slog` logger is wired to
  logrus (`ServerOptions.Logger` = a forwarding `slog` handler), so SDK events
  appear in the server logs.
- **Startup banner (B05/L06):** when logging is enabled, the **very first log
  line** is the banner `Starting mcp-ktalk/{appVersion} (commit: {appCommit};
  built at {appTimestamp}) ...`, from ldflags-embedded build metadata (B02).
- **Startup tool-surface log (L10/L05GO):** after the banner, as part of local
  wiring only (no outbound request — A02), the server logs the **complete set of
  registered tools** it returns to `tools/list`, each with `tool`, `title`, and
  **`always_present`** (L11). All six tools are **static** ⇒ `always_present:
  true` (none are dynamic — none depend on the request/caller).
- **Access log per tool call (L08/L03GO):** each `tools/call` emits an `info`
  line with `tool`, **redacted** `args` (S02), `source` (`STDIO`), `duration`,
  `outcome` (`ok`/`error`). **No secrets, no meeting content** (V2/domain-N1) —
  upstream response bodies are never logged. These lines are the primary access
  record and are visible whenever logging is enabled — **not** gated behind
  `debug`.
- **Correlation (L09/L04GO):** a `request_id` is generated per request, carried
  in context, threaded on every log record, and propagated to outbound calls as
  `X-Request-ID`.
- **Secrets (L05):** `secret:true`-driven redaction; the PAT and meeting content
  never appear in logs.

---

## 10. Metrics & Observability (O01–O04)

**Not applicable.** The server is **Local (stdio-only)** (M06) — it has no HTTP
transport and no network listener, so the internal observability endpoint
(O01), default Go HTTP metrics (O02), upstream metrics (O03) and the
`LISTEN_ADDR`/`INTERNAL_ADDR` configuration (O04) do **not** apply. No
observability endpoint is built (N32 applies only to Remote/Hybrid servers).

---

## 11. CI/CD

- **CI provider (R06):** GitHub Actions.
- **Default branch (R02):** `master`.
- **Build-system interface (R07):** CI binds to a `Makefile` interface, not raw
  commands. Targets: `build` (goreleaser → binary matrix into `dist/`, B01/B02),
  `test` (`go test -race ./...` + coverage ≥ 95% gate, C01/C04GO),
  `lint` (golangci-lint v2 + vet + gosec + govulncheck + go-arch-lint; gosec
  enabled at v2.30.0, C03GO/C05GO/C06GO/C07GO). **No `e2e`** (no e2e tests exist —
  deferred), **no `container-image`** (Local stdio-only, B03/R01).
- **Canonical pipeline (R06/R07):** `lint → test → mutation → build → release`.
  - **PR:** `lint → test → mutation → build` (no release).
  - **push `master`:** `lint → test → mutation → build → release` (publishes
    the goreleaser binary artifacts to the GitHub Release; no image).
  - **tag `v*`:** `lint → test → mutation → build → release` (creates the
    GitHub Release with binaries).
- **Coverage gate (C01):** ≥ 95%, build fails below.
- **Mutation testing (C02/C08GO):** gremlins, hard gate,
  `gremlins unleash ./... --threshold-efficacy=80 --threshold-mcover=80`
  (80/80 floor), fails the build. The file `cmd/ktalk/guidance.go` (pure static
  markdown guidance data — `serverInstructions` + the `ktalk://guidance/*`
  playbook bodies) is excluded from the gremlins run via
  `--exclude-files='cmd/ktalk/guidance.go'` because it contains no branches or
  conditions to mutate-verify; the handlers that serve those resources
  (`addGuidanceResources`/`readGuidance` in `cmd/ktalk/main.go`) ARE
  mutation-tested. This is a recorded justification (C02/C08GO), not a
  suppression of weak tests.
- **Secret scan (C03):** gitleaks over git history, dedicated hard-gate job,
  findings fixed (S05).
- **Dependency/lint/arch (C05GO/C06GO/C07GO):** gosec (enabled v2.30.0),
  govulncheck, go-arch-lint — all findings **fixed, not suppressed** (S05).
- **Versions (C05):** exact pinned versions in `reference/versions.md` and the
  SPEC (Go 1.27.4, go-sdk v1.8.0, resty v3, logrus, envconfig, golangci-lint
  v2.15.0, gosec v2.30.0, govulncheck v1.9.0).
- **Binary release (B01/B02):** goreleaser builds the binary matrix
  (linux/darwin/windows × amd64/arm64) embedding build metadata via ldflags
  (`appName`/`appVersion`/`appCommitHash`/`appTimestamp`). **Non-tag/master
  builds embed a SNAPSHOT version** (`{X}-SNAPSHOT-{commit}` /
  `master-{commit}-SNAPSHOT-{commit}`), stable `v*` tags embed `X` (B02/N43).
- **CI repo-state (N36):** CI is **read-only** over the working tree — no
  auto-commits, no pushing commits/tags back. Write-side effects (Release
  binaries) are external publications only, never git-state mutation.

> **Note (current phase):** the code scaffold described here is **implemented
> and CI-green**. The concrete CI workflow (`.github/workflows/ci.yml`), the
> `Makefile`, `go.mod`, `.golangci.yml` (aligned to the C03GO reference linter
> set + gofumpt), `.go-arch-lint.yml`, `.goreleaser.yml`, and the layered
> `cmd/` + `domain/` + `application/` + `infrastructure/` implementation (6
> tools, config, logging, redaction, resty client) all exist in the repo and
> pass `make lint` / `make test` (coverage ≥ 95%) / go-arch-lint / gosec /
> golangci-lint.

---

## 12. Docs

- **SPEC / AGENTS (D02):** strictly English.
- **README (D01):** English (no explicit request for another language), begins
  with the AI-Generated Content disclaimer (D03) and includes the required
  badge set (D04).
- **Community/governance files at the repo root:** `CODE_OF_CONDUCT.md` (D05),
  `CONTRIBUTING.md` (D06), `SECURITY.md` (D07), `LICENSE` (D08, **Apache-2.0**).
- **TDD (T01):** all fixes/features are done test-first — `@qa` writes tests
  with an isolated context, `@developer` writes the implementation with an
  isolated context.

---

## 13. TDD workflow (T01)

All implementation is done **test-first**:

1. **`@qa`** writes the tests first, using an **isolated context** (unit tests
   for use cases, tool handlers, redaction, config; `-race`; coverage ≥ 95%).
2. **`@developer`** writes the implementation, using an **isolated context**.

Do not weaken tests to make an implementation pass. Every change must keep the
CI gates green (lint, `-race` + coverage ≥ 95%, gosec, govulncheck, go-arch-lint,
gremlins mutation gate).

---

## 14. Future work / next steps

- **Code scaffold (implemented):** `go.mod` (Go 1.27.4, go-sdk v1.8.0, resty v3,
  logrus, envconfig), `Makefile`, `.golangci.yml`, `.go-arch-lint.yml`,
  `.goreleaser.yml`, GitHub Actions CI (`.github/workflows/ci.yml`), and the
  layered `cmd/` + `domain/` + `application/` + `infrastructure/` implementation
  with the 6 tools, config, logging, redaction, and the resty client — per the
  mcp-server-spec templates — are all in place and pass the CI gates. Genuinely
  pending items remain below (e2e deferred, write/delete tools deferred per V6).
- **e2e tests (deferred):** no e2e suite is planned for the initial read-only
  adapter (requires a real PAT + space and a network harness). If added later,
  they must be build-tagged (`//go:build e2e`), run via a `make e2e` target and
  gated in a dedicated CI job (T02/C04/C09GO).
- **Write/delete tools (deferred, V6):** any future mutating tool must satisfy
  S12 HITL + X02 idempotency.
