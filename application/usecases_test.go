package application

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/teran/mcp-ktalk/domain"
)

func newTestUseCases(api domain.KtalkAPI) *UseCases {
	return NewUseCases(api, []domain.Space{"acme", "globex"})
}

func TestNewUseCasesAndListSpaces(t *testing.T) {
	uc := newTestUseCases(&fakeKtalkAPI{})
	if uc == nil {
		t.Fatal("NewUseCases returned nil")
	}
	got := uc.ListSpaces()
	want := []domain.Space{"acme", "globex"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ListSpaces() = %v, want %v", got, want)
	}
}

func TestListSpacesEmpty(t *testing.T) {
	uc := NewUseCases(&fakeKtalkAPI{}, nil)
	got := uc.ListSpaces()
	if len(got) != 0 {
		t.Fatalf("ListSpaces() = %v, want empty", got)
	}
}

func TestListRecordings_OK(t *testing.T) {
	api := &fakeKtalkAPI{}
	uc := newTestUseCases(api)
	ctx := context.Background()

	got, err := uc.ListRecordings(ctx, "acme", domain.ListRecordingsFilter{Top: 30})
	if err != nil {
		t.Fatalf("ListRecordings: %v", err)
	}
	if len(got.Recordings) != 1 || got.Recordings[0].Key != "k1" {
		t.Fatalf("ListRecordings result mismatch: %+v", got)
	}
	if len(api.calls) != 1 || api.calls[0].space != "acme" {
		t.Fatalf("ListRecordings not forwarded with space acme: %+v", api.calls)
	}
}

func TestListRecordings_InvalidSpace(t *testing.T) {
	api := &fakeKtalkAPI{}
	useCases := newTestUseCases(api)

	cases := []struct {
		name  string
		space string
	}{
		{"empty", ""},
		{"malformed", "Bad_Space!"},
		{"not-configured", "other"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := useCases.ListRecordings(context.Background(), tc.space, domain.ListRecordingsFilter{})
			assertValidationError(t, err)
			if len(api.calls) != 0 {
				t.Fatalf("port must not be called for invalid space, got %d calls", len(api.calls))
			}
		})
	}
}

func TestListRecordings_InvalidFilter(t *testing.T) {
	uc := newTestUseCases(&fakeKtalkAPI{})
	_, err := uc.ListRecordings(context.Background(), "acme", domain.ListRecordingsFilter{Top: 5000})
	assertValidationError(t, err)
}

func TestListRecordings_UpstreamError(t *testing.T) {
	sentinel := errors.New("upstream boom")
	api := &fakeKtalkAPI{listFn: func(context.Context, domain.Space,
		domain.ListRecordingsFilter,
	) (domain.RecordingList, error) {
		return domain.RecordingList{}, sentinel
	}}
	uc := newTestUseCases(api)

	_, err := uc.ListRecordings(context.Background(), "acme", domain.ListRecordingsFilter{})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected upstream error to pass through, got %v", err)
	}
	if _, ok := err.(*ValidationError); ok {
		t.Fatalf("upstream error must not be a ValidationError")
	}
}

func TestGetTranscript_OK(t *testing.T) {
	api := &fakeKtalkAPI{}
	uc := newTestUseCases(api)

	tr, err := uc.GetTranscript(context.Background(), "acme", "rec-1")
	if err != nil {
		t.Fatalf("GetTranscript: %v", err)
	}
	if tr.TranscriptID != "rec-1" {
		t.Fatalf("GetTranscript result mismatch: %+v", tr)
	}
	if len(api.calls) != 1 || api.calls[0].key != "rec-1" {
		t.Fatalf("GetTranscript not forwarded: %+v", api.calls)
	}
}

func TestGetTranscript_Validation(t *testing.T) {
	api := &fakeKtalkAPI{}
	useCases := newTestUseCases(api)

	for _, tc := range []struct{ space, key string }{
		{"acme", ""},      // empty recording key
		{"nope", "rec-1"}, // space not configured
		{"", "rec-1"},     // empty space
	} {
		_, err := useCases.GetTranscript(context.Background(), tc.space, tc.key)
		assertValidationError(t, err)
	}
	if len(api.calls) != 0 {
		t.Fatalf("port must not be called on validation failure, got %d calls", len(api.calls))
	}
}

func TestGetSummary_OK(t *testing.T) {
	api := &fakeKtalkAPI{}
	uc := newTestUseCases(api)

	sm, err := uc.GetSummary(context.Background(), "acme", "rec-1", "protocol")
	if err != nil {
		t.Fatalf("GetSummary: %v", err)
	}
	if sm.SummaryID != "rec-1" || sm.Status != "protocol" {
		t.Fatalf("GetSummary result mismatch: %+v", sm)
	}
	if len(api.calls) != 1 || api.calls[0].typ != domain.SummarizationTypeProtocol {
		t.Fatalf("GetSummary not forwarded with protocol type: %+v", api.calls)
	}
}

func TestGetSummary_InvalidSummarizationType(t *testing.T) {
	api := &fakeKtalkAPI{}
	uc := newTestUseCases(api)

	for _, typ := range []string{"", "verylong"} {
		_, err := uc.GetSummary(context.Background(), "acme", "rec-1", typ)
		assertValidationError(t, err)
	}
	if len(api.calls) != 0 {
		t.Fatalf("port must not be called for invalid summarization_type, got %d calls", len(api.calls))
	}
}

func TestGetSummary_EmptyRecordingKey(t *testing.T) {
	uc := newTestUseCases(&fakeKtalkAPI{})
	_, err := uc.GetSummary(context.Background(), "acme", "", "shortSummary")
	assertValidationError(t, err)
}

func TestGetSummary_InvalidSpace(t *testing.T) {
	api := &fakeKtalkAPI{}
	uc := newTestUseCases(api)
	_, err := uc.GetSummary(context.Background(), "evil", "rec-1", "shortSummary")
	assertValidationError(t, err)
	if len(api.calls) != 0 {
		t.Fatalf("port must not be called for invalid space")
	}
}

func TestGetMeetingContext_OK(t *testing.T) {
	api := &fakeKtalkAPI{}
	uc := newTestUseCases(api)

	meetingCtx, err := uc.GetMeetingContext(context.Background(), "acme", "rec-1", "")
	if err != nil {
		t.Fatalf("GetMeetingContext: %v", err)
	}
	if meetingCtx.Summary.SummaryID != "rec-1" || meetingCtx.Summary.Status != "shortSummary" {
		t.Fatalf("meeting context summary mismatch: %+v", meetingCtx.Summary)
	}
	if meetingCtx.Transcript.TranscriptID != "rec-1" {
		t.Fatalf("meeting context transcript mismatch: %+v", meetingCtx.Transcript)
	}
	// Both reads must have happened, summary defaulting to shortSummary.
	if len(api.calls) != 2 {
		t.Fatalf("expected 2 port calls, got %d: %+v", len(api.calls), api.calls)
	}
	if api.calls[0].typ != domain.SummarizationTypeShortSummary {
		t.Fatalf("default summarization_type should be shortSummary, got %q", api.calls[0].typ)
	}
}

func TestGetMeetingContext_SummaryError(t *testing.T) {
	sentinel := errors.New("summary fail")
	api := &fakeKtalkAPI{summaryFn: func(context.Context, domain.Space, string,
		domain.SummarizationType,
	) (domain.Summary, error) {
		return domain.Summary{}, sentinel
	}}
	uc := newTestUseCases(api)

	_, err := uc.GetMeetingContext(context.Background(), "acme", "rec-1", "protocol")
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected summary error to pass through, got %v", err)
	}
}

func TestGetMeetingContext_TranscriptError(t *testing.T) {
	sentinel := errors.New("transcript fail")
	api := &fakeKtalkAPI{transcriptFn: func(context.Context, domain.Space, string) (domain.Transcript, error) {
		return domain.Transcript{}, sentinel
	}}
	uc := newTestUseCases(api)

	_, err := uc.GetMeetingContext(context.Background(), "acme", "rec-1", "protocol")
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected transcript error to pass through, got %v", err)
	}
}

func TestGetMeetingContext_Validation(t *testing.T) {
	useCases := newTestUseCases(&fakeKtalkAPI{})
	for _, testCase := range []struct{ space, key, typ string }{
		{"", "rec-1", ""},
		{"nope", "rec-1", ""},
		{"acme", "", ""},
		{"acme", "rec-1", "bogus"},
	} {
		_, err := useCases.GetMeetingContext(context.Background(), testCase.space, testCase.key, testCase.typ)
		assertValidationError(t, err)
	}
}

func TestValidationErrorUnwrap(t *testing.T) {
	useCases := newTestUseCases(&fakeKtalkAPI{})
	_, err := useCases.GetTranscript(context.Background(), "", "rec-1")
	if err == nil {
		t.Fatal("expected error")
	}
	// The cause of a malformed space wraps domain.ErrInvalidSpace.
	_, err2 := useCases.GetTranscript(context.Background(), "BAD!", "rec-1")
	if !errors.Is(err2, domain.ErrInvalidSpace) {
		t.Fatalf("expected errors.Is(err, domain.ErrInvalidSpace), got %v", err2)
	}
	// Invalid summarization type unwraps to the domain sentinel.
	_, err3 := useCases.GetSummary(context.Background(), "acme", "rec-1", "bogus")
	if !errors.Is(err3, domain.ErrInvalidSummarizationType) {
		t.Fatalf("expected errors.Is(err, domain.ErrInvalidSummarizationType), got %v", err3)
	}
}

func TestSearchUsers_OK(t *testing.T) {
	api := &fakeKtalkAPI{}
	uc := newTestUseCases(api)
	list, err := uc.SearchUsers(context.Background(), "acme", domain.SearchUsersFilter{Query: "ali", Top: 10})
	if err != nil {
		t.Fatalf("SearchUsers: %v", err)
	}
	if len(list.Users) != 1 || list.Users[0].Key != "u1" {
		t.Fatalf("SearchUsers result mismatch: %+v", list)
	}
	if len(api.calls) != 1 || api.calls[0].method != "SearchUsers" {
		t.Fatalf("SearchUsers not forwarded: %+v", api.calls)
	}
	if api.calls[0].filter.Query != "ali" || api.calls[0].filter.Top != 10 {
		t.Fatalf("SearchUsers filter mismatch: %+v", api.calls[0].filter)
	}
}

func TestSearchUsers_Validation(t *testing.T) {
	api := &fakeKtalkAPI{}
	useCases := newTestUseCases(api)
	for _, testCase := range []struct {
		space  string
		filter domain.SearchUsersFilter
	}{
		{"", domain.SearchUsersFilter{}},
		{"nope", domain.SearchUsersFilter{}},
		{"BAD!", domain.SearchUsersFilter{}},
		{"acme", domain.SearchUsersFilter{Skip: -1}},
		{"acme", domain.SearchUsersFilter{Top: 5000}},
	} {
		_, err := useCases.SearchUsers(context.Background(), testCase.space, testCase.filter)
		assertValidationError(t, err)
	}
	if len(api.calls) != 0 {
		t.Fatalf("port must not be called on validation failure, got %d calls", len(api.calls))
	}
}

func TestSearchUsers_UpstreamError(t *testing.T) {
	sentinel := errors.New("users fail")
	api := &fakeKtalkAPI{usersFn: func(context.Context, domain.Space, domain.SearchUsersFilter) (domain.UserList, error) {
		return domain.UserList{}, sentinel
	}}
	uc := newTestUseCases(api)
	_, err := uc.SearchUsers(context.Background(), "acme", domain.SearchUsersFilter{})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected upstream error to pass through, got %v", err)
	}
}

func assertValidationError(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected a validation error, got nil")
	}
	if _, ok := errors.AsType[*ValidationError](err); !ok {
		t.Fatalf("expected *ValidationError, got %T: %v", err, err)
	}
}
