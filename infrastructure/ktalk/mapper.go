package ktalk

import (
	"strings"

	"github.com/teran/mcp-ktalk/domain"
)

// This file defines the unexported upstream JSON shapes for the Kontur Talk PAT
// API and maps them onto the domain models, applying ANSI/control-escape
// sanitization (SPEC §7 S09) to every free-text field — transcripts and
// summaries are openWorldHint:true external, untrusted content (S14 V5).

// --- Upstream JSON shapes (transcript) ---

type talkTranscript struct {
	Status        string      `json:"status"`
	StatusMessage string      `json:"status_message"`
	Tracks        []talkTrack `json:"tracks"`
	Errors        []talkError `json:"errors"`
	TranscriptID  string      `json:"transcript_id"`
}

type talkTrack struct {
	TrackID string      `json:"track_id"`
	Speaker string      `json:"speaker"`
	Chunks  []talkChunk `json:"chunks"`
}

type talkChunk struct {
	ChunkID                 string     `json:"chunk_id"`
	TimeOffsetInMillis      int64      `json:"time_offset_in_millis"`
	StartTimeOffsetInMillis int64      `json:"start_time_offset_in_millis"`
	EndTimeOffsetInMillis   int64      `json:"end_time_offset_in_millis"`
	Text                    string     `json:"text"`
	Words                   []talkWord `json:"words"`
	Confidence              float64    `json:"confidence"`
}

type talkWord struct {
	Start      int64   `json:"start"`
	End        int64   `json:"end"`
	Text       string  `json:"text"`
	Confidence float64 `json:"confidence"`
}

type talkError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// --- Upstream JSON shapes (summary) ---

type talkSummary struct {
	SummaryID           string             `json:"summary_id"`
	Status              string             `json:"status"`
	StartedAt           string             `json:"started_at"`
	Chunks              []talkSummaryChunk `json:"chunks"`
	Hidden              bool               `json:"hidden"`
	HiddenReason        string             `json:"hidden_reason"`
	HiddenBy            string             `json:"hidden_by"`
	HiddenAt            string             `json:"hidden_at"`
	CanChangeVisibility bool               `json:"can_change_visibility"`
}

type talkSummaryChunk struct {
	Type         string `json:"type"`
	Timestamp    string `json:"timestamp"`
	Version      int32  `json:"version"`
	Text         string `json:"text"`
	HiddenStatus string `json:"hidden_status"`
}

// --- Upstream JSON shapes (recording list) ---

type talkRecordingList struct {
	Recordings    []talkRecording `json:"recordings"`
	NextPageToken *string         `json:"next_page_token"`
	PrevPageToken *string         `json:"prev_page_token"`
}

type talkRecording struct {
	Key               string            `json:"key"`
	Title             string            `json:"title"`
	CreatedDate       string            `json:"created_date"`
	ModifiedDate      string            `json:"modified_date"`
	RoomName          string            `json:"room_name"`
	ParticipantsCount int               `json:"participants_count"`
	Duration          int64             `json:"duration"`
	Size              int64             `json:"size"`
	CanBeRemoved      bool              `json:"can_be_removed"`
	Participants      []talkParticipant `json:"participants"`
}

type talkParticipant struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// --- Sanitization (SPEC §7 S09, S14 V5) ---

// Control/ANSI byte constants used by the sanitizer.
const (
	escByte         = 0x1b // ESC — starts an ANSI escape sequence
	belByte         = 0x07 // BEL — terminates an OSC sequence
	delByte         = 0x7f // DEL — a control character to drop
	csiMinByte      = 0x40 // lowest final byte of a CSI sequence
	csiMaxByte      = 0x7e // highest final byte of a CSI sequence
	ctrlMaxByte     = 0x20 // bytes below this (plus DEL) are control characters
	escapePrefixLen = 2    // ESC plus the '[' / ']' introducer
)

// sanitize strips ANSI escape sequences (CSI "ESC [", OSC "ESC ]") and control
// characters from a free-text string. It is applied to every untrusted text
// field before it reaches the model host, so control sequences cannot corrupt
// the model's output stream. A string with nothing to strip is returned
// unchanged (alloc-free fast path).
func sanitize(input string) string {
	if input == "" || !containsEscape(input) {
		return input
	}

	var builder strings.Builder
	builder.Grow(len(input))
	for index := 0; index < len(input); {
		char := input[index]
		switch {
		case char == escByte:
			index = skipEscapeSequence(input, index)
		case char < ctrlMaxByte || char == delByte:
			index++
		default:
			builder.WriteByte(char)
			index++
		}
	}

	return builder.String()
}

// skipEscapeSequence consumes the ANSI escape sequence beginning at index
// (input[index] must be ESC) and returns the index just past it. It handles CSI
// ("ESC [ ..."), OSC ("ESC ] ... BEL|ST") and a bare ESC, which is dropped. The
// returned index is always greater than index.
func skipEscapeSequence(input string, index int) int {
	// CSI: ESC [ ... final byte in csiMinByte..csiMaxByte.
	if index+1 < len(input) && input[index+1] == '[' {
		next := index + escapePrefixLen
		for next < len(input) && (input[next] < csiMinByte || input[next] > csiMaxByte) {
			next++
		}
		if next < len(input) {
			next++ // consume the final byte
		}

		return next
	}
	// OSC: ESC ] ... BEL (belByte) or ST (ESC '\').
	if index+1 < len(input) && input[index+1] == ']' {
		next := index + escapePrefixLen
		for next < len(input) && input[next] != belByte {
			if input[next] == escByte && next+1 < len(input) && input[next+1] == '\\' {
				break
			}
			next++
		}
		if next < len(input) && input[next] == belByte {
			return next + 1 // consume BEL
		}
		if next+1 < len(input) && input[next] == escByte && input[next+1] == '\\' {
			return next + escapePrefixLen // consume ST (ESC '\')
		}
	}
	// Bare ESC not followed by '[' or ']': drop it.
	return index + 1
}

// containsEscape reports whether s contains any byte that sanitize would act
// on (ESC, control chars, DEL) — the cheap pre-check avoiding allocation on the
// common clean-input path.
func containsEscape(s string) bool {
	for index := range len(s) {
		ch := s[index]
		if ch == escByte || ch < ctrlMaxByte || ch == delByte {
			return true
		}
	}

	return false
}

// --- Mapping functions ---

// mapTranscript copies the upstream transcript onto domain.Transcript with
// sanitization applied to every free-text field.
func mapTranscript(src talkTranscript) domain.Transcript {
	out := domain.Transcript{
		Status:        sanitize(src.Status),
		StatusMessage: sanitize(src.StatusMessage),
		TranscriptID:  sanitize(src.TranscriptID),
		Errors:        make([]domain.Error, 0, len(src.Errors)),
		Tracks:        make([]domain.Track, 0, len(src.Tracks)),
	}
	for _, te := range src.Errors {
		out.Errors = append(out.Errors, domain.Error{
			Code:    sanitize(te.Code),
			Message: sanitize(te.Message),
		})
	}
	for _, srcTrack := range src.Tracks {
		track := domain.Track{
			TrackID: sanitize(srcTrack.TrackID),
			Speaker: sanitize(srcTrack.Speaker),
			Chunks:  make([]domain.Chunk, 0, len(srcTrack.Chunks)),
		}
		for _, srcChunk := range srcTrack.Chunks {
			chunk := domain.Chunk{
				ChunkID:                 sanitize(srcChunk.ChunkID),
				TimeOffsetInMillis:      srcChunk.TimeOffsetInMillis,
				StartTimeOffsetInMillis: srcChunk.StartTimeOffsetInMillis,
				EndTimeOffsetInMillis:   srcChunk.EndTimeOffsetInMillis,
				Text:                    sanitize(srcChunk.Text),
				Confidence:              srcChunk.Confidence,
				Words:                   make([]domain.Word, 0, len(srcChunk.Words)),
			}
			for _, tw := range srcChunk.Words {
				chunk.Words = append(chunk.Words, domain.Word{
					Start:      tw.Start,
					End:        tw.End,
					Text:       sanitize(tw.Text),
					Confidence: tw.Confidence,
				})
			}
			track.Chunks = append(track.Chunks, chunk)
		}
		out.Tracks = append(out.Tracks, track)
	}

	return out
}

// mapSummary copies the upstream summary onto domain.Summary with sanitization
// applied to free-text fields.
func mapSummary(src talkSummary) domain.Summary {
	out := domain.Summary{
		SummaryID:           sanitize(src.SummaryID),
		Status:              sanitize(src.Status),
		StartedAt:           sanitize(src.StartedAt),
		Hidden:              src.Hidden,
		HiddenReason:        sanitize(src.HiddenReason),
		HiddenBy:            sanitize(src.HiddenBy),
		HiddenAt:            sanitize(src.HiddenAt),
		CanChangeVisibility: src.CanChangeVisibility,
		Chunks:              make([]domain.SummaryChunk, 0, len(src.Chunks)),
	}
	for _, srcChunk := range src.Chunks {
		out.Chunks = append(out.Chunks, domain.SummaryChunk{
			Type:         sanitize(srcChunk.Type),
			Timestamp:    sanitize(srcChunk.Timestamp),
			Version:      srcChunk.Version,
			Text:         sanitize(srcChunk.Text),
			HiddenStatus: sanitize(srcChunk.HiddenStatus),
		})
	}

	return out
}

// mapRecordingList copies the upstream recording list onto domain.RecordingList
// with sanitization applied to metadata text fields.
func mapRecordingList(src talkRecordingList) domain.RecordingList {
	out := domain.RecordingList{
		Recordings:    make([]domain.Recording, 0, len(src.Recordings)),
		NextPageToken: src.NextPageToken,
		PrevPageToken: src.PrevPageToken,
	}
	for _, rec := range src.Recordings {
		recording := domain.Recording{
			Key:               sanitize(rec.Key),
			Title:             sanitize(rec.Title),
			CreatedDate:       sanitize(rec.CreatedDate),
			ModifiedDate:      sanitize(rec.ModifiedDate),
			RoomName:          sanitize(rec.RoomName),
			ParticipantsCount: rec.ParticipantsCount,
			Duration:          rec.Duration,
			Size:              rec.Size,
			CanBeRemoved:      rec.CanBeRemoved,
			Participants:      make([]domain.Participant, 0, len(rec.Participants)),
		}
		for _, p := range rec.Participants {
			recording.Participants = append(recording.Participants, domain.Participant{
				ID:   sanitize(p.ID),
				Name: sanitize(p.Name),
			})
		}
		out.Recordings = append(out.Recordings, recording)
	}

	return out
}
