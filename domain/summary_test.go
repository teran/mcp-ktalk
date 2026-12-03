package domain

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestSummarizationTypeValid(t *testing.T) {
	tests := []struct {
		name string
		typ  SummarizationType
		want bool
	}{
		{name: "shortSummary", typ: SummarizationTypeShortSummary, want: true},
		{name: "protocol", typ: SummarizationTypeProtocol, want: true},
		{name: "empty", typ: SummarizationType(""), want: false},
		{name: "unknown", typ: SummarizationType("summary"), want: false},
		{name: "uppercase", typ: SummarizationType("PROTOCOL"), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.typ.Valid(); got != tt.want {
				t.Fatalf("SummarizationType(%q).Valid() = %v, want %v", tt.typ, got, tt.want)
			}
		})
	}
}

func TestParseSummarizationType(t *testing.T) {
	if typ, err := ParseSummarizationType("shortSummary"); err != nil || typ != SummarizationTypeShortSummary {
		t.Fatalf("shortSummary: typ=%q err=%v", typ, err)
	}
	if typ, err := ParseSummarizationType("protocol"); err != nil || typ != SummarizationTypeProtocol {
		t.Fatalf("protocol: typ=%q err=%v", typ, err)
	}
	typ, err := ParseSummarizationType("bogus")
	if !errors.Is(err, ErrInvalidSummarizationType) {
		t.Fatalf("bogus: err = %v, want %v", err, ErrInvalidSummarizationType)
	}
	if typ != "" {
		t.Fatalf("bogus: typ = %q, want empty", typ)
	}
}

func TestSummarizationTypeString(t *testing.T) {
	if got := SummarizationTypeShortSummary.String(); got != "shortSummary" {
		t.Fatalf("String() = %q, want %q", got, "shortSummary")
	}
	if got := SummarizationTypeProtocol.String(); got != "protocol" {
		t.Fatalf("String() = %q, want %q", got, "protocol")
	}
}

func TestSummaryConstruction(t *testing.T) {
	summary := Summary{
		SummaryID:           "s1",
		Status:              "completed",
		StartedAt:           "2024-01-01T09:00:00Z",
		Hidden:              false,
		HiddenReason:        "",
		HiddenBy:            "",
		HiddenAt:            "",
		CanChangeVisibility: true,
		Chunks: []SummaryChunk{
			{
				Type:         "paragraph",
				Timestamp:    123,
				Version:      1,
				Text:         "outcome",
				Data:         map[string]any{"headline": "H", "topics": []any{"a", "b"}},
				HiddenStatus: &HiddenStatus{IsHidden: false, HiddenReason: ""},
			},
		},
	}

	if summary.SummaryID != "s1" || summary.Status != "completed" || !summary.CanChangeVisibility {
		t.Fatalf("summary fields mismatch: %+v", summary)
	}
	if len(summary.Chunks) != 1 || summary.Chunks[0].Text != "outcome" {
		t.Fatalf("chunks mismatch: %+v", summary.Chunks)
	}
	if summary.Hidden {
		t.Fatal("expected Hidden false")
	}
	// The Data field exists on the chunk and round-trips through JSON.
	if summary.Chunks[0].Data["headline"] != "H" {
		t.Fatalf("Chunks[0].Data[headline] = %v, want H", summary.Chunks[0].Data["headline"])
	}
	b, err := json.Marshal(summary)
	if err != nil {
		t.Fatalf("marshal summary: %v", err)
	}
	var decoded Summary
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("unmarshal summary: %v", err)
	}
	if len(decoded.Chunks) != 1 || decoded.Chunks[0].Data == nil {
		t.Fatalf("decoded chunks: %+v, want 1 chunk with non-nil Data", decoded.Chunks)
	}
	if decoded.Chunks[0].Data["headline"] != "H" {
		t.Fatalf("decoded Chunks[0].Data[headline] = %v, want H", decoded.Chunks[0].Data["headline"])
	}
}

func TestEmptySummary(t *testing.T) {
	var s Summary
	if s.Chunks != nil {
		t.Fatal("zero-value Summary should have nil chunks")
	}
	if s.StartedAt != "" || s.HiddenAt != "" {
		t.Fatal("zero-value Summary timestamps should be empty strings")
	}
}
