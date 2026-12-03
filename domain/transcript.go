package domain

// Transcript mirrors the upstream TalkTranscript model returned by
// ktalk_get_transcript (SPEC §4.1). All fields are structural representations
// of external, untrusted content (openWorldHint: true) — no validation is
// applied here; ANSI/control sanitization happens in infrastructure mapping.
// Timestamps are kept as raw strings because this is untrusted content and the
// server must not fail on malformed upstream data.
type Transcript struct {
	Status        string  `json:"status"`
	StatusMessage string  `json:"status_message"`
	Tracks        []Track `json:"tracks"`
	Errors        []Error `json:"errors"`
	TranscriptID  string  `json:"transcript_id"`
}

// Track is one speaker's contribution to the transcript, made of timed chunks.
type Track struct {
	TrackID string  `json:"track_id"`
	Speaker Speaker `json:"speaker"`
	Chunks  []Chunk `json:"chunks"`
}

// Speaker models one speaker of a transcript track. Per the upstream TalkUserRef
// (SPEC §4.1) a speaker is either a registered user (userInfo.key/firstname/
// surname) or an anonymous guest (anonymousId/anonymousName). Structural,
// untrusted content; ANSI sanitization happens in infrastructure mapping.
type Speaker struct {
	IsAnonymous   bool   `json:"is_anonymous"`
	AnonymousID   string `json:"anonymous_id"`
	AnonymousName string `json:"anonymous_name"`
	UserKey       string `json:"user_key"`
	FirstName     string `json:"firstname"`
	Surname       string `json:"surname"`
}

// Chunk is a timed utterance (word-level timing included) within a Track.
type Chunk struct {
	ChunkID                 string  `json:"chunk_id"`
	TimeOffsetInMillis      int64   `json:"time_offset_in_millis"`
	StartTimeOffsetInMillis int64   `json:"start_time_offset_in_millis"`
	EndTimeOffsetInMillis   int64   `json:"end_time_offset_in_millis"`
	Text                    string  `json:"text"`
	Words                   []Word  `json:"words"`
	Confidence              float64 `json:"confidence"`
}

// Word is a single word within a Chunk with its own timing and confidence.
// The upstream exposes words structurally; we model the commonly-present
// per-word start/end offsets (millis), the word text, and a confidence score.
type Word struct {
	Start      int64   `json:"start"`
	End        int64   `json:"end"`
	Text       string  `json:"text"`
	Confidence float64 `json:"confidence"`
}

// Error is one error entry the upstream may attach to a transcript (distinct
// from Go's error interface; named Error per the upstream schema "errors").
// Per SPEC §4.1 an upstream transcript error carries start/end time bounds and
// a message (there is no error "code").
type Error struct {
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
	Message   string `json:"message"`
}
