package domain

import (
	"context"
	"testing"
)

// fakeKtalkAPI is a minimal in-memory implementation of the KtalkAPI port used
// to verify the interface contract compiles and is satisfied.
type fakeKtalkAPI struct {
	listFn       func(ctx context.Context, space Space, filter ListRecordingsFilter) (RecordingList, error)
	transcriptFn func(ctx context.Context, space Space, recordingKey string) (Transcript, error)
	summaryFn    func(ctx context.Context, space Space, recordingKey string, t SummarizationType) (Summary, error)
}

func (f *fakeKtalkAPI) ListRecordings(ctx context.Context, space Space,
	filter ListRecordingsFilter,
) (RecordingList, error) {
	return f.listFn(ctx, space, filter)
}

func (f *fakeKtalkAPI) GetTranscript(ctx context.Context, space Space, recordingKey string) (Transcript, error) {
	return f.transcriptFn(ctx, space, recordingKey)
}

func (f *fakeKtalkAPI) GetSummary(ctx context.Context, space Space, recordingKey string,
	t SummarizationType,
) (Summary, error) {
	return f.summaryFn(ctx, space, recordingKey, t)
}

// compile-time assertion that the fake satisfies the port.
var _ KtalkAPI = (*fakeKtalkAPI)(nil)

func TestKtalkAPIInterface(t *testing.T) {
	space, err := NewSpace("acme")
	if err != nil {
		t.Fatalf("NewSpace: %v", err)
	}

	api := &fakeKtalkAPI{
		listFn: func(_ context.Context, got Space, _ ListRecordingsFilter) (RecordingList, error) {
			if got != space {
				t.Errorf("ListRecordings got space %q, want %q", got, space)
			}
			next := "next"

			return RecordingList{Recordings: []Recording{{Key: "k", Title: space.String()}}, NextPageToken: &next}, nil
		},
		transcriptFn: func(_ context.Context, got Space, key string) (Transcript, error) {
			if got != space || key != "key-1" {
				t.Errorf("GetTranscript got space=%q key=%q", got, key)
			}

			return Transcript{TranscriptID: key}, nil
		},
		summaryFn: func(_ context.Context, got Space, key string, typ SummarizationType) (Summary, error) {
			if got != space || key != "key-1" || typ != SummarizationTypeProtocol {
				t.Errorf("GetSummary got space=%q key=%q type=%q", got, key, typ)
			}

			return Summary{SummaryID: key, Status: typ.String()}, nil
		},
	}

	ctx := context.Background()

	list, err := api.ListRecordings(ctx, space, ListRecordingsFilter{})
	if err != nil {
		t.Fatalf("ListRecordings: %v", err)
	}
	if len(list.Recordings) != 1 || list.Recordings[0].Title != "acme" {
		t.Fatalf("ListRecordings result mismatch: %+v", list)
	}
	if list.NextPageToken == nil || *list.NextPageToken != "next" {
		t.Fatalf("ListRecordings NextPageToken mismatch: %+v", list.NextPageToken)
	}

	tr, err := api.GetTranscript(ctx, space, "key-1")
	if err != nil {
		t.Fatalf("GetTranscript: %v", err)
	}
	if tr.TranscriptID != "key-1" {
		t.Fatalf("GetTranscript result mismatch: %+v", tr)
	}

	sm, err := api.GetSummary(ctx, space, "key-1", SummarizationTypeProtocol)
	if err != nil {
		t.Fatalf("GetSummary: %v", err)
	}
	if sm.SummaryID != "key-1" || sm.Status != "protocol" {
		t.Fatalf("GetSummary result mismatch: %+v", sm)
	}
}
