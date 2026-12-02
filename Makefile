# mcp-ktalk — build-system interface (R07)
#
# CI binds to this Makefile interface: `make build`, `make test`, `make lint`.
# There is deliberately NO `e2e` target (no e2e tests exist — deferred, T02) and
# NO `container-image` target (Local stdio-only server, B03/R01). A CI job never
# invokes a target the repo does not declare (N31).

COVERAGE_THRESHOLD := 95.0
COVERAGE_PROFILE   := coverage.out
COVERAGE_TOTAL     := coverage.total

.PHONY: build test test-race coverage lint lint-golangci lint-vet lint-gosec lint-vuln lint-arch clean

## build — goreleaser: binary matrix (linux/darwin/windows × amd64/arm64) into dist/
## (B01/B02). goreleaser embeds build metadata (appName/appVersion/appCommitHash/
## appTimestamp) via ldflags and applies SNAPSHOT versioning for non-tag/master
## builds (B02/N43).
build:
	goreleaser release --snapshot --clean

## test — `go test -race` + coverage >= 95% gate (C01/C04GO); FAILS below threshold
test: test-race coverage
	@awk -v threshold="$(COVERAGE_THRESHOLD)" 'BEGIN{found=0} /^total:/ { gsub(/%/, "", $$3); cov = $$3 + 0; found = 1; if (cov < threshold) { print "ERROR: coverage " cov "% < " threshold "%" > "/dev/stderr"; exit 1 } } END{ if (!found) { print "ERROR: no coverage total line found" > "/dev/stderr"; exit 1 } }' "$(COVERAGE_TOTAL)"
	@echo "OK: coverage >= $(COVERAGE_THRESHOLD)%"

test-race:
	go test -race ./...

coverage:
	go test -coverprofile="$(COVERAGE_PROFILE)" ./...
	go tool cover -func="$(COVERAGE_PROFILE)" | tail -n 1 > "$(COVERAGE_TOTAL)"
	@cat "$(COVERAGE_TOTAL)"

## lint — all linters (C03GO/C05GO/C06GO/C07GO)
lint: lint-golangci lint-vet lint-gosec lint-vuln lint-arch

lint-golangci:
	golangci-lint run ./...

lint-vet:
	go vet ./...

## gosec enabled at v2.30.0 (C05GO) — compatible with Go 1.27.4
lint-gosec:
	gosec -quiet ./...

# govulncheck vulnerability database URL. The canonical DB is
# https://vuln.go.dev. It can be overridden for restricted networks or mirrors
# (e.g. `make lint GOVULNDB=https://<reachable-vulndb-mirror>`); govulncheck's
# `-db` flag must point at a database serving the vuln DB API schema.
GOVULNDB ?= https://vuln.go.dev

lint-vuln:
	govulncheck -db="$(GOVULNDB)" ./...

lint-arch:
	go-arch-lint check

clean:
	rm -rf dist coverage.out coverage.total
