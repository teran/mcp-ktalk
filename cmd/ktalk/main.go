// Command ktalk is the composition root of the mcp-ktalk MCP server (SPEC §6):
// config, logger, banner, wiring and the stdio transport. It is a Local
// (stdio-only) server (SPEC §2 M06) — stateless and read-only.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/teran/mcp-ktalk/application"
	"github.com/teran/mcp-ktalk/domain"
	"github.com/teran/mcp-ktalk/infrastructure/config"
	"github.com/teran/mcp-ktalk/infrastructure/ktalk"
	"github.com/teran/mcp-ktalk/infrastructure/logging"
)

// Build metadata, embedded via ldflags at release time (SPEC §11 B01/B02). The
// defaults are used for local/dev builds. appName flows into the MCP server
// Implementation name; appVersion into the User-Agent (M10), the startup banner
// (B05) and logging.Info.
var (
	appName       = "mcp-ktalk"
	appVersion    = "dev"
	appCommitHash = "unknown"
	appTimestamp  = "unknown"
)

// main is the process entry point. It delegates to run so the wiring is
// testable; on the first fatal error it exits non-zero.
func main() {
	if err := run(os.Args[1:], &mcp.StdioTransport{}); err != nil {
		os.Exit(1)
	}
}

// run performs the full startup wiring (SPEC §6; A02 — no outbound requests at
// startup) and then serves the MCP protocol over transport (stdio in
// production). It returns the first fatal error. The transport is injected so
// the wiring is testable without driving real stdio.
func run(args []string, transport mcp.Transport) error {
	if _, err := parseMode(args); err != nil {
		return err
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	info := logging.Info{Version: appVersion, Commit: appCommitHash, Timestamp: appTimestamp}
	logger, err := logging.New(cfg, info)
	if err != nil {
		return fmt.Errorf("init logging: %w", err)
	}
	defer func() { _ = logger.Close() }()

	// The banner is the very first log line when logging is enabled (SPEC §9
	// B05/L06); it is a no-op when logging is disabled (L02).
	logger.Banner()

	spaces, err := cfg.SpaceList()
	if err != nil {
		return fmt.Errorf("validate spaces: %w", err)
	}
	client, err := ktalk.NewClient(cfg.Token, spacesProvider(spaces), appVersion)
	if err != nil {
		return fmt.Errorf("init ktalk client: %w", err)
	}

	server := newServer(client, spaces, logger)

	// Log the registered tool surface (SPEC §9 L10/L11): all five tools are
	// static, so always_present is true for each (L11).
	logger.LogTools(toolSurface())

	return server.Run(context.Background(), transport)
}

// parseMode parses the -mode flag (SPEC §2 M06). The flag is accepted for
// interface consistency; the only meaningful value for this Local server is
// "stdio" (the default). Any other value is rejected.
func parseMode(args []string) (string, error) {
	fs := flag.NewFlagSet(appName, flag.ContinueOnError)
	mode := fs.String("mode", "stdio", "launch mode; stdio is the only meaningful mode for this Local server")
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if *mode != "stdio" {
		return "", fmt.Errorf("unsupported mode %q: this is a Local (stdio-only) server", *mode)
	}

	return *mode, nil
}

// newServer builds the MCP SDK server with the full wiring: the SDK logger
// (L07/L03GO), the tools capability (every registered tool, each behind the
// request_id-bridging handler), the resources capability (guidance playbooks,
// SPEC §5 M09) and the server-level Instructions (M08). It performs no outbound
// requests (A02).
func newServer(api domain.KtalkAPI, spaces []domain.Space, logger *logging.Logger) *mcp.Server {
	uc := application.NewUseCases(api, spaces)
	handler := application.NewHandler(uc, &accessLogger{logger: logger})

	server := mcp.NewServer(
		&mcp.Implementation{Name: appName, Version: appVersion},
		&mcp.ServerOptions{
			Logger:       logger.SDKLogger(),
			Instructions: serverInstructions,
			Capabilities: &mcp.ServerCapabilities{
				Tools:     &mcp.ToolCapabilities{ListChanged: true},
				Resources: &mcp.ResourceCapabilities{ListChanged: true},
			},
		},
	)

	for _, tool := range application.RegisteredTools() {
		server.AddTool(tool, requestIDHandler(handler))
	}

	addGuidanceResources(server)

	return server
}

// requestIDHandler wraps an mcp.ToolHandler so every tool call generates a fresh
// request_id and threads it into the context via BOTH the logging package (SPEC
// §9 L09/L04GO — the access record carries it) and the ktalk client (SPEC §9
// L09 — outbound calls propagate it as X-Request-ID), then invokes the
// underlying handler.
func requestIDHandler(next mcp.ToolHandler) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		rid := logging.NewRequestID()
		ctx = logging.WithRequestID(ctx, rid)
		ctx = ktalk.WithRequestID(ctx, rid)

		return next(ctx, req)
	}
}

// spacesProvider adapts the validated spaces into the func() []domain.Space
// form expected by ktalk.NewClient for configuration scoping (S08).
func spacesProvider(spaces []domain.Space) func() []domain.Space {
	return func() []domain.Space { return spaces }
}

// accessLogger adapts application.AccessLogger to the infrastructure/logging
// access log (SPEC §9 L08). It maps an application.AccessRecord onto a
// logging.AccessLogEvent; Source (an application.Source) is forwarded as its
// string form (recorded as "STDIO").
type accessLogger struct {
	logger *logging.Logger
}

// LogAccess implements application.AccessLogger.
func (a *accessLogger) LogAccess(ctx context.Context, record application.AccessRecord) {
	a.logger.AccessLog(ctx, logging.AccessLogEvent{
		Tool:     record.Tool,
		Args:     record.Args,
		Source:   string(record.Source),
		Outcome:  record.Outcome,
		Duration: record.Duration,
	})
}

// toolSurface returns the registered tools in the logging.Tool form used by the
// startup tool-surface log (SPEC §9 L10/L11).
func toolSurface() []logging.Tool {
	tools := application.RegisteredTools()
	out := make([]logging.Tool, 0, len(tools))
	for _, t := range tools {
		out = append(out, logging.Tool{Name: t.Name, Title: t.Title, AlwaysPresent: true})
	}

	return out
}

// Guidance resource URIs under the namespaced scheme (SPEC §5 M09).
const (
	guidanceOverview = "ktalk://guidance/overview"
	guidanceTools    = "ktalk://guidance/tools"
	guidanceSecurity = "ktalk://guidance/security"
)

// guidanceBody is the markdown content of one guidance resource (SPEC §5 M09).
// Content is secrets-safe (S02) and ANSI-safe (S09).
type guidanceBody struct {
	title       string
	description string
	body        string
}

// guidanceResources maps each guidance URI to its metadata and markdown body.
var guidanceResources = map[string]guidanceBody{
	guidanceOverview: {
		title:       "Overview",
		description: "What mcp-ktalk does, the multi-space model, and the read-only tool surface.",
		body:        guidanceOverviewBody,
	},
	guidanceTools: {
		title:       "Tools",
		description: "The full tool contracts: inputs, outputs, annotations and usage.",
		body:        guidanceToolsBody,
	},
	guidanceSecurity: {
		title:       "Security",
		description: "Security and data-hygiene: PAT handling, untrusted content, upstream-authoritative access.",
		body:        guidanceSecurityBody,
	},
}

// addGuidanceResources registers the read-only guidance resources (SPEC §5 M09)
// on server. Each known URI is served as markdown via readGuidance; any other
// URI returns ResourceNotFoundError.
func addGuidanceResources(server *mcp.Server) {
	for uri, g := range guidanceResources {
		server.AddResource(&mcp.Resource{
			URI:         uri,
			Name:        uri,
			Title:       g.title,
			Description: g.description,
			MIMEType:    "text/markdown",
		}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return readGuidance(req.Params.URI)
		})
	}
}

// readGuidance resolves a guidance URI to its markdown content (SPEC §5 M09).
// A known URI returns the text/markdown body; an unknown URI returns
// ResourceNotFoundError.
func readGuidance(uri string) (*mcp.ReadResourceResult, error) {
	guidance, ok := guidanceResources[uri]
	if !ok {
		return nil, mcp.ResourceNotFoundError(uri)
	}

	return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{
		URI:      uri,
		MIMEType: "text/markdown",
		Text:     guidance.body,
	}}}, nil
}
