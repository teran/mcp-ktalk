package config

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/teran/mcp-ktalk/domain"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"KTALK_TOKEN", "KTALK_SPACES", "LOG_LEVEL", "LOG_FILENAME", "LOG_FORMAT"} {
		if err := os.Unsetenv(k); err != nil {
			t.Fatalf("unset %s: %v", k, err)
		}
	}
}

func TestLoadAllFields(t *testing.T) {
	clearEnv(t)
	t.Setenv("KTALK_TOKEN", "talkusr.secretpat")
	t.Setenv("KTALK_SPACES", "acme,globex")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("LOG_FILENAME", "/tmp/ktalk-test.log")
	t.Setenv("LOG_FORMAT", "json")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.Token != "talkusr.secretpat" {
		t.Fatalf("Token = %q, want talkusr.secretpat", cfg.Token)
	}
	if len(cfg.Spaces) != 2 || cfg.Spaces[0] != "acme" || cfg.Spaces[1] != "globex" {
		t.Fatalf("Spaces = %v, want [acme globex]", cfg.Spaces)
	}
	if cfg.LogLevel != "debug" {
		t.Fatalf("LogLevel = %q, want debug", cfg.LogLevel)
	}
	if cfg.LogFilename != "/tmp/ktalk-test.log" {
		t.Fatalf("LogFilename = %q, want /tmp/ktalk-test.log", cfg.LogFilename)
	}
	if cfg.LogFormat != "json" {
		t.Fatalf("LogFormat = %q, want json", cfg.LogFormat)
	}
}

func TestLoadMissingToken(t *testing.T) {
	clearEnv(t)
	t.Setenv("KTALK_SPACES", "acme")
	if _, err := Load(); err == nil {
		t.Fatal("Load() expected error when KTALK_TOKEN missing, got nil")
	}
}

func TestLoadDefaults(t *testing.T) {
	clearEnv(t)
	t.Setenv("KTALK_TOKEN", "t")
	t.Setenv("KTALK_SPACES", "acme")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	if cfg.LogFilename != "/tmp/mcp-ktalk.log" {
		t.Fatalf("default LogFilename = %q, want /tmp/mcp-ktalk.log", cfg.LogFilename)
	}
	if cfg.LogFormat != "text" {
		t.Fatalf("default LogFormat = %q, want text", cfg.LogFormat)
	}
	if cfg.LogLevel != "" {
		t.Fatalf("default LogLevel = %q, want empty", cfg.LogLevel)
	}
}

func TestSpacesParsedAndValidated(t *testing.T) {
	cfg := Config{Spaces: []string{"acme", "globex", "team42"}}
	spaces, err := cfg.SpaceList()
	if err != nil {
		t.Fatalf("SpaceList() error: %v", err)
	}
	want := []domain.Space{"acme", "globex", "team42"}
	if len(spaces) != len(want) {
		t.Fatalf("SpaceList() = %v, want %v", spaces, want)
	}
	for i := range want {
		if spaces[i] != want[i] {
			t.Fatalf("SpaceList()[%d] = %q, want %q", i, spaces[i], want[i])
		}
	}
}

func TestSpacesInvalid(t *testing.T) {
	cfg := Config{Spaces: []string{"acme", "BAD SPACE"}}
	if _, err := cfg.SpaceList(); err == nil {
		t.Fatal("SpaceList() expected error for invalid space, got nil")
	}
}

func TestSpacesEmpty(t *testing.T) {
	cfg := Config{Spaces: nil}
	spaces, err := cfg.SpaceList()
	if err != nil {
		t.Fatalf("SpaceList() error: %v", err)
	}
	if spaces == nil || len(spaces) != 0 {
		t.Fatalf("SpaceList() = %#v, want empty non-nil slice", spaces)
	}
}

func TestSpacesTrimsWhitespace(t *testing.T) {
	cfg := Config{Spaces: []string{" acme ", "globex"}}
	spaces, err := cfg.SpaceList()
	if err != nil {
		t.Fatalf("SpaceList() error: %v", err)
	}
	if len(spaces) != 2 || spaces[0] != "acme" {
		t.Fatalf("SpaceList() = %v, want [acme globex]", spaces)
	}
}

func TestSpacesErrorWrapsDomainError(t *testing.T) {
	cfg := Config{Spaces: []string{"acme", ""}}
	_, err := cfg.SpaceList()
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, domain.ErrInvalidSpace) {
		t.Fatalf("error = %v, want ErrInvalidSpace", err)
	}
}

func TestLoggingEnabled(t *testing.T) {
	if !(Config{LogLevel: "debug"}).LoggingEnabled() {
		t.Fatal("LoggingEnabled(debug) = false, want true")
	}
	if (Config{LogLevel: ""}).LoggingEnabled() {
		t.Fatal("LoggingEnabled('') = true, want false")
	}
}

func TestSecretFieldPresent(t *testing.T) {
	// The secret:"true" tag must be on the Token field so redaction works.
	field, ok := reflectStructField(Config{}, "Token")
	if !ok {
		t.Fatal("Token field not found")
	}
	if field.Tag.Get("secret") != "true" {
		t.Fatalf("Token secret tag = %q, want true", field.Tag.Get("secret"))
	}
	if !strings.Contains(string(field.Tag), `envconfig:"KTALK_TOKEN"`) {
		t.Fatalf("Token envconfig tag missing: %q", field.Tag)
	}
}

func reflectStructField(s any, name string) (f reflect.StructField, ok bool) {
	t := reflect.TypeOf(s)
	field, found := t.FieldByName(name)

	return field, found
}
