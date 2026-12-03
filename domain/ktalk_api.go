package domain

import "context"

// KtalkAPI is the port (interface) the application layer depends on to reach
// the Kontur Talk PAT API. It is defined in the domain layer (ports) and
// implemented by the infrastructure/ktalk client (adapters). Domain defines
// the contract; it never implements it.
//
// Each method takes the target Space (validated by the caller against the
// configured KTALK_SPACES — see Space) and, for the recording-scoped reads, a
// recording key obtained from ListRecordings. Recording keys are opaque meeting
// identifiers. The upstream is the sole authority over per-recording access
// (S14 V1); the domain performs no membership check. Implementations must
// honour the context (timeouts/cancellation) and must never silently retry
// (SPEC §8 X03).
type KtalkAPI interface {
	// ListRecordings returns the (optionally filtered) recordings in space.
	ListRecordings(ctx context.Context, space Space, filter ListRecordingsFilter) (RecordingList, error)

	// GetTranscript returns the full structured transcript of a recording.
	GetTranscript(ctx context.Context, space Space, recordingKey string) (Transcript, error)

	// GetSummary returns the summary/protocol of a recording for the given type.
	GetSummary(ctx context.Context, space Space, recordingKey string, summaryType SummarizationType) (Summary, error)

	// SearchUsers returns the directory users matching the filter (SPEC §4.2
	// ktalk_search_users).
	SearchUsers(ctx context.Context, space Space, filter SearchUsersFilter) (UserList, error)
}
