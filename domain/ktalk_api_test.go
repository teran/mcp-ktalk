package domain

import (
	"context"
	"errors"
	"testing"
)

// fakeKtalkAPI is a minimal in-memory implementation of the KtalkAPI port used
// to verify the interface contract compiles and is satisfied.
type fakeKtalkAPI struct {
	listFn       func(ctx context.Context, space Space, filter ListRecordingsFilter) (RecordingList, error)
	transcriptFn func(ctx context.Context, space Space, recordingKey string) (Transcript, error)
	summaryFn    func(ctx context.Context, space Space, recordingKey string, t SummarizationType) (Summary, error)
	usersFn      func(ctx context.Context, space Space, filter SearchUsersFilter) (UserList, error)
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

func (f *fakeKtalkAPI) SearchUsers(ctx context.Context, space Space, filter SearchUsersFilter) (UserList, error) {
	return f.usersFn(ctx, space, filter)
}

// compile-time assertion that the fake satisfies the port.
var _ KtalkAPI = (*fakeKtalkAPI)(nil)

func TestKtalkAPIInterface(t *testing.T) {
	space, err := NewSpace("acme")
	if err != nil {
		t.Fatalf("NewSpace: %v", err)
	}

	api := newInterfaceFake(space)
	ctx := context.Background()

	t.Run("ListRecordings", func(t *testing.T) { checkListRecordings(ctx, t, api, space) })
	t.Run("GetTranscript", func(t *testing.T) { checkGetTranscript(ctx, t, api, space) })
	t.Run("GetSummary", func(t *testing.T) { checkGetSummary(ctx, t, api, space) })
	t.Run("SearchUsers", func(t *testing.T) { checkSearchUsers(ctx, t, api, space) })
}

// newInterfaceFake builds a fakeKtalkAPI whose methods verify the port contract
// and return canned results.
func newInterfaceFake(space Space) *fakeKtalkAPI {
	next := "next"

	return &fakeKtalkAPI{
		listFn: func(_ context.Context, got Space, _ ListRecordingsFilter) (RecordingList, error) {
			if got != space {
				return RecordingList{}, errSpaceMismatch
			}

			return RecordingList{Recordings: []Recording{{Key: "k", Title: space.String()}}, NextPageToken: &next}, nil
		},
		transcriptFn: func(_ context.Context, got Space, key string) (Transcript, error) {
			if got != space || key != "key-1" {
				return Transcript{}, errKeyMismatch
			}

			return Transcript{TranscriptID: key}, nil
		},
		summaryFn: func(_ context.Context, got Space, key string, typ SummarizationType) (Summary, error) {
			if got != space || key != "key-1" || typ != SummarizationTypeProtocol {
				return Summary{}, errKeyMismatch
			}

			return Summary{SummaryID: key, Status: typ.String()}, nil
		},
		usersFn: func(_ context.Context, got Space, _ SearchUsersFilter) (UserList, error) {
			if got != space {
				return UserList{}, errSpaceMismatch
			}

			return UserList{Users: []User{{Key: "u1"}}}, nil
		},
	}
}

func checkListRecordings(ctx context.Context, t *testing.T, api KtalkAPI, space Space) {
	t.Helper()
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
}

func checkGetTranscript(ctx context.Context, t *testing.T, api KtalkAPI, space Space) {
	t.Helper()
	tr, err := api.GetTranscript(ctx, space, "key-1")
	if err != nil {
		t.Fatalf("GetTranscript: %v", err)
	}
	if tr.TranscriptID != "key-1" {
		t.Fatalf("GetTranscript result mismatch: %+v", tr)
	}
}

func checkGetSummary(ctx context.Context, t *testing.T, api KtalkAPI, space Space) {
	t.Helper()
	sm, err := api.GetSummary(ctx, space, "key-1", SummarizationTypeProtocol)
	if err != nil {
		t.Fatalf("GetSummary: %v", err)
	}
	if sm.SummaryID != "key-1" || sm.Status != "protocol" {
		t.Fatalf("GetSummary result mismatch: %+v", sm)
	}
}

func checkSearchUsers(ctx context.Context, t *testing.T, api KtalkAPI, space Space) {
	t.Helper()
	users, err := api.SearchUsers(ctx, space, SearchUsersFilter{})
	if err != nil {
		t.Fatalf("SearchUsers: %v", err)
	}
	if len(users.Users) != 1 || users.Users[0].Key != "u1" {
		t.Fatalf("SearchUsers result mismatch: %+v", users)
	}
}

var (
	errSpaceMismatch = errors.New("space mismatch")
	errKeyMismatch   = errors.New("key mismatch")
)
