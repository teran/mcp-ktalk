// Package logging builds the server's logrus logger from config.Config and
// build metadata, satisfying the SPEC §9 logging contracts (L01–L11, L01GO–
// L05GO):
//
//   - Enablement (L02): unset LOG_LEVEL ⇒ logging disabled (no file, no records);
//     set ⇒ enabled at that level.
//   - Channel (L01/L01GO): logs go to LOG_FILENAME (chmod 600), never stdout
//     (which carries the MCP JSON-RPC protocol on stdio).
//   - Logger (L01GO/L04): logrus; LOG_FORMAT text|json.
//   - SDK wiring (L07/L03GO): the MCP Go SDK's slog logger is wired to logrus.
//   - Correlation (L09/L04GO): a request_id carried in context is threaded on
//     every record.
//   - Access log (L08/L03GO): per tool call, an info record with tool, redacted
//     args (S02), source, duration, outcome — never the PAT or meeting content.
//   - Startup banner (B05/L06) and tool-surface log (L10/L11).
//
// This package may import domain/infrastructure but NOT application or cmd
// (go-arch-lint, SPEC §6).
package logging

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/teran/mcp-ktalk/infrastructure/config"
	"github.com/teran/mcp-ktalk/infrastructure/redact"
)

// Info carries build metadata for the startup banner (SPEC §9 B05/L06), flowing
// the ldflags-embedded values from the composition root (B02).
type Info struct {
	Version   string
	Commit    string
	Timestamp string
}

// Tool describes one registered tool for the startup tool-surface log (SPEC §9
// L10/L11).
type Tool struct {
	Name          string
	Title         string
	AlwaysPresent bool
}

// AccessLogEvent is the per-tool-call access-log record (SPEC §9 L08).
type AccessLogEvent struct {
	Tool     string
	Args     any
	Source   string
	Outcome  string
	Duration time.Duration
}

// logFileMode is the file mode applied to the log file (SPEC §9 L01: chmod 600).
const logFileMode = 0o600

// requestIDByteLen is the number of random bytes backing a request id (16 hex chars).
const requestIDByteLen = 8

// Logger wraps the logrus logger. When logging is disabled it is a no-op: it
// holds no file handle, writes nothing, and Enabled() reports false.
type Logger struct {
	enabled   bool
	log       *logrus.Logger
	entry     *logrus.Entry
	file      *os.File
	version   string
	commit    string
	timestamp string
}

// New builds a Logger from cfg and build metadata. If logging is disabled
// (cfg.LoggingEnabled() == false) it returns a disabled no-op Logger with nil
// error and creates no file.
func New(cfg config.Config, info Info) (*Logger, error) {
	if !cfg.LoggingEnabled() {
		return &Logger{enabled: false, version: info.Version, commit: info.Commit, timestamp: info.Timestamp}, nil
	}

	logger := logrus.New()
	switch cfg.LogFormat {
	case "json":
		logger.SetFormatter(&logrus.JSONFormatter{})
	default:
		logger.SetFormatter(&logrus.TextFormatter{FullTimestamp: true})
	}

	lvl, err := logrus.ParseLevel(cfg.LogLevel)
	if err != nil {
		return nil, fmt.Errorf("logging: invalid LOG_LEVEL %q: %w", cfg.LogLevel, err)
	}
	logger.SetLevel(lvl)

	file, err := os.OpenFile(cfg.LogFilename, os.O_CREATE|os.O_WRONLY|os.O_APPEND, logFileMode)
	if err != nil {
		return nil, fmt.Errorf("logging: open %s: %w", cfg.LogFilename, err)
	}
	if err := chmodFile(cfg.LogFilename, logFileMode); err != nil {
		_ = file.Close()

		return nil, fmt.Errorf("logging: chmod %s: %w", cfg.LogFilename, err)
	}
	logger.SetOutput(file)

	return &Logger{
		enabled:   true,
		log:       logger,
		entry:     logrus.NewEntry(logger),
		file:      file,
		version:   info.Version,
		commit:    info.Commit,
		timestamp: info.Timestamp,
	}, nil
}

// Enabled reports whether logging is active.
func (l *Logger) Enabled() bool { return l.enabled }

// Close flushes and closes the underlying log file. Safe to call on a disabled
// logger.
func (l *Logger) Close() error {
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil

	return err
}

// Banner emits the very first log line (SPEC §9 B05/L06).
func (l *Logger) Banner() {
	if !l.enabled {
		return
	}
	l.baseEntry().Infof("Starting mcp-ktalk/%s (commit: %s; built at %s)", l.version, l.commit, l.timestamp)
}

// baseEntry returns the entry with build-metadata fields attached.
func (l *Logger) baseEntry() *logrus.Entry {
	return l.entry.WithFields(logrus.Fields{
		"version":   l.version,
		"commit":    l.commit,
		"timestamp": l.timestamp,
	})
}

// SDKLogger returns a *slog.Logger wired to logrus for the MCP Go SDK's
// ServerOptions.Logger (SPEC §9 L07/L03GO). When logging is disabled it returns
// a discard logger so SDK events are dropped (no file is written).
func (l *Logger) SDKLogger() *slog.Logger {
	if !l.enabled {
		return slog.New(slog.DiscardHandler)
	}

	return slog.New(&slogToLogrus{entry: l.baseEntry().WithField("component", "sdk")})
}

// LogTools logs the registered tool surface (SPEC §9 L10/L11).
func (l *Logger) LogTools(tools []Tool) {
	if !l.enabled {
		return
	}
	for _, t := range tools {
		l.baseEntry().WithFields(logrus.Fields{
			"tool":           t.Name,
			"title":          t.Title,
			"always_present": t.AlwaysPresent,
		}).Info("registered tool")
	}
}

// AccessLog emits the per-tool-call access-log info record (SPEC §9 L08).
// Args are redacted via redact.Redact before serialization, so a secret:true
// PAT value never appears (SPEC §9 L05, V2, domain-N1).
func (l *Logger) AccessLog(ctx context.Context, event AccessLogEvent) {
	if !l.enabled {
		return
	}
	args := "[unserializable]"
	if b, err := json.Marshal(redact.Redact(event.Args)); err == nil {
		args = string(b)
	}
	l.Entry(ctx).WithFields(logrus.Fields{
		"tool":     event.Tool,
		"args":     args,
		"source":   event.Source,
		"outcome":  event.Outcome,
		"duration": event.Duration.String(),
	}).Info("tool call")
}

// chmodFile is an indirection over os.Chmod so the (rare) chmod-failure
// branch of New is testable without changing production behavior.
var chmodFile = os.Chmod

// Entry returns a logrus entry carrying the request_id from ctx (if any) plus
// the build-metadata fields, so every record is correlated (SPEC §9 L09).
func (l *Logger) Entry(ctx context.Context) *logrus.Entry {
	e := l.baseEntry()
	if id := RequestIDFromContext(ctx); id != "" {
		e = e.WithField("request_id", id)
	}

	return e
}

// ---- request_id correlation (SPEC §9 L09/L04GO) ----

type reqIDKey struct{}

// WithRequestID returns a copy of ctx carrying the given request id.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, reqIDKey{}, id)
}

// RequestIDFromContext returns the request id threaded in ctx, or "" if none.
func RequestIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(reqIDKey{}).(string)

	return id
}

// cryptoRand is the entropy source for NewRequestID. It is an indirection over
// crypto/rand.Reader so the (effectively impossible) failure fallback is
// testable without weakening production behavior.
var cryptoRand = rand.Reader

// NewRequestID generates a fresh random request id (16 hex chars). It falls
// back to a time-based id if the entropy source fails (effectively impossible).
func NewRequestID() string {
	buf := make([]byte, requestIDByteLen)
	if _, err := io.ReadFull(cryptoRand, buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}

	return hex.EncodeToString(buf)
}

// NewContext returns a copy of ctx with a fresh request id threaded in.
func NewContext(ctx context.Context) context.Context {
	return WithRequestID(ctx, NewRequestID())
}

// ---- slog → logrus forwarding handler (SPEC §9 L03GO) ----

// slogToLogrus is a slog.Handler that forwards slog records into logrus,
// threading the request_id from the record's context.
type slogToLogrus struct {
	entry *logrus.Entry
	attrs []slog.Attr
	group string
}

func (h *slogToLogrus) Enabled(_ context.Context, level slog.Level) bool {
	return h.entry.Logger.IsLevelEnabled(toLogrusLevel(level))
}

func (h *slogToLogrus) Handle(ctx context.Context, rec slog.Record) error {
	fields := logrus.Fields{}
	if id := RequestIDFromContext(ctx); id != "" {
		fields["request_id"] = id
	}
	for _, a := range h.attrs {
		fields[h.group+a.Key] = a.Value.Any()
	}
	rec.Attrs(func(a slog.Attr) bool {
		fields[a.Key] = a.Value.Any()

		return true
	})
	entry := h.entry.WithFields(fields)
	switch {
	case rec.Level <= slog.LevelDebug:
		entry.Debug(rec.Message)
	case rec.Level <= slog.LevelInfo:
		entry.Info(rec.Message)
	case rec.Level <= slog.LevelWarn:
		entry.Warn(rec.Message)
	default:
		entry.Error(rec.Message)
	}

	return nil
}

func (h *slogToLogrus) WithAttrs(attrs []slog.Attr) slog.Handler {
	merged := make([]slog.Attr, 0, len(h.attrs)+len(attrs))
	merged = append(merged, h.attrs...)
	merged = append(merged, attrs...)

	return &slogToLogrus{entry: h.entry, attrs: merged, group: h.group}
}

func (h *slogToLogrus) WithGroup(name string) slog.Handler {
	return &slogToLogrus{entry: h.entry, attrs: h.attrs, group: h.group + name + "."}
}

func toLogrusLevel(level slog.Level) logrus.Level {
	switch {
	case level <= slog.LevelDebug:
		return logrus.DebugLevel
	case level <= slog.LevelInfo:
		return logrus.InfoLevel
	case level <= slog.LevelWarn:
		return logrus.WarnLevel
	default:
		return logrus.ErrorLevel
	}
}
