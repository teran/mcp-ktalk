package domain

import (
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
			{Type: "paragraph", Timestamp: "2024-01-01T09:00:00Z", Version: 1, Text: "outcome", HiddenStatus: "visible"},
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
