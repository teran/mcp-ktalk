package ktalk

import (
	"encoding/json"
	"testing"
)

func TestSanitize(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "clean", in: "hello world", want: "hello world"},
		{name: "unicode preserved", in: "привет мир", want: "привет мир"},
		{name: "lone ESC dropped", in: "\x1bhello", want: "hello"},
		{name: "CSI color", in: "\x1b[31mred\x1b[0m", want: "red"},
		{name: "CSI with params", in: "\x1b[1;31mBoldRed\x1b[0m", want: "BoldRed"},
		{name: "CSI cursor", in: "a\x1b[2Jb", want: "ab"},
		{name: "OSC hyperlink BEL", in: "\x1b]8;;https://x\x07click\x1b]8;;\x07", want: "click"},
		{name: "OSC with ST", in: "x\x1b]0;title\x1b\\y", want: "xy"},
		{name: "control chars dropped", in: "a\x00b\x1fc", want: "abc"},
		{name: "DEL dropped", in: "a\x7fb", want: "ab"},
		{name: "tab is control dropped", in: "a\tb", want: "ab"},
		{name: "newline is control dropped", in: "a\nb", want: "ab"},
		{name: "mixed", in: "\x1b[31m\x1b]8;;u\x07ok\x1b[0m", want: "ok"},
		{name: "interleaved clean and esc", in: "line1\x1b[Kline2", want: "line1line2"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sanitize(tt.in); got != tt.want {
				t.Fatalf("sanitize(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestContainsEscape(t *testing.T) {
	if containsEscape("") {
		t.Fatal("containsEscape('') = true, want false")
	}
	if containsEscape("clean text") {
		t.Fatal("containsEscape(clean) = true, want false")
	}
	if !containsEscape("\x1b[31m") {
		t.Fatal("containsEscape(esc) = false, want true")
	}
	if !containsEscape("a\x00b") {
		t.Fatal("containsEscape(ctrl) = false, want true")
	}
}

func TestMapTranscript(t *testing.T) {
	input := talkTranscript{
		Status:        "ok\x1b[31m",
		StatusMessage: "all good\x1b[0m",
		TranscriptID:  "id-1",
		Tracks: []talkTrack{
			{
				TrackID: "t1",
				Speaker: "Alice\x1b]8;;http://evil\x07",
				Chunks: []talkChunk{
					{
						ChunkID:            "c1",
						Text:               "hello \x1b[1mworld\x1b[0m",
						TimeOffsetInMillis: 100,
						Confidence:         0.9,
						Words: []talkWord{
							{Start: 0, End: 5, Text: "hello\x00", Confidence: 0.8},
							{Start: 6, End: 11, Text: "world", Confidence: 0.9},
						},
					},
				},
			},
		},
		Errors: []talkError{{Code: "E1", Message: "noise\x1b[K"}},
	}

	out := mapTranscript(input)
	if out.Status != "ok" {
		t.Fatalf("Status = %q, want ok", out.Status)
	}
	if out.StatusMessage != "all good" {
		t.Fatalf("StatusMessage = %q, want 'all good'", out.StatusMessage)
	}
	if out.Tracks[0].Speaker != "Alice" {
		t.Fatalf("Speaker = %q, want Alice", out.Tracks[0].Speaker)
	}
	if out.Tracks[0].Chunks[0].Text != "hello world" {
		t.Fatalf("Chunk text = %q, want 'hello world'", out.Tracks[0].Chunks[0].Text)
	}
	if out.Tracks[0].Chunks[0].Words[0].Text != "hello" {
		t.Fatalf("Word[0] text = %q, want hello", out.Tracks[0].Chunks[0].Words[0].Text)
	}
	if out.Errors[0].Message != "noise" {
		t.Fatalf("Error message = %q, want noise", out.Errors[0].Message)
	}
	// Non-text fields preserved.
	if out.Tracks[0].Chunks[0].TimeOffsetInMillis != 100 || out.Tracks[0].Chunks[0].Confidence != 0.9 {
		t.Fatalf("numeric fields not preserved: %+v", out.Tracks[0].Chunks[0])
	}
	if len(out.Tracks) != 1 || len(out.Errors) != 1 || len(out.Tracks[0].Chunks[0].Words) != 2 {
		t.Fatalf("structural lengths wrong: %+v", out)
	}
}

func TestMapTranscriptEmpty(t *testing.T) {
	out := mapTranscript(talkTranscript{})
	if len(out.Tracks) != 0 || len(out.Errors) != 0 {
		t.Fatalf("expected empty slices, got %+v", out)
	}
	if out.Tracks == nil || out.Errors == nil {
		t.Fatal("expected non-nil empty slices for empty input")
	}
}

func TestMapSummary(t *testing.T) {
	input := talkSummary{
		SummaryID:           "s1",
		Status:              "done",
		StartedAt:           "2026-01-01T00:00:00Z",
		Hidden:              true,
		HiddenReason:        "manual\x1b[0m",
		HiddenBy:            "bob",
		HiddenAt:            "2026-01-02T00:00:00Z",
		CanChangeVisibility: false,
		Chunks: []talkSummaryChunk{
			{Type: "text", Timestamp: "0", Version: 1, Text: "summary\x1b[31mtext", HiddenStatus: "visible"},
		},
	}

	out := mapSummary(input)
	if out.HiddenReason != "manual" {
		t.Fatalf("HiddenReason = %q, want manual", out.HiddenReason)
	}
	if out.Chunks[0].Text != "summarytext" {
		t.Fatalf("Chunk text = %q, want summarytext", out.Chunks[0].Text)
	}
	if out.Chunks[0].Version != 1 || out.Chunks[0].Type != "text" {
		t.Fatalf("Chunk struct not preserved: %+v", out.Chunks[0])
	}
	if !out.Hidden || out.CanChangeVisibility {
		t.Fatalf("bool fields not preserved: %+v", out)
	}
}

func TestMapRecordingList(t *testing.T) {
	next := "next-token"
	input := talkRecordingList{
		Recordings: []talkRecording{
			{
				Key:               "k1",
				Title:             "Standup\x1b[31m",
				CreatedDate:       "d1",
				ModifiedDate:      "d2",
				RoomName:          "room\x1b[0m",
				ParticipantsCount: 2,
				Duration:          60,
				Size:              100,
				CanBeRemoved:      true,
				Participants: []talkParticipant{
					{ID: "p1", Name: "Alice\x1b]8;;u\x07"},
					{ID: "p2", Name: "Bob"},
				},
			},
		},
		NextPageToken: &next,
	}

	out := mapRecordingList(input)
	if out.Recordings[0].Title != "Standup" {
		t.Fatalf("Title = %q, want Standup", out.Recordings[0].Title)
	}
	if out.Recordings[0].RoomName != "room" {
		t.Fatalf("RoomName = %q, want room", out.Recordings[0].RoomName)
	}
	if out.Recordings[0].Participants[0].Name != "Alice" {
		t.Fatalf("Participant name = %q, want Alice", out.Recordings[0].Participants[0].Name)
	}
	if out.NextPageToken == nil || *out.NextPageToken != "next-token" {
		t.Fatalf("NextPageToken mismatch: %+v", out.NextPageToken)
	}
	if out.Recordings[0].ParticipantsCount != 2 || out.Recordings[0].Duration != 60 {
		t.Fatalf("numeric fields not preserved: %+v", out.Recordings[0])
	}
}

func TestMapRecordingListEmpty(t *testing.T) {
	out := mapRecordingList(talkRecordingList{})
	if len(out.Recordings) != 0 || out.Recordings == nil {
		t.Fatalf("expected empty non-nil recordings, got %+v", out.Recordings)
	}
}

// TestMalformedJSONUnmarshal documents that malformed upstream bodies surface
// as a JSON decode error (the client returns it as an upstream error).
func TestMalformedJSONUnmarshal(t *testing.T) {
	var up talkTranscript
	if err := json.Unmarshal([]byte("{not json"), &up); err == nil {
		t.Fatal("expected error unmarshalling malformed JSON")
	}
}

func TestUpstreamStructTags(t *testing.T) {
	// Sanity: the upstream structs decode from the exact JSON keys the domain
	// models use, so a full round-trip through encoding/json works for the
	// client path.
	raw := `{"status":"ok","status_message":"","tracks":[{"track_id":"t","speaker":"s",` +
		`"chunks":[{"chunk_id":"c","text":"hi","words":[]}]}],"errors":[],"transcript_id":"id"}`
	var up talkTranscript
	if err := json.Unmarshal([]byte(raw), &up); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if up.Status != "ok" || up.Tracks[0].Speaker != "s" || up.Tracks[0].Chunks[0].Text != "hi" {
		t.Fatalf("round-trip mismatch: %+v", up)
	}
}
