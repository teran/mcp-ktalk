// Package application contains the application layer of the mcp-ktalk MCP
// server: the complete use cases (SPEC §4, M05), the tool metadata registry and
// the wiring of MCP tool handlers to those use cases (SPEC §6). It depends only
// on the domain layer and third-party libraries (the MCP Go SDK) — it never
// imports infrastructure/ or cmd/ (go-arch-lint, A01).
package application

import (
	"context"
	"fmt"
	"slices"

	"github.com/teran/mcp-ktalk/domain"
)

// ValidationError marks a client-supplied validation failure at the application
// boundary (SPEC §6 "Validation"): a `space` that is not one of the configured
// KTALK_SPACES (S08), a structurally invalid space, or an unknown
// summarization_type. The tool handler maps it to the MCP InvalidParams
// JSON-RPC code (-32602).
//
// application deliberately stays free of infrastructure (go-arch-lint): it does
// not import infrastructure/ktalk or its Error/ErrorKind taxonomy. Validation
// failures are detected here from the domain's own sentinel errors
// (domain.ErrInvalidSpace, domain.ErrInvalidSummarizationType) plus the
// configured-space membership check, and wrapped in this type so the handler
// can recognise them without knowing anything about the upstream client.
// Every error that escapes the domain port is, by construction, an upstream
// failure (the port trusts a caller-provided, already-validated space) and is
// mapped to a generic tool error returned to the model — which is exactly the
// SPEC §6 mapping for every non-validation kind (Authentication, Permission,
// NotFound, RateLimit, Transient, Upstream).
type ValidationError struct {
	cause error
}

// Error implements the error interface.
func (e *ValidationError) Error() string { return e.cause.Error() }

// Unwrap returns the underlying cause so errors.Is/errors.As work through the
// wrapper (e.g. errors.Is(err, domain.ErrInvalidSpace)).
func (e *ValidationError) Unwrap() error { return e.cause }

// MeetingContext is the cohesive result of ktalk_get_meeting_context (SPEC
// §4.1): both the summary and the transcript of one meeting in a single call.
type MeetingContext struct {
	Summary    domain.Summary    `json:"summary"`
	Transcript domain.Transcript `json:"transcript"`
}

// UseCases is the application layer's set of complete use cases (SPEC §4, M05).
// It holds the domain.KtalkAPI port and the configured spaces (KTALK_SPACES)
// used for configuration scoping (S08). It is stateless and read-only.
type UseCases struct {
	api    domain.KtalkAPI
	spaces []domain.Space
}

// NewUseCases constructs the use cases bound to the KtalkAPI port and the
// configured space set.
func NewUseCases(api domain.KtalkAPI, spaces []domain.Space) *UseCases {
	return &UseCases{api: api, spaces: spaces}
}

// ListSpaces returns the configured space subdomains (SPEC §4.1
// ktalk_list_spaces). It makes no upstream call.
func (u *UseCases) ListSpaces() []domain.Space {
	return u.spaces
}

// ListRecordings returns the (optionally filtered) recordings in a space
// (SPEC §4.1 ktalk_list_recordings). It validates the space (S08) and the
// filter's value-object invariants before calling the port.
func (u *UseCases) ListRecordings(ctx context.Context, rawSpace string,
	filter domain.ListRecordingsFilter,
) (domain.RecordingList, error) {
	space, err := u.validateSpace(rawSpace)
	if err != nil {
		return domain.RecordingList{}, err
	}
	if err := filter.Validate(); err != nil {
		return domain.RecordingList{}, &ValidationError{cause: err}
	}

	return u.api.ListRecordings(ctx, space, filter)
}

// GetTranscript returns the structured transcript of one recording (SPEC §4.1
// ktalk_get_transcript). It validates the space and the non-empty recording
// key before calling the port.
func (u *UseCases) GetTranscript(ctx context.Context, rawSpace, recordingKey string) (domain.Transcript, error) {
	space, err := u.validateSpace(rawSpace)
	if err != nil {
		return domain.Transcript{}, err
	}
	if recordingKey == "" {
		return domain.Transcript{}, &ValidationError{cause: fmt.Errorf("recording_key is required")}
	}

	return u.api.GetTranscript(ctx, space, recordingKey)
}

// GetSummary returns the summary/protocol of one recording (SPEC §4.1
// ktalk_get_summary). It validates the space, the recording key and the
// summarization_type before calling the port.
func (u *UseCases) GetSummary(ctx context.Context, rawSpace, recordingKey, rawType string) (domain.Summary, error) {
	space, err := u.validateSpace(rawSpace)
	if err != nil {
		return domain.Summary{}, err
	}
	if recordingKey == "" {
		return domain.Summary{}, &ValidationError{cause: fmt.Errorf("recording_key is required")}
	}
	summaryType, err := resolveSummarizationType(rawType)
	if err != nil {
		return domain.Summary{}, err
	}

	return u.api.GetSummary(ctx, space, recordingKey, summaryType)
}

// GetMeetingContext returns both the summary and the transcript of one meeting
// in a single call (SPEC §4.1 ktalk_get_meeting_context — the primary complete
// use case). summarization_type is optional and defaults to shortSummary.
func (u *UseCases) GetMeetingContext(ctx context.Context, rawSpace, recordingKey,
	rawType string,
) (MeetingContext, error) {
	space, err := u.validateSpace(rawSpace)
	if err != nil {
		return MeetingContext{}, err
	}
	if recordingKey == "" {
		return MeetingContext{}, &ValidationError{cause: fmt.Errorf("recording_key is required")}
	}
	summaryType, err := resolveSummarizationTypeWithDefault(rawType)
	if err != nil {
		return MeetingContext{}, err
	}

	summary, err := u.api.GetSummary(ctx, space, recordingKey, summaryType)
	if err != nil {
		return MeetingContext{}, err
	}
	transcript, err := u.api.GetTranscript(ctx, space, recordingKey)
	if err != nil {
		return MeetingContext{}, err
	}

	return MeetingContext{Summary: summary, Transcript: transcript}, nil
}

// SearchUsers returns the directory users matching the filter (SPEC §4.2
// ktalk_search_users). It validates the space and the filter's value-object
// invariants before calling the port.
func (u *UseCases) SearchUsers(ctx context.Context, rawSpace string,
	filter domain.SearchUsersFilter,
) (domain.UserList, error) {
	space, err := u.validateSpace(rawSpace)
	if err != nil {
		return domain.UserList{}, err
	}
	if err := filter.Validate(); err != nil {
		return domain.UserList{}, &ValidationError{cause: err}
	}

	return u.api.SearchUsers(ctx, space, filter)
}

// validateSpace parses and validates a raw space subdomain and enforces
// configuration scoping (S08): it must be well-formed (domain.NewSpace) AND one
// of the configured KTALK_SPACES. Any failure is a ValidationError → InvalidParams.
func (u *UseCases) validateSpace(raw string) (domain.Space, error) {
	if raw == "" {
		return "", &ValidationError{cause: fmt.Errorf("space is required")}
	}
	space, err := domain.NewSpace(raw)
	if err != nil {
		return "", &ValidationError{cause: err}
	}
	if !u.isConfigured(space) {
		return "", &ValidationError{cause: fmt.Errorf("space %q is not among the configured spaces", raw)}
	}

	return space, nil
}

// isConfigured reports whether space is one of the configured spaces.
func (u *UseCases) isConfigured(space domain.Space) bool {
	return slices.Contains(u.spaces, space)
}

// resolveSummarizationType validates a required summarization_type token
// (SPEC §4.1: shortSummary | protocol).
func resolveSummarizationType(raw string) (domain.SummarizationType, error) {
	if raw == "" {
		return "", &ValidationError{cause: fmt.Errorf("summarization_type is required")}
	}
	t, err := domain.ParseSummarizationType(raw)
	if err != nil {
		return "", &ValidationError{cause: err}
	}

	return t, nil
}

// resolveSummarizationTypeWithDefault validates an optional summarization_type
// token, defaulting to shortSummary when absent (SPEC §4.1
// ktalk_get_meeting_context).
func resolveSummarizationTypeWithDefault(raw string) (domain.SummarizationType, error) {
	if raw == "" {
		return domain.SummarizationTypeShortSummary, nil
	}
	t, err := domain.ParseSummarizationType(raw)
	if err != nil {
		return "", &ValidationError{cause: err}
	}

	return t, nil
}
