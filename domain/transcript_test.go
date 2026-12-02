package domain

import "testing"

func TestTranscriptConstruction(t *testing.T) {
	tr := Transcript{
		Status:        "completed",
		StatusMessage: "ok",
		TranscriptID:  "t1",
		Tracks: []Track{
			{
				TrackID: "trk1",
				Speaker: "Alice",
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
			{Code: "E1", Message: "partial"},
		},
	}

	if tr.Status != "completed" || tr.TranscriptID != "t1" {
		t.Fatalf("transcript fields mismatch: %+v", tr)
	}
	if len(tr.Tracks) != 1 || tr.Tracks[0].Speaker != "Alice" {
		t.Fatalf("tracks mismatch: %+v", tr.Tracks)
	}
	chunk := tr.Tracks[0].Chunks[0]
	if chunk.ChunkID != "c1" || chunk.EndTimeOffsetInMillis != 1500 || chunk.Text != "hello" {
		t.Fatalf("chunk mismatch: %+v", chunk)
	}
	if len(chunk.Words) != 1 || chunk.Words[0].Text != "hello" {
		t.Fatalf("words mismatch: %+v", chunk.Words)
	}
	if len(tr.Errors) != 1 || tr.Errors[0].Code != "E1" {
		t.Fatalf("errors mismatch: %+v", tr.Errors)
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
