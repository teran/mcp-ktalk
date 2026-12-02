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

// sanitize strips ANSI escape sequences (CSI "ESC [", OSC "ESC ]") and control
// characters from a free-text string. It is applied to every untrusted text
// field before it reaches the model host, so control sequences cannot corrupt
// the model's output stream. A string with nothing to strip is returned
// unchanged (alloc-free fast path).
func sanitize(s string) string {
	if s == "" {
		return s
	}
	if !containsEscape(s) {
		return s
	}

	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		c := s[i]
		if c == 0x1b { // ESC
			// CSI: ESC [ ... final byte in 0x40..0x7e
			if i+1 < len(s) && s[i+1] == '[' {
				j := i + 2
				for j < len(s) && !(s[j] >= 0x40 && s[j] <= 0x7e) {
					j++
				}
				if j < len(s) {
					j++ // consume the final byte
				}
				i = j
				continue
			}
			// OSC: ESC ] ... BEL (0x07) or ST (ESC \)
			if i+1 < len(s) && s[i+1] == ']' {
				j := i + 2
				for j < len(s) && s[j] != 0x07 {
					if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
						break
					}
					j++
				}
				if j < len(s) && s[j] == 0x07 {
					j++ // consume BEL
				} else if j+1 < len(s) && s[j] == 0x1b && s[j+1] == '\\' {
					j += 2 // consume ST
				}
				i = j
				continue
			}
			// Bare ESC not followed by '[' or ']': drop it.
			i++
			continue
		}
		if c < 0x20 || c == 0x7f {
			// Control character: drop.
			i++
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

// containsEscape reports whether s contains any byte that sanitize would act
// on (ESC, control chars, DEL) — the cheap pre-check avoiding allocation on the
// common clean-input path.
func containsEscape(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == 0x1b || c < 0x20 || c == 0x7f {
			return true
		}
	}
	return false
}

// --- Mapping functions ---

// mapTranscript copies the upstream transcript onto domain.Transcript with
// sanitization applied to every free-text field.
func mapTranscript(t talkTranscript) domain.Transcript {
	out := domain.Transcript{
		Status:        sanitize(t.Status),
		StatusMessage: sanitize(t.StatusMessage),
		TranscriptID:  sanitize(t.TranscriptID),
		Errors:        make([]domain.Error, 0, len(t.Errors)),
		Tracks:        make([]domain.Track, 0, len(t.Tracks)),
	}
	for _, te := range t.Errors {
		out.Errors = append(out.Errors, domain.Error{
			Code:    sanitize(te.Code),
			Message: sanitize(te.Message),
		})
	}
	for _, tr := range t.Tracks {
		track := domain.Track{
			TrackID: sanitize(tr.TrackID),
			Speaker: sanitize(tr.Speaker),
			Chunks:  make([]domain.Chunk, 0, len(tr.Chunks)),
		}
		for _, tc := range tr.Chunks {
			chunk := domain.Chunk{
				ChunkID:                 sanitize(tc.ChunkID),
				TimeOffsetInMillis:      tc.TimeOffsetInMillis,
				StartTimeOffsetInMillis: tc.StartTimeOffsetInMillis,
				EndTimeOffsetInMillis:   tc.EndTimeOffsetInMillis,
				Text:                    sanitize(tc.Text),
				Confidence:              tc.Confidence,
				Words:                   make([]domain.Word, 0, len(tc.Words)),
			}
			for _, tw := range tc.Words {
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
func mapSummary(s talkSummary) domain.Summary {
	out := domain.Summary{
		SummaryID:           sanitize(s.SummaryID),
		Status:              sanitize(s.Status),
		StartedAt:           sanitize(s.StartedAt),
		Hidden:              s.Hidden,
		HiddenReason:        sanitize(s.HiddenReason),
		HiddenBy:            sanitize(s.HiddenBy),
		HiddenAt:            sanitize(s.HiddenAt),
		CanChangeVisibility: s.CanChangeVisibility,
		Chunks:              make([]domain.SummaryChunk, 0, len(s.Chunks)),
	}
	for _, sc := range s.Chunks {
		out.Chunks = append(out.Chunks, domain.SummaryChunk{
			Type:         sanitize(sc.Type),
			Timestamp:    sanitize(sc.Timestamp),
			Version:      sc.Version,
			Text:         sanitize(sc.Text),
			HiddenStatus: sanitize(sc.HiddenStatus),
		})
	}
	return out
}

// mapRecordingList copies the upstream recording list onto domain.RecordingList
// with sanitization applied to metadata text fields.
func mapRecordingList(r talkRecordingList) domain.RecordingList {
	out := domain.RecordingList{
		Recordings:    make([]domain.Recording, 0, len(r.Recordings)),
		NextPageToken: r.NextPageToken,
		PrevPageToken: r.PrevPageToken,
	}
	for _, rec := range r.Recordings {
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
