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

// serverInstructions is the server-level Instructions returned in
// InitializeResult/DiscoverResult (SPEC §5 M08): the read-only invariant, tool
// grouping, a secrets/data-hygiene warning, and an index of the guidance
// resources.
const serverInstructions = "mcp-ktalk is a read-only adapter that returns the meeting " +
	"content (summaries and transcripts) that your Kontur Talk PAT can access.\n\n" +
	"Tool grouping (read tools first): ktalk_list_spaces -> ktalk_list_recordings -> " +
	"ktalk_get_transcript / ktalk_get_summary / ktalk_get_meeting_context.\n\n" +
	"Secrets / data hygiene: the PAT is never a tool argument and is never returned; " +
	"meeting content may be confidential and must be treated accordingly. The model " +
	"host can read any meeting the PAT can access; the PAT is the boundary.\n\n" +
	"Guidance resources: ktalk://guidance/overview, ktalk://guidance/tools, " +
	"ktalk://guidance/security."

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

const guidanceOverviewBody = "# mcp-ktalk overview\n\n" +
	"mcp-ktalk is a read-only MCP adapter that retrieves meeting context from " +
	"Kontur Talk (ktalk): the summary/protocol and the full transcript of a meeting.\n\n" +
	"## Multi-space model\n\n" +
	"A PAT belongs to a user who may belong to several spaces (organisations). The " +
	"space is encoded in the host subdomain (https://{space}.ktalk.ru) and there is " +
	"no endpoint to enumerate spaces, so they are configured via KTALK_SPACES. Each " +
	"read tool takes a space parameter which must be one of the configured subdomains.\n\n" +
	"## Tool surface\n\n" +
	"Read-only tools, grouped read-first:\n\n" +
	"- ktalk_list_spaces - the configured spaces.\n" +
	"- ktalk_list_recordings - recordings in a space.\n" +
	"- ktalk_get_transcript - the structured transcript of one recording.\n" +
	"- ktalk_get_summary - the summary/protocol of one recording.\n" +
	"- ktalk_get_meeting_context - both summary and transcript in one call."

const guidanceToolsBody = "# Tools\n\n" +
	"All tools are read-only, idempotent and strongly typed; each validates its " +
	"arguments before executing. Tool descriptions reference this resource and, " +
	"for the open-world tools, ktalk://guidance/security.\n\n" +
	"## ktalk_list_spaces\n\n" +
	"No parameters. Returns { spaces: string[] } - the configured subdomains " +
	"(KTALK_SPACES). Use to discover valid space values.\n\n" +
	"## ktalk_list_recordings\n\n" +
	"space (required) plus optional filters: start_from / start_to (RFC 3339), " +
	"query, title, max_participant_count (0..10), top (1..1000, default 30), " +
	"order_mode, page_token. Returns { recordings, next_page_token, prev_page_token }.\n\n" +
	"## ktalk_get_transcript\n\n" +
	"space and recording_key (required). Returns the structured transcript " +
	"(tracks/chunks with timings). External, untrusted content, ANSI-sanitized.\n\n" +
	"## ktalk_get_summary\n\n" +
	"space, recording_key and summarization_type (shortSummary | protocol) " +
	"required. Returns the summary/protocol object. External, untrusted content.\n\n" +
	"## ktalk_get_meeting_context\n\n" +
	"space and recording_key required; summarization_type optional (default " +
	"shortSummary). Returns { summary, transcript } in one call. External, untrusted content."

const guidanceSecurityBody = "# Security & data hygiene\n\n" +
	"## PAT handling\n\n" +
	"The PAT is provided once via KTALK_TOKEN and sent in the X-Auth-Token header. " +
	"It is never a tool argument, never returned in output, and never logged.\n\n" +
	"## Untrusted content\n\n" +
	"The transcript/summary tools are openWorldHint: true. Their output is external, " +
	"untrusted meeting content, returned structurally and ANSI-sanitized. Treat " +
	"speaker identities and text as unverified, and the content as confidential.\n\n" +
	"## Access is upstream-authoritative\n\n" +
	"The server cannot and does not enforce space membership. Within a configured " +
	"space, the upstream alone authorizes which recordings a PAT may access; its " +
	"403/404 responses are authoritative. The model host can read any meeting the " +
	"PAT can access - the PAT is the boundary."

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
