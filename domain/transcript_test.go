package domain

import "testing"

func TestTranscriptConstruction(t *testing.T) {
	transcript := Transcript{
		Status:        "completed",
		StatusMessage: "ok",
		TranscriptID:  "t1",
		Tracks: []Track{
			{
				TrackID: "trk1",
				Speaker: Speaker{UserKey: "u1", FirstName: "Alice"},
				Chunks: []Chunk{
					{
						ChunkID:                 "c1",
						TimeOffsetInMillis:      0,
						StartTimeOffsetInMillis: 0,
						EndTimeOffsetInMillis:   1500,
						Text:                    "hello",
						Confidence:              0.99,
						Words: []Word{
							{Start: 0, End: 300, Text: "hello", Confidence: 0.99},
						},
					},
				},
			},
		},
		Errors: []Error{
			{StartTime: "0", EndTime: "1", Message: "partial"},
		},
	}

	if transcript.Status != "completed" || transcript.TranscriptID != "t1" {
		t.Fatalf("transcript fields mismatch: %+v", transcript)
	}
	if len(transcript.Tracks) != 1 || transcript.Tracks[0].Speaker.FirstName != "Alice" {
		t.Fatalf("tracks mismatch: %+v", transcript.Tracks)
	}
	chunk := transcript.Tracks[0].Chunks[0]
	if chunk.ChunkID != "c1" || chunk.EndTimeOffsetInMillis != 1500 || chunk.Text != "hello" {
		t.Fatalf("chunk mismatch: %+v", chunk)
	}
	if len(chunk.Words) != 1 || chunk.Words[0].Text != "hello" {
		t.Fatalf("words mismatch: %+v", chunk.Words)
	}
	if len(transcript.Errors) != 1 || transcript.Errors[0].Message != "partial" {
		t.Fatalf("errors mismatch: %+v", transcript.Errors)
	}
}

func TestEmptyTranscript(t *testing.T) {
	var tr Transcript
	if tr.Tracks != nil || tr.Errors != nil {
		t.Fatal("zero-value Transcript should have nil slices")
	}
	if tr.TranscriptID != "" || tr.Status != "" {
		t.Fatal("zero-value Transcript scalar fields should be empty")
	}
}
