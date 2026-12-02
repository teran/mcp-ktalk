// Package config loads the env-driven application configuration (SPEC §2, §3.3,
// §6) using kelseyhightower/envconfig.
package config

import (
	"strings"

	"github.com/kelseyhightower/envconfig"

	"github.com/teran/mcp-ktalk/domain"
)

// Config holds the server configuration, populated from environment variables.
//
// Fields are exactly those in the SPEC §6 configuration table. KTALK_TOKEN is
// annotated `secret:"true"` so the redaction helper masks it from any log or
// tool output (SPEC §7 S02); it is never logged or echoed.
type Config struct {
	// Token is the user's Kontur Talk PAT (with the `talkusr.` prefix), provided
	// once via KTALK_TOKEN. Required: startup fails if it is missing.
	Token string `envconfig:"KTALK_TOKEN" required:"true" secret:"true"`

	// Spaces is the comma-separated list of space subdomains the server may
	// talk to (SPEC §4, multi-space model). Empty by default.
	Spaces []string `envconfig:"KTALK_SPACES"`

	// LogLevel enables logging when set (stdio mode: unset => disabled, L02).
	LogLevel string `envconfig:"LOG_LEVEL"`

	// LogFilename is the access-log file path, chmod 600 (SPEC §9 L01).
	LogFilename string `envconfig:"LOG_FILENAME" default:"/tmp/mcp-ktalk.log"`

	// LogFormat is "text" or "json" (SPEC §9 L04).
	LogFormat string `envconfig:"LOG_FORMAT" default:"text"`
}

// Load reads configuration from the process environment. It returns an error
// (wrapping envconfig's) when a required field such as KTALK_TOKEN is missing.
func Load() (Config, error) {
	var cfg Config
	if err := envconfig.Process("", &cfg); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// SpaceList returns the configured space subdomains as validated domain.Space
// values. It is the configuration-scoping point (SPEC §4, S08): every space the
// server can reach must be present here. An unset KTALK_SPACES yields an empty,
// non-nil slice and no error. Surrounding whitespace on each entry is trimmed.
func (c Config) SpaceList() ([]domain.Space, error) {
	spaces := make([]domain.Space, 0, len(c.Spaces))
	for _, raw := range c.Spaces {
		trimmed := strings.TrimSpace(raw)
		s, err := domain.NewSpace(trimmed)
		if err != nil {
			return nil, err
		}
		spaces = append(spaces, s)
	}

	return spaces, nil
}

// LoggingEnabled reports whether logging is enabled (LOG_LEVEL set — SPEC §9
// L02). When false, no log file is created and no records are written.
func (c Config) LoggingEnabled() bool {
	return c.LogLevel != ""
}
