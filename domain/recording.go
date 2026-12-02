package domain

import (
	"fmt"
	"time"
)

// Pagination and filter bounds for ktalk_list_recordings (SPEC §4.1).
const (
	// MinTop is the smallest permitted page size.
	MinTop = 1
	// MaxTop is the largest permitted page size.
	MaxTop = 1000
	// MaxMaxParticipantCount bounds the optional max_participant_count filter
	// (SPEC §4.1: int32, 0–10).
	MaxMaxParticipantCount = 10
)

// OrderMode enumerates the supported orderings for ktalk_list_recordings
// (SPEC §4.1: by_title | by_time_new_first | by_time_old_first |
// by_size_big_first | by_size_small_first).
type OrderMode string

// Supported order modes (SPEC §4.1).
const (
	OrderModeByTitle          OrderMode = "by_title"
	OrderModeByTimeNewFirst   OrderMode = "by_time_new_first"
	OrderModeByTimeOldFirst   OrderMode = "by_time_old_first"
	OrderModeBySizeBigFirst   OrderMode = "by_size_big_first"
	OrderModeBySizeSmallFirst OrderMode = "by_size_small_first"
)

// Valid reports whether the order mode is one of the supported enum values.
// The empty string is not a valid explicit mode (callers use it to mean "no
// ordering requested"; that interpretation lives in application/infra).
func (o OrderMode) Valid() bool {
	switch o {
	case OrderModeByTitle,
		OrderModeByTimeNewFirst,
		OrderModeByTimeOldFirst,
		OrderModeBySizeBigFirst,
		OrderModeBySizeSmallFirst:
		return true
	default:
		return false
	}
}

// String returns the raw enum value as a string.
func (o OrderMode) String() string { return string(o) }

// ListRecordingsFilter carries the optional filters and pagination for
// ktalk_list_recordings (SPEC §4.1). Zero values mean "not set"; the concrete
// defaults (e.g. top=30) are applied in application/infra when building the
// upstream request.
type ListRecordingsFilter struct {
	StartFrom           string    // RFC 3339, inclusive lower bound on start time
	StartTo             string    // RFC 3339, inclusive upper bound on start time
	Query               string    // free text on title/room/creator
	Title               string    // title filter
	MaxParticipantCount int32     // 0..10
	Top                 int32     // page size, 1..1000 (0 => unset/default)
	OrderMode           OrderMode // ordering; empty => unset/default
	PageToken           string    // opaque continuation token
}

// Validate checks the filter's value-object invariants. It returns an error if
// top is outside 1..1000 (when set), max_participant_count outside 0..10 (when
// set), order_mode is non-empty and invalid, or a provided start_from/start_to
// is not a valid RFC 3339 timestamp.
func (f ListRecordingsFilter) Validate() error {
	if f.Top != 0 && (f.Top < MinTop || f.Top > MaxTop) {
		return fmt.Errorf("top must be in [%d,%d], got %d", MinTop, MaxTop, f.Top)
	}
	if f.MaxParticipantCount != 0 && (f.MaxParticipantCount < 0 || f.MaxParticipantCount > MaxMaxParticipantCount) {
		return fmt.Errorf("max_participant_count must be in [0,%d], got %d", MaxMaxParticipantCount, f.MaxParticipantCount)
	}
	if f.OrderMode != "" && !f.OrderMode.Valid() {
		return fmt.Errorf("invalid order_mode %q", f.OrderMode)
	}
	for name, value := range map[string]string{"start_from": f.StartFrom, "start_to": f.StartTo} {
		if value == "" {
			continue
		}
		if _, err := time.Parse(time.RFC3339, value); err != nil {
			return fmt.Errorf("%s must be a valid RFC 3339 timestamp, got %q", name, value)
		}
	}

	return nil
}

// Participant models one meeting participant of a Recording. Per SPEC §4.1 the
// participants field is "structurally per upstream"; we model it as a small
// value type carrying the identifier and display name, which is the shape the
// upstream exposes. Mapper code (infrastructure) is responsible for mapping the
// exact upstream JSON onto this type.
type Participant struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Recording is a value object describing a single meeting recording's
// metadata, per SPEC §4.1 ktalk_list_recordings.
type Recording struct {
	Key               string        `json:"key"`
	Title             string        `json:"title"`
	CreatedDate       string        `json:"created_date"`
	ModifiedDate      string        `json:"modified_date"`
	RoomName          string        `json:"room_name"`
	ParticipantsCount int           `json:"participants_count"`
	Duration          int64         `json:"duration"`
	Size              int64         `json:"size"`
	CanBeRemoved      bool          `json:"can_be_removed"`
	Participants      []Participant `json:"participants"`
}

// RecordingList is the paginated result of ktalk_list_recordings. The page
// tokens are opaque continuation strings; a nil token means "no further page in
// that direction" (SPEC §4.1).
type RecordingList struct {
	Recordings    []Recording `json:"recordings"`
	NextPageToken *string     `json:"next_page_token"`
	PrevPageToken *string     `json:"prev_page_token"`
}
