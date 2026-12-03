package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/teran/mcp-ktalk/application"
	"github.com/teran/mcp-ktalk/domain"
	"github.com/teran/mcp-ktalk/infrastructure/config"
	"github.com/teran/mcp-ktalk/infrastructure/ktalk"
	"github.com/teran/mcp-ktalk/infrastructure/logging"
)

// fakeAPI is a minimal domain.KtalkAPI stub so newServer can build use cases
// without touching the network.
type fakeAPI struct{}

func (fakeAPI) ListRecordings(
	context.Context, domain.Space, domain.ListRecordingsFilter,
) (domain.RecordingList, error) {
	return domain.RecordingList{}, nil
}

func (fakeAPI) GetTranscript(context.Context, domain.Space, string) (domain.Transcript, error) {
	return domain.Transcript{}, nil
}

func (fakeAPI) GetSummary(
	context.Context, domain.Space, string, domain.SummarizationType,
) (domain.Summary, error) {
	return domain.Summary{}, nil
}

func (fakeAPI) SearchUsers(context.Context, domain.Space, domain.SearchUsersFilter) (domain.UserList, error) {
	return domain.UserList{}, nil
}

var _ domain.KtalkAPI = fakeAPI{}

// disabledLogger builds a no-op logging.Logger (logging disabled, L02).
func disabledLogger(t *testing.T) *logging.Logger {
	t.Helper()
	logger, err := logging.New(config.Config{Token: "talkusr.x"}, logging.Info{Version: appVersion})
	if err != nil {
		t.Fatalf("logging.New: %v", err)
	}
	t.Cleanup(func() { _ = logger.Close() })

	return logger
}

// connectServer wires an in-memory client to the server (mirrors the
// application test helper).
func connectServer(t *testing.T, server *mcp.Server) *mcp.ClientSession {
	t.Helper()
	srvTransport, cliTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), srvTransport, nil); err != nil {
		t.Fatalf("server.Connect: %v", err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "v0.0.1"}, nil)
	sess, err := client.Connect(context.Background(), cliTransport, nil)
	if err != nil {
		t.Fatalf("client.Connect: %v", err)
	}
	t.Cleanup(func() { _ = sess.Close() })

	return sess
}

// restoreEnv restores key to its prior value (used to truly unset KTALK_TOKEN so
// config.Load's required-missing path is exercised; t.Setenv cannot unset).
func restoreEnv(key, old string, had bool) {
	if had {
		os.Setenv(key, old)
	} else {
		os.Unsetenv(key)
	}
}

func TestNewServer_RegistersFiveTools(t *testing.T) {
	server := newServer(fakeAPI{}, []domain.Space{"acme"}, disabledLogger(t))
	sess := connectServer(t, server)

	count := 0
	names := map[string]bool{}
	for tool, err := range sess.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatalf("Tools iteration: %v", err)
		}
		count++
		names[tool.Name] = true
	}
	if count != 6 {
		t.Fatalf("registered %d tools, want 6", count)
	}
	want := []string{
		application.ToolListSpaces,
		application.ToolListRecordings,
		application.ToolGetTranscript,
		application.ToolGetSummary,
		application.ToolGetMeetingContext,
		application.ToolSearchUsers,
	}
	for _, n := range want {
		if !names[n] {
			t.Errorf("missing tool %q", n)
		}
	}
}

func TestNewServer_InstructionsPresent(t *testing.T) {
	server := newServer(fakeAPI{}, []domain.Space{"acme"}, disabledLogger(t))
	sess := connectServer(t, server)

	instr := sess.InitializeResult().Instructions
	if !strings.Contains(instr, "read-only adapter") {
		t.Errorf("instructions missing invariant, got: %q", instr)
	}
	if !strings.Contains(instr, "ktalk://guidance/security") {
		t.Errorf("instructions missing guidance index, got: %q", instr)
	}
}

func TestNewServer_ResourcesServed(t *testing.T) {
	server := newServer(fakeAPI{}, []domain.Space{"acme"}, disabledLogger(t))
	sess := connectServer(t, server)

	// List the three guidance resources.
	uris := map[string]bool{}
	for res, err := range sess.Resources(context.Background(), nil) {
		if err != nil {
			t.Fatalf("Resources iteration: %v", err)
		}
		uris[res.URI] = true
	}
	for _, uri := range []string{guidanceOverview, guidanceTools, guidanceSecurity} {
		if !uris[uri] {
			t.Errorf("missing resource %q", uri)
		}
	}

	// Read each known URI and assert markdown body.
	for _, uri := range []string{guidanceOverview, guidanceTools, guidanceSecurity} {
		res, err := sess.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: uri})
		if err != nil {
			t.Fatalf("ReadResource(%s): %v", uri, err)
		}
		if len(res.Contents) != 1 || res.Contents[0].Text == "" {
			t.Fatalf("ReadResource(%s): empty content", uri)
		}
		if res.Contents[0].MIMEType != "text/markdown" {
			t.Errorf("ReadResource(%s): mime = %q, want text/markdown", uri, res.Contents[0].MIMEType)
		}
	}
}

func TestNewServer_ResourceNotFound(t *testing.T) {
	server := newServer(fakeAPI{}, []domain.Space{"acme"}, disabledLogger(t))
	sess := connectServer(t, server)

	_, err := sess.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: "ktalk://guidance/bogus"})
	if err == nil {
		t.Fatal("expected not-found error for unknown URI")
	}
}

func TestReadGuidance_KnownAndUnknown(t *testing.T) {
	res, err := readGuidance(guidanceOverview)
	if err != nil {
		t.Fatalf("readGuidance(known): %v", err)
	}
	if len(res.Contents) != 1 || res.Contents[0].Text == "" {
		t.Fatalf("known resource returned empty content")
	}
	if res.Contents[0].MIMEType != "text/markdown" {
		t.Errorf("mime = %q, want text/markdown", res.Contents[0].MIMEType)
	}

	if _, err := readGuidance("ktalk://guidance/nope"); err == nil {
		t.Fatal("expected not-found error for unknown URI")
	}
}

func TestRequestIDHandler_ThreadsRequestID(t *testing.T) {
	var logID, ktalkID string
	inner := func(ctx context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		logID = logging.RequestIDFromContext(ctx)
		ktalkID = ktalk.RequestIDFromContext(ctx)

		return &mcp.CallToolResult{}, nil
	}

	wrapped := requestIDHandler(inner)
	res, err := wrapped(context.Background(), &mcp.CallToolRequest{})
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
	if res == nil {
		t.Fatal("expected non-nil result")
	}
	if logID == "" {
		t.Error("logging request_id not threaded")
	}
	if ktalkID == "" {
		t.Error("ktalk request_id not threaded")
	}
	if logID != ktalkID {
		t.Errorf("request_id mismatch: logging=%q ktalk=%q", logID, ktalkID)
	}
}

func TestAccessLogger_MapsRecord(t *testing.T) {
	logFile := filepath.Join(t.TempDir(), "mcp-ktalk.log")
	cfg := config.Config{Token: "talkusr.x", LogLevel: "info", LogFilename: logFile, LogFormat: "json"}
	logger, err := logging.New(cfg, logging.Info{Version: appVersion})
	if err != nil {
		t.Fatalf("logging.New: %v", err)
	}
	defer func() { _ = logger.Close() }()

	adapter := &accessLogger{logger: logger}
	adapter.LogAccess(context.Background(), application.AccessRecord{
		Tool:    application.ToolListSpaces,
		Args:    map[string]any{"space": "acme"},
		Source:  application.SourceStdio,
		Outcome: "ok",
	})

	b, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	line := string(b)
	for _, want := range []string{
		`"tool":"ktalk_list_spaces"`,
		`"source":"STDIO"`,
		`"outcome":"ok"`,
		`"args":"{\"space\":\"acme\"}"`,
	} {
		if !strings.Contains(line, want) {
			t.Errorf("access log missing %q in: %s", want, line)
		}
	}
}

func TestAccessLogger_DisabledNoPanic(t *testing.T) {
	adapter := &accessLogger{logger: disabledLogger(t)}
	adapter.LogAccess(context.Background(), application.AccessRecord{Tool: application.ToolListSpaces, Outcome: "ok"})
}

func TestToolSurface_AlwaysPresent(t *testing.T) {
	tools := toolSurface()
	if len(tools) != 6 {
		t.Fatalf("toolSurface returned %d, want 6", len(tools))
	}
	for _, tool := range tools {
		if !tool.AlwaysPresent {
			t.Errorf("tool %q not always_present", tool.Name)
		}
	}
}

func TestSpacesProvider(t *testing.T) {
	p := spacesProvider([]domain.Space{"acme", "globex"})
	got := p()
	if len(got) != 2 || got[0] != "acme" || got[1] != "globex" {
		t.Fatalf("spacesProvider returned %v", got)
	}
}

func TestParseMode_DefaultAndValid(t *testing.T) {
	mode, err := parseMode(nil)
	if err != nil || mode != "stdio" {
		t.Fatalf("parseMode(nil) = %q, %v; want stdio, nil", mode, err)
	}
	mode, err = parseMode([]string{"-mode", "stdio"})
	if err != nil || mode != "stdio" {
		t.Fatalf("parseMode(-mode stdio) = %q, %v", mode, err)
	}
}

func TestParseMode_RejectsNonStdio(t *testing.T) {
	if _, err := parseMode([]string{"-mode", "http"}); err == nil {
		t.Fatal("expected error for non-stdio mode")
	}
}

func TestParseMode_UnknownFlag(t *testing.T) {
	if _, err := parseMode([]string{"-bogus"}); err == nil {
		t.Fatal("expected error for unknown flag")
	}
}

func TestRun_InvalidMode(t *testing.T) {
	if err := run([]string{"-mode", "http"}, nil); err == nil {
		t.Fatal("expected error for non-stdio mode")
	}
}

func TestRun_MissingToken(t *testing.T) {
	old, had := os.LookupEnv("KTALK_TOKEN")
	os.Unsetenv("KTALK_TOKEN")
	t.Cleanup(func() { restoreEnv("KTALK_TOKEN", old, had) })
	t.Setenv("KTALK_SPACES", "acme")

	if err := run([]string{}, nil); err == nil {
		t.Fatal("expected error when KTALK_TOKEN is missing")
	}
}

func TestRun_InvalidLogLevel(t *testing.T) {
	t.Setenv("KTALK_TOKEN", "talkusr.x")
	t.Setenv("KTALK_SPACES", "acme")
	t.Setenv("LOG_LEVEL", "bogus")

	if err := run([]string{}, nil); err == nil {
		t.Fatal("expected error for invalid LOG_LEVEL")
	}
}

func TestRun_InvalidSpace(t *testing.T) {
	t.Setenv("KTALK_TOKEN", "talkusr.x")
	t.Setenv("KTALK_SPACES", "UPPER")

	if err := run([]string{}, nil); err == nil {
		t.Fatal("expected error for invalid KTALK_SPACES")
	}
}

func TestRun_KtalkClientError(t *testing.T) {
	prev := appVersion
	appVersion = ""
	defer func() { appVersion = prev }()

	t.Setenv("KTALK_TOKEN", "talkusr.x")
	t.Setenv("KTALK_SPACES", "acme")

	if err := run([]string{}, nil); err == nil {
		t.Fatal("expected error from ktalk.NewClient with empty app version")
	}
}

// TestRun_EndToEnd drives run() to completion over an in-memory transport with
// logging enabled, verifying the banner and the tool-surface log are emitted
// (SPEC §9 B05/L10).
func TestRun_EndToEnd(t *testing.T) {
	logFile := filepath.Join(t.TempDir(), "mcp-ktalk.log")
	t.Setenv("KTALK_TOKEN", "talkusr.x")
	t.Setenv("KTALK_SPACES", "acme")
	t.Setenv("LOG_LEVEL", "info")
	t.Setenv("LOG_FILENAME", logFile)

	srvTransport, cliTransport := mcp.NewInMemoryTransports()
	clientErr := make(chan error, 1)
	go func() {
		client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "v0.0.1"}, nil)
		sess, err := client.Connect(context.Background(), cliTransport, nil)
		if err != nil {
			clientErr <- err

			return
		}
		sess.Close()
		clientErr <- nil
	}()

	if err := run([]string{}, srvTransport); err != nil {
		t.Fatalf("run: %v", err)
	}
	if err := <-clientErr; err != nil {
		t.Fatalf("client: %v", err)
	}

	b, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	logs := string(b)
	if !strings.Contains(logs, "Starting mcp-ktalk/dev") {
		t.Errorf("banner missing: %s", logs)
	}
	if !strings.Contains(logs, "registered tool") {
		t.Errorf("tool-surface log missing: %s", logs)
	}
}
