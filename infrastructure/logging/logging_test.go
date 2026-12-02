package logging

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/teran/mcp-ktalk/infrastructure/config"
)

func testInfo() Info {
	return Info{Version: "1.0.0", Commit: "abc123", Timestamp: "2026-01-01T00:00:00Z"}
}

// newEnabled returns an enabled logger writing to a fresh temp file and the
// file's path. mutate may tweak cfg before New.
func newEnabled(t *testing.T, mutate func(*config.Config)) (*Logger, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "access.log")
	cfg := config.Config{
		Token:       "talkusr.test",
		LogLevel:    "info",
		LogFilename: path,
		LogFormat:   "text",
	}
	if mutate != nil {
		mutate(&cfg)
	}
	logger, err := New(cfg, testInfo())
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	t.Cleanup(func() { _ = logger.Close() })

	return logger, path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error: %v", path, err)
	}

	return string(b)
}

func TestNewDisabledWritesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "access.log")
	logger, err := New(config.Config{Token: "t", LogLevel: "", LogFilename: path}, testInfo())
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	if logger.Enabled() {
		t.Fatal("Enabled() = true, want false for unset LOG_LEVEL")
	}
	// nothing may create the file
	logger.AccessLog(context.Background(), AccessLogEvent{Tool: "t", Args: map[string]any{"x": 1}})
	logger.Banner()
	logger.LogTools([]Tool{{Name: "t"}})
	logger.SDKLogger().Info("should not be written")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("log file %s should not exist when logging disabled, stat err=%v", path, err)
	}
	if err := logger.Close(); err != nil {
		t.Fatalf("Close() on disabled logger: %v", err)
	}
}

func TestNewEnabledCreatesFileChmod600(t *testing.T) {
	logger, path := newEnabled(t, nil)
	if !logger.Enabled() {
		t.Fatal("Enabled() = false, want true")
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Fatalf("file mode = %o, want 600", perm)
	}
	_ = logger
}

func TestNewInvalidLogLevel(t *testing.T) {
	_, err := New(config.Config{
		Token: "t", LogLevel: "bogus",
		LogFilename: filepath.Join(t.TempDir(), "x.log"),
	}, testInfo())
	if err == nil {
		t.Fatal("New() with invalid LOG_LEVEL: expected error, got nil")
	}
}

func TestAccessLogRedactsSecretAndThreadsRequestID(t *testing.T) {
	logger, path := newEnabled(t, nil)
	const secret = "talkusr.supersecretpat"
	args := map[string]any{
		"space":      "acme",
		"auth_token": config.Config{Token: secret, Spaces: nil},
	}
	ctx := WithRequestID(context.Background(), "req-123")
	logger.AccessLog(ctx, AccessLogEvent{
		Tool:     "ktalk_get_transcript",
		Args:     args,
		Source:   "STDIO",
		Outcome:  "ok",
		Duration: 1500 * time.Microsecond,
	})
	_ = logger.Close()
	out := readFile(t, path)

	if strings.Contains(out, secret) {
		t.Fatalf("access log leaked secret %q:\n%s", secret, out)
	}
	if !strings.Contains(out, "[REDACTED]") {
		t.Fatalf("access log missing [REDACTED]:\n%s", out)
	}
	if !strings.Contains(out, "req-123") {
		t.Fatalf("access log missing request_id:\n%s", out)
	}
	if !strings.Contains(out, "ktalk_get_transcript") {
		t.Fatalf("access log missing tool:\n%s", out)
	}
	if !strings.Contains(out, "outcome=ok") {
		t.Fatalf("access log missing outcome:\n%s", out)
	}
	if !strings.Contains(out, "1.5ms") {
		t.Fatalf("access log missing duration:\n%s", out)
	}
	if !strings.Contains(out, "STDIO") {
		t.Fatalf("access log missing source:\n%s", out)
	}
}

func TestAccessLogUnserializableArgs(t *testing.T) {
	lg, path := newEnabled(t, nil)
	lg.AccessLog(context.Background(), AccessLogEvent{
		Tool: "t", Args: func() {}, Source: "STDIO", Outcome: "ok", Duration: time.Millisecond,
	})
	_ = lg.Close()
	if !strings.Contains(readFile(t, path), "unserializable") {
		t.Fatalf("access log missing [unserializable] marker")
	}
}

func TestSDKLoggerForwardsToLogrus(t *testing.T) {
	lg, path := newEnabled(t, nil)
	lg.SDKLogger().Info("hello sdk world")
	_ = lg.Close()
	if !strings.Contains(readFile(t, path), "hello sdk world") {
		t.Fatalf("slog record not forwarded into logrus file")
	}
}

func TestSDKLoggerDisabledDiscards(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.log")
	lg, err := New(config.Config{Token: "t", LogLevel: "", LogFilename: path}, testInfo())
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	lg.SDKLogger().Info("must not be written")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("disabled SDK logger wrote a file")
	}
}

func TestSDKLoggerLevelFiltering(t *testing.T) {
	lg, path := newEnabled(t, nil) // level=info
	sdk := lg.SDKLogger()
	sdk.Debug("debug-should-be-filtered")
	_ = lg.Close()
	if strings.Contains(readFile(t, path), "debug-should-be-filtered") {
		t.Fatal("debug record passed through at info level")
	}
}

func TestSDKLoggerThreadsRequestIDFromContext(t *testing.T) {
	lg, path := newEnabled(t, nil)
	ctx := WithRequestID(context.Background(), "req-ctx-77")
	lg.SDKLogger().InfoContext(ctx, "sdk with request id")
	_ = lg.Close()
	if !strings.Contains(readFile(t, path), "req-ctx-77") {
		t.Fatalf("slog record missing request_id from context")
	}
}

func TestSDKLoggerWithAttrsAndGroup(t *testing.T) {
	lg, path := newEnabled(t, nil)
	sdk := lg.SDKLogger().With("key", "value").WithGroup("grp")
	sdk.Info("grouped")
	_ = lg.Close()
	out := readFile(t, path)
	if !strings.Contains(out, "grp.key=value") {
		t.Fatalf("WithAttrs/WithGroup fields missing:\n%s", out)
	}
}

func TestBanner(t *testing.T) {
	lg, path := newEnabled(t, nil)
	lg.Banner()
	_ = lg.Close()
	out := readFile(t, path)
	if !strings.Contains(out, "Starting mcp-ktalk/1.0.0") {
		t.Fatalf("banner missing version:\n%s", out)
	}
	if !strings.Contains(out, "commit: abc123") || !strings.Contains(out, "built at 2026-01-01T00:00:00Z") {
		t.Fatalf("banner missing build metadata:\n%s", out)
	}
}

func TestLogTools(t *testing.T) {
	lg, path := newEnabled(t, nil)
	lg.LogTools([]Tool{
		{Name: "ktalk_list_spaces", Title: "List spaces", AlwaysPresent: true},
		{Name: "ktalk_get_transcript", Title: "Get transcript", AlwaysPresent: true},
	})
	_ = lg.Close()
	out := readFile(t, path)
	if !strings.Contains(out, "ktalk_list_spaces") {
		t.Fatalf("tool surface missing name:\n%s", out)
	}
	if !strings.Contains(out, "always_present=true") {
		t.Fatalf("tool surface missing always_present:\n%s", out)
	}
}

func TestJSONFormat(t *testing.T) {
	lg, path := newEnabled(t, func(c *config.Config) { c.LogFormat = "json" })
	lg.AccessLog(context.Background(), AccessLogEvent{
		Tool: "t", Args: map[string]any{"a": 1}, Source: "STDIO", Outcome: "ok",
		Duration: time.Millisecond,
	})
	_ = lg.Close()
	out := readFile(t, path)
	line := strings.TrimSpace(out)
	if !strings.HasPrefix(line, "{") || !strings.HasSuffix(line, "}") {
		t.Fatalf("json format not a single JSON object:\n%s", out)
	}
	if !strings.Contains(out, `"level":"info"`) || !strings.Contains(out, `"msg":"tool call"`) {
		t.Fatalf("json log missing level/msg:\n%s", out)
	}
}

func TestRequestIDContextRoundTrip(t *testing.T) {
	ctx := WithRequestID(context.Background(), "abc")
	if got := RequestIDFromContext(ctx); got != "abc" {
		t.Fatalf("RequestIDFromContext = %q, want abc", got)
	}
	if got := RequestIDFromContext(context.Background()); got != "" {
		t.Fatalf("RequestIDFromContext(empty) = %q, want empty", got)
	}
}

func TestNewRequestID(t *testing.T) {
	requestID := NewRequestID()
	if requestID == "" {
		t.Fatal("NewRequestID() empty")
	}
	if !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(requestID) {
		t.Fatalf("NewRequestID() = %q, want 16 hex chars", requestID)
	}
	if b := NewRequestID(); requestID == b {
		t.Fatal("two NewRequestID() calls produced the same id")
	}
}

func TestNewContext(t *testing.T) {
	ctx := NewContext(context.Background())
	if id := RequestIDFromContext(ctx); id == "" {
		t.Fatal("NewContext did not thread a request_id")
	}
}

func TestEntryWithRequestIDField(t *testing.T) {
	lg, path := newEnabled(t, nil)
	lg.Entry(WithRequestID(context.Background(), "direct-99")).Info("direct entry log")
	_ = lg.Close()
	if !strings.Contains(readFile(t, path), "direct-99") {
		t.Fatalf("Entry(ctx) did not thread request_id")
	}
}

func TestSDKLoggerAllLevels(t *testing.T) {
	// level=debug so every slog level writes through
	logger, path := newEnabled(t, func(c *config.Config) { c.LogLevel = "debug" })
	sdk := logger.SDKLogger()
	sdk.Log(context.Background(), slog.LevelDebug, "dbg-msg")
	sdk.Log(context.Background(), slog.LevelInfo, "inf-msg")
	sdk.Log(context.Background(), slog.LevelWarn, "wrn-msg")
	sdk.Log(context.Background(), slog.LevelError, "err-msg")
	_ = logger.Close()
	out := readFile(t, path)
	for _, want := range []string{"dbg-msg", "inf-msg", "wrn-msg", "err-msg"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log missing %q:\n%s", want, out)
		}
	}
}

func TestNewOpenFileError(t *testing.T) {
	// parent directory does not exist => os.OpenFile fails
	badPath := filepath.Join(t.TempDir(), "no", "such", "dir", "x.log")
	_, err := New(config.Config{Token: "t", LogLevel: "info", LogFilename: badPath}, testInfo())
	if err == nil {
		t.Fatal("New() with uncreatable LogFilename: expected error, got nil")
	}
}

type failReader struct{}

func (failReader) Read([]byte) (int, error) { return 0, errors.New("no entropy") }

func TestNewRequestIDFallback(t *testing.T) {
	orig := cryptoRand
	cryptoRand = failReader{}
	t.Cleanup(func() { cryptoRand = orig })
	id := NewRequestID()
	if id == "" {
		t.Fatal("NewRequestID() fallback returned empty id")
	}
}

func TestSDKLoggerPerCallAttrs(t *testing.T) {
	lg, path := newEnabled(t, nil)
	lg.SDKLogger().InfoContext(context.Background(), "attr msg", "extra", "val")
	_ = lg.Close()
	if !strings.Contains(readFile(t, path), "extra=val") {
		t.Fatalf("per-call slog attr not forwarded:\n%s", readFile(t, path))
	}
}

func TestNewChmodError(t *testing.T) {
	orig := chmodFile
	chmodFile = func(string, os.FileMode) error { return errors.New("chmod denied") }
	t.Cleanup(func() { chmodFile = orig })
	_, err := New(config.Config{
		Token: "t", LogLevel: "info",
		LogFilename: filepath.Join(t.TempDir(), "x.log"),
	}, testInfo())
	if err == nil {
		t.Fatal("New() with failing chmod: expected error, got nil")
	}
}
