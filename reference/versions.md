# Supported / pinned versions (single source of truth)

**This file is the authoritative source for the pinned tool/runtime/library
versions used by the `mcp-ktalk` server.** The SPEC, this AGENTS.md, the
`Makefile`, the linter configs, and the CI templates all reference this file
instead of hard-coding versions, so they cannot drift.

> **How to bump a version:** update it HERE first, then update the concrete
> occurrences in `go.mod` (`go 1.27.4`), the CI workflow (`GO_VERSION`), and the
> linter/Makefile pins. Version currency is enforced at conformance (C05/N33).

## Go profile (default)

| Component      | Version          | Where pinned                                                        |
|----------------|------------------|---------------------------------------------------------------------|
| Go             | **1.27.4**       | `go.mod` (`go 1.27.4`), CI `GO_VERSION: "1.27"` (minor)             |
| MCP Go SDK     | **v1.9.0**       | `go.mod` (`github.com/modelcontextprotocol/go-sdk`)                 |
| resty.dev/v3   | **v3.0.0-rc.4**  | `go.mod` (no stable v3 release yet; latest available)               |
| logrus         | v1.10.2          | `go.mod` (logging, L01GO)                                           |
| envconfig      | v1.4.0           | `go.mod` (env-driven config)                                        |
| golangci-lint  | **v2.15.0**      | CI (`go install ...@v2.15.0`); `.golangci.yml` (v2 config)          |
| gosec          | **v2.30.0**      | `Makefile` (`lint`), `.golangci.yml`, CI (`go install ...@v2.30.0`)  |
| govulncheck    | **v1.9.0**       | CI (`go install golang.org/x/vuln/cmd/govulncheck@v1.9.0`)          |
| go-arch-lint   | **v1.19.3**      | CI (`go install github.com/fe3dback/go-arch-lint@v1.19.3`)          |
| goreleaser     | **v2.20.4**      | CI (`go install github.com/goreleaser/goreleaser/v2@v2.20.4` in `build`; `goreleaser-action` `version: v2.20.4` in `release`) |
| gremlins       | **v0.7.0**       | CI (`go install github.com/go-gremlins/gremlins/cmd/gremlins@v0.7.0`) |

> **gosec is enabled** at **v2.30.0** — the minimum version **verified** to be
> compatible with the pinned **Go 1.27.4** toolchain (it reads Go 1.27 export
> data v5). Earlier **v2.29.0 could NOT** scan a Go 1.27.4 module (it failed with
> `export data version 5 is greater than maximum supported version 4` and, under
> `-quiet`, silently skipped packages returning a false exit 0), so do not pin
> below v2.30.0. It runs as a standalone `gosec -quiet ./...` step in
> `Makefile` (`lint` target), as the golangci-lint `gosec` linter in
> `.golangci.yml`, and as a `go install ... gosec@v2.30.0` step in CI. Findings
> are **fixed, not suppressed** (S05 / C05GO / N02GO). To change a pinned
> version, bump it HERE first, then update the concrete occurrences.

> **resty.dev/v3** is pinned at the latest available release — **v3.0.0-rc.4**
> (there is no stable v3.0.0 release yet). Upgrade to a stable v3.0.0 the moment
> one is published, and bump this file accordingly (C05).

> **MCP Go SDK** is the official `github.com/modelcontextprotocol/go-sdk` module
> at **v1.9.0** (M01 — official SDK, latest stable).

> Version currency is enforced at conformance (C05/N33): stale/outdated
> compiler, MCP SDK, or library versions are a **defect** — upgrade (fix),
> never suppress.
