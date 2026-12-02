// Package domain contains the pure domain layer of the mcp-ktalk MCP server:
// value objects and the KtalkAPI port. It imports nothing project-internal and
// no third-party libraries — only the Go standard library (SPEC §6, A01).
package domain

import (
	"errors"
	"fmt"
	"regexp"
)

// MaxSpaceLen is the maximum length of a single DNS label used as a space
// subdomain (RFC 1035 label limit). The space is the host subdomain in
// https://{space}.ktalk.ru (SPEC §4, multi-space model).
const MaxSpaceLen = 63

// spaceLabelRE matches a single well-formed, lowercase DNS label: 1..63
// characters made of ASCII letters, digits and hyphens, never starting or
// ending with a hyphen. Kontur Talk space subdomains are lowercase org slugs,
// so we reject uppercase to catch misconfiguration early.
var spaceLabelRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// ErrInvalidSpace is returned by NewSpace when the subdomain is not a
// well-formed single lowercase DNS label.
var ErrInvalidSpace = errors.New("invalid space subdomain")

// Space is a value type wrapping a Kontur Talk space subdomain — the {space}
// part of https://{space}.ktalk.ru.
//
// Per SPEC §4 (multi-space model) and the V1 domain requirement, this value
// ONLY guarantees the scalar is a well-formed, length-bounded single DNS-ish
// label. It does NOT enforce that the space is one of the configured
// KTALK_SPACES — that membership check lives in application/infra (the server
// defers membership authority to the upstream). Keeping the validation here
// ensures a structurally invalid subdomain is rejected before it could ever be
// interpolated into a hostname (hardens V1 / S11).
type Space string

// NewSpace validates s and returns a Space value, or ErrInvalidSpace if s is
// not a well-formed, length-bounded single lowercase DNS label.
func NewSpace(input string) (Space, error) {
	if !spaceLabelRE.MatchString(input) {
		return "", fmt.Errorf("%w: %q is not a single lowercase DNS label (1-%d chars, "+
			"alphanumeric/hyphen, not starting or ending with a hyphen)", ErrInvalidSpace, input, MaxSpaceLen)
	}

	return Space(input), nil
}

// Valid reports whether s is a well-formed, length-bounded single lowercase DNS
// label.
func (s Space) Valid() bool { return spaceLabelRE.MatchString(string(s)) }

// String returns the space subdomain as a plain string.
func (s Space) String() string { return string(s) }
