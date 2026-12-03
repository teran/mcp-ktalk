package domain

import "errors"

// SummarizationType enumerates the supported summary kinds for
// ktalk_get_summary / ktalk_get_meeting_context (SPEC §4.1:
// shortSummary | protocol).
type SummarizationType string

// Supported summarization types (SPEC §4.1).
const (
	SummarizationTypeShortSummary SummarizationType = "shortSummary"
	SummarizationTypeProtocol     SummarizationType = "protocol"
)

// ErrInvalidSummarizationType is returned for an unknown SummarizationType.
var ErrInvalidSummarizationType = errors.New("domain: invalid summarization_type")

// Valid reports whether t is a known summarization type.
func (t SummarizationType) Valid() bool {
	return t == SummarizationTypeShortSummary || t == SummarizationTypeProtocol
}

// ParseSummarizationType parses and validates a raw string token, returning
// ErrInvalidSummarizationType (and the empty type) on unknown input.
func ParseSummarizationType(s string) (SummarizationType, error) {
	t := SummarizationType(s)
	if !t.Valid() {
		return "", ErrInvalidSummarizationType
	}

	return t, nil
}

// String returns the raw type token.
func (t SummarizationType) String() string { return string(t) }

// Summary mirrors the upstream summary model returned by ktalk_get_summary
// (SPEC §4.1). Like Transcript, it is structural, untrusted content
// (openWorldHint: true); no validation is applied here and timestamps are raw
// strings so the server does not fail on malformed upstream data.
type Summary struct {
	SummaryID           string         `json:"summary_id"`
	Status              string         `json:"status"`
	StartedAt           string         `json:"started_at"`
	Chunks              []SummaryChunk `json:"chunks"`
	Hidden              bool           `json:"hidden"`
	HiddenReason        string         `json:"hidden_reason"`
	HiddenBy            string         `json:"hidden_by"`
	HiddenAt            string         `json:"hidden_at"`
	CanChangeVisibility bool           `json:"can_change_visibility"`
}

// SummaryChunk is one section of a summary/protocol. The upstream exposes each
// chunk's hidden-state as a nested object (TalkSummaryHiddenStatus). `text` is
// the (ANSI-sanitized) raw text, which may be a JSON-encoded blob; `data` is a
// best-effort decoded object of `text` when it is valid JSON, nil otherwise.
type SummaryChunk struct {
	Type         string         `json:"type"`
	Timestamp    int64          `json:"timestamp"`
	Version      int32          `json:"version"`
	Text         string         `json:"text"`
	Data         map[string]any `json:"data,omitempty"` // best-effort decode of Text
	HiddenStatus *HiddenStatus  `json:"hidden_status"`
}

// HiddenStatus is the nested hidden-state of a summary chunk (per upstream
// TalkSummaryHiddenStatus). Nil when the chunk is not hidden.
type HiddenStatus struct {
	IsHidden     bool   `json:"is_hidden"`
	HiddenReason string `json:"hidden_reason"`
	HiddenBy     string `json:"hidden_by"`
	HiddenAt     string `json:"hidden_at"`
}
