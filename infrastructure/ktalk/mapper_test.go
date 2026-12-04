package ktalk

import (
	"encoding/json"
	"reflect"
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
				Speaker: talkUserRef{
					UserInfo: &talkUserInfo{Key: "u1", FirstName: "Alice\x1b]8;;http://evil\x07"},
				},
				Chunks: []talkChunk{
					{
						ChunkID:            "c1",
						Text:               "hello \x1b[1mworld\x1b[0m",
						TimeOffsetInMillis: 100,
						Confidence:         0.9,
						Words: []talkWord{
							{StartTimeOffsetInMillis: 0, EndTimeOffsetInMillis: 5, Text: "hello\x00", Confidence: 0.8},
							{StartTimeOffsetInMillis: 6, EndTimeOffsetInMillis: 11, Text: "world", Confidence: 0.9},
						},
					},
				},
			},
		},
		Errors: []talkError{{StartTime: "0", EndTime: "5", Message: "noise\x1b[K"}},
	}

	out := mapTranscript(input)
	if out.Status != "ok" {
		t.Fatalf("Status = %q, want ok", out.Status)
	}
	if out.StatusMessage != "all good" {
		t.Fatalf("StatusMessage = %q, want 'all good'", out.StatusMessage)
	}
	if out.Tracks[0].Speaker.FirstName != "Alice" {
		t.Fatalf("Speaker.FirstName = %q, want Alice", out.Tracks[0].Speaker.FirstName)
	}
	if out.Tracks[0].Speaker.UserKey != "u1" {
		t.Fatalf("Speaker.UserKey = %q, want u1", out.Tracks[0].Speaker.UserKey)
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
		HiddenBy:            &talkUserRef{UserInfo: &talkUserInfo{Key: "bob"}},
		HiddenAt:            "2026-01-02T00:00:00Z",
		CanChangeVisibility: false,
		Chunks: []talkSummaryChunk{
			{
				Type:      "text",
				Timestamp: 0,
				Version:   1,
				Text:      "summary\x1b[31mtext",
				HiddenStatus: &talkHiddenStatus{
					IsHidden: true, HiddenReason: "private",
					HiddenBy: &talkUserRef{UserInfo: &talkUserInfo{Key: "carol"}},
				},
			},
			{
				Type:      "briefsummaryWithHighlights",
				Timestamp: 1,
				Version:   2,
				Text:      `{"headline":"H","summary":"S"}`,
			},
		},
	}

	out := mapSummary(input)
	if out.HiddenReason != "manual" {
		t.Fatalf("HiddenReason = %q, want manual", out.HiddenReason)
	}
	if out.HiddenBy != "bob" {
		t.Fatalf("HiddenBy = %q, want bob", out.HiddenBy)
	}
	if out.Chunks[0].Text != "summarytext" {
		t.Fatalf("Chunk text = %q, want summarytext", out.Chunks[0].Text)
	}
	if out.Chunks[0].Version != 1 || out.Chunks[0].Type != "text" || out.Chunks[0].Timestamp != 0 {
		t.Fatalf("Chunk struct not preserved: %+v", out.Chunks[0])
	}
	if out.Chunks[0].HiddenStatus == nil || !out.Chunks[0].HiddenStatus.IsHidden ||
		out.Chunks[0].HiddenStatus.HiddenBy != "carol" {
		t.Fatalf("Chunk HiddenStatus not mapped: %+v", out.Chunks[0].HiddenStatus)
	}
	// A chunk whose Text is a JSON blob yields a best-effort decoded Data.
	if out.Chunks[1].Data == nil {
		t.Fatalf("Chunks[1].Data = nil, want decoded object for JSON blob text")
	}
	if out.Chunks[1].Data["headline"] != "H" || out.Chunks[1].Data["summary"] != "S" {
		t.Fatalf("Chunks[1].Data = %v, want headline=H summary=S", out.Chunks[1].Data)
	}
	if !out.Hidden || out.CanChangeVisibility {
		t.Fatalf("bool fields not preserved: %+v", out)
	}
}

// TestMapSummaryDecodesJSON pins the best-effort `data` field: a chunk whose
// Text is valid JSON is decoded into Data; malformed/non-JSON text must yield a
// nil Data and never propagate an error (the mapper still succeeds and Text is
// preserved).
func TestMapSummaryDecodesJSON(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		wantNil bool
		want    map[string]any
	}{
		{
			name: "headline and summary", text: `{"headline":"Подготовка","summary":"Текст"}`,
			want: map[string]any{"headline": "Подготовка", "summary": "Текст"},
		},
		{
			name: "topics array", text: `{"title":"Темы","topics":[{"title":"A","content":"B"}]}`,
			want: map[string]any{"title": "Темы", "topics": []any{map[string]any{"title": "A", "content": "B"}}},
		},
		{name: "malformed plain prose", text: `plain prose, not json`, wantNil: true},
		{name: "malformed opening brace", text: `{not json`, wantNil: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			out := mapSummary(talkSummary{
				Chunks: []talkSummaryChunk{
					{Type: "x", Text: testCase.text},
				},
			})
			if len(out.Chunks) != 1 {
				t.Fatalf("len(chunks) = %d, want 1", len(out.Chunks))
			}
			// The mapper must succeed on malformed text, and Text is preserved.
			if out.Chunks[0].Text != testCase.text {
				t.Fatalf("Chunks[0].Text = %q, want %q (Text must be preserved)", out.Chunks[0].Text, testCase.text)
			}
			data := out.Chunks[0].Data
			if testCase.wantNil {
				if data != nil {
					t.Fatalf("data = %v, want nil", data)
				}
			} else {
				if data == nil {
					t.Fatal("data = nil, want decoded object")
				}
				for key, wantVal := range testCase.want {
					if !reflect.DeepEqual(data[key], wantVal) {
						t.Fatalf("data[%q] = %v, want %v", key, data[key], wantVal)
					}
				}
			}
		})
	}
}

// TestMapSummaryDataNilForPlainText pins that a chunk with plain (non-JSON) or
// empty text has a nil Data field while its Text is still preserved verbatim.
func TestMapSummaryDataNilForPlainText(t *testing.T) {
	out := mapSummary(talkSummary{
		Chunks: []talkSummaryChunk{
			{Type: "paragraph", Text: "a plain summary line"},
			{Type: "text", Text: ""},
		},
	})
	wantTexts := []string{"a plain summary line", ""}
	if len(out.Chunks) != len(wantTexts) {
		t.Fatalf("len(chunks) = %d, want %d", len(out.Chunks), len(wantTexts))
	}
	for i, chunk := range out.Chunks {
		if chunk.Data != nil {
			t.Fatalf("Chunks[%d].Data = %v, want nil", i, chunk.Data)
		}
		if chunk.Text != wantTexts[i] {
			t.Fatalf("Chunks[%d].Text = %q, want %q", i, chunk.Text, wantTexts[i])
		}
	}
}

func TestMapRecordingList(t *testing.T) {
	next := "next-token"
	input := talkRecordingList{
		Recordings: []talkRecording{
			{
				ID:                "k1",
				Key:               "key-1",
				Title:             "Standup\x1b[31m",
				CreatedDate:       "d1",
				ModifiedDate:      "d2",
				RoomName:          "room\x1b[0m",
				ParticipantsCount: 2,
				Duration:          60,
				Size:              100,
				CanBeRemoved:      true,
				Participants: []talkUserRef{
					{UserInfo: &talkUserInfo{Key: "p1", FirstName: "Alice", Surname: "Smith"}},
					{IsAnonymous: true, AnonymousID: "anon-1", AnonymousName: "Guest"},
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
	if out.Recordings[0].Key != "k1" {
		t.Fatalf("Key = %q, want k1 (from id)", out.Recordings[0].Key)
	}
	if out.Recordings[0].Participants[0].Name != "Alice Smith" {
		t.Fatalf("Participant name = %q, want 'Alice Smith'", out.Recordings[0].Participants[0].Name)
	}
	if out.Recordings[0].Participants[1].Name != "Guest" {
		t.Fatalf("Anonymous participant name = %q, want Guest", out.Recordings[0].Participants[1].Name)
	}
	if out.NextPageToken == nil || *out.NextPageToken != "next-token" {
		t.Fatalf("NextPageToken mismatch: %+v", out.NextPageToken)
	}
	if out.Recordings[0].ParticipantsCount != 2 || out.Recordings[0].Duration != 60 {
		t.Fatalf("numeric fields not preserved: %+v", out.Recordings[0])
	}
}

// TestMapRecordingListKeyFallback verifies the recording identifier falls back
// from the upstream `id` to the upstream `key` when `id` is absent.
func TestMapRecordingListKeyFallback(t *testing.T) {
	withID := mapRecordingList(talkRecordingList{Recordings: []talkRecording{{ID: "id-1", Key: "key-1"}}})
	if withID.Recordings[0].Key != "id-1" {
		t.Fatalf("with id: Key = %q, want id-1", withID.Recordings[0].Key)
	}
	noID := mapRecordingList(talkRecordingList{Recordings: []talkRecording{{Key: "key-1"}}})
	if noID.Recordings[0].Key != "key-1" {
		t.Fatalf("without id: Key = %q, want key-1", noID.Recordings[0].Key)
	}
}

func TestMapRecordingListEmpty(t *testing.T) {
	out := mapRecordingList(talkRecordingList{})
	if len(out.Recordings) != 0 || out.Recordings == nil {
		t.Fatalf("expected empty non-nil recordings, got %+v", out.Recordings)
	}
}

func TestMapUserList(t *testing.T) {
	next := "next"
	input := talkUserList{
		Users: []talkUser{
			{Key: "u1", FirstName: "Alice\x1b[31m", Surname: "Smith", Email: "a@x", Post: "Eng"},
			{Key: "u2"},
		},
		NextPageToken: &next,
	}

	out := mapUserList(input)
	if len(out.Users) != 2 {
		t.Fatalf("len(users) = %d, want 2", len(out.Users))
	}
	if out.Users[0].FirstName != "Alice" {
		t.Fatalf("FirstName not sanitized: %q", out.Users[0].FirstName)
	}
	if out.Users[0].Email != "a@x" || out.Users[0].Post != "Eng" {
		t.Fatalf("email/post mismatch: %+v", out.Users[0])
	}
	if out.NextPageToken == nil || *out.NextPageToken != "next" {
		t.Fatalf("NextPageToken mismatch: %+v", out.NextPageToken)
	}
}

// TestMapUserListRoleDerivation covers every branch of userRole: role from
// roleInfos[0].title (winning over roles), fallback to roles[0], sanitization
// of both sources, empty-array/blank-title fallback, and the neither-present
// empty case (SPEC §4.1).
func TestMapUserListRoleDerivation(t *testing.T) {
	tests := []struct {
		name     string
		user     talkUser
		wantRole string
	}{
		{
			name:     "role from roleInfos title (wins over roles)",
			user:     talkUser{RoleInfos: []talkRoleInfo{{Title: "Manager"}}, Roles: []string{"Fallback"}},
			wantRole: "Manager",
		},
		{
			name:     "role from roleInfos title sanitized",
			user:     talkUser{RoleInfos: []talkRoleInfo{{Title: "Manager\x1b[31m"}}},
			wantRole: "Manager",
		},
		{
			name:     "fallback to roles[0] when roleInfos absent",
			user:     talkUser{Roles: []string{"Engineer"}},
			wantRole: "Engineer",
		},
		{
			name:     "fallback roles[0] sanitized",
			user:     talkUser{Roles: []string{"Engineer\x1b[31m"}},
			wantRole: "Engineer",
		},
		{
			name:     "empty roleInfos array falls back to roles",
			user:     talkUser{RoleInfos: []talkRoleInfo{}, Roles: []string{"Lead"}},
			wantRole: "Lead",
		},
		{
			name:     "blank roleInfos title falls back to roles",
			user:     talkUser{RoleInfos: []talkRoleInfo{{Title: ""}}, Roles: []string{"Lead"}},
			wantRole: "Lead",
		},
		{
			name:     "neither present yields empty role",
			user:     talkUser{Key: "u4"},
			wantRole: "",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			out := mapUserList(talkUserList{Users: []talkUser{testCase.user}})
			if len(out.Users) != 1 {
				t.Fatalf("len(users) = %d, want 1", len(out.Users))
			}
			if out.Users[0].Role != testCase.wantRole {
				t.Fatalf("Role = %q, want %q", out.Users[0].Role, testCase.wantRole)
			}
		})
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
	// Sanity: the upstream structs decode from the exact camelCase JSON keys of
	// the real Kontur Talk API, so a full round-trip through encoding/json works
	// for the client path.
	raw := `{"status":"ok","statusMessage":"","tracks":[{"trackId":"t",
		"speaker":{"anonymousId":"spk","anonymousName":"s","userInfo":{"key":"u","firstname":"S","surname":"N"}},
		"chunks":[{"chunkId":"c","text":"hi","words":[
			{"startTimeOffsetInMillis":0,"endTimeOffsetInMillis":5,"text":"hi","confidence":0.9}]}]}],
		"errors":[{"startTime":"0","endTime":"1","message":"err"}],"transcriptId":"id"}`
	var transcript talkTranscript
	if err := json.Unmarshal([]byte(raw), &transcript); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if transcript.Status != "ok" || transcript.Tracks[0].Speaker.UserInfo.Key != "u" ||
		transcript.Tracks[0].Speaker.AnonymousName != "s" || transcript.Tracks[0].Chunks[0].Text != "hi" ||
		len(transcript.Tracks[0].Chunks[0].Words) != 1 || transcript.Errors[0].Message != "err" {
		t.Fatalf("round-trip mismatch: %+v", transcript)
	}
}
