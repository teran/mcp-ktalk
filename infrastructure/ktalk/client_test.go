package ktalk

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teran/mcp-ktalk/domain"
)

// mockTransport is an in-memory mock http.RoundTripper. It performs NO real
// network I/O: each request is dispatched to a per-test handler that returns a
// prebuilt *http.Response, and every request is captured for assertions. This
// keeps the client tests fully mocked (no sockets, no outgoing connections).
type mockTransport struct {
	mu      sync.Mutex
	handler func(*http.Request) (*http.Response, error)
	got     []*http.Request
}

func (m *mockTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	m.mu.Lock()
	m.got = append(m.got, req.Clone(req.Context()))
	handler := m.handler
	m.mu.Unlock()
	if handler == nil {
		return nil, errors.New("mockTransport: no handler configured")
	}

	return handler(req)
}

// requests returns a copy of the captured requests.
func (m *mockTransport) requests() []*http.Request {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]*http.Request(nil), m.got...)
}

// newTestClient builds a Client whose underlying transport is the mock, with
// the given handler and configured spaces.
func newTestClient(t *testing.T, handler func(*http.Request) (*http.Response, error),
	spaces []domain.Space,
) (*Client, *mockTransport) {
	t.Helper()
	transport := &mockTransport{handler: handler}
	client, err := NewClient("talkusr.testtoken", func() []domain.Space { return spaces }, "1.2.3",
		WithHTTPClient(&http.Client{Transport: transport}))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	return client, transport
}

// jsonResponse builds a handler returning a JSON response with the given status
// and body.
func jsonResponse(status int, body string) func(*http.Request) (*http.Response, error) {
	return func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: status,
			Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	}
}

// statusResponse builds a handler returning an empty response with the given
// status (used for the error-mapping tests).
func statusResponse(status int) func(*http.Request) (*http.Response, error) {
	return func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: status,
			Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader("")),
			Request:    req,
		}, nil
	}
}

func testSpace(t *testing.T, s string) domain.Space {
	t.Helper()
	sp, err := domain.NewSpace(s)
	if err != nil {
		t.Fatalf("NewSpace(%q): %v", s, err)
	}

	return sp
}

func TestNewClientValidation(t *testing.T) {
	spaces := func() []domain.Space { return nil }
	if _, err := NewClient("", spaces, "1.0.0"); err == nil {
		t.Fatal("expected error for empty token")
	}
	if _, err := NewClient("tok", nil, "1.0.0"); err == nil {
		t.Fatal("expected error for nil spaces provider")
	}
	if _, err := NewClient("tok", spaces, ""); err == nil {
		t.Fatal("expected error for empty app version")
	}
}

func TestClientSetsAuthAndUserAgent(t *testing.T) {
	client, transport := newTestClient(t,
		jsonResponse(200, `{"recordings":[],"next_page_token":null,"prev_page_token":null}`),
		[]domain.Space{testSpace(t, "acme")})

	ctx := WithRequestID(context.Background(), "req-123")
	if _, err := client.ListRecordings(ctx, testSpace(t, "acme"), domain.ListRecordingsFilter{}); err != nil {
		t.Fatalf("ListRecordings: %v", err)
	}

	reqs := transport.requests()
	if len(reqs) != 1 {
		t.Fatalf("expected 1 request, got %d", len(reqs))
	}
	req := reqs[0]
	if got := req.Header.Get("X-Auth-Token"); got != "talkusr.testtoken" {
		t.Fatalf("X-Auth-Token = %q, want the full PAT verbatim", got)
	}
	wantUA := "mcp-ktalk/1.2.3 (https://github.com/teran/mcp-ktalk)"
	if got := req.Header.Get("User-Agent"); got != wantUA {
		t.Fatalf("User-Agent = %q, want %q", got, wantUA)
	}
	if got := req.Header.Get("X-Request-ID"); got != "req-123" {
		t.Fatalf("X-Request-ID = %q, want req-123", got)
	}
}

func TestClientDoesNotFollowRedirect(t *testing.T) {
	// The mock serves exactly one response (a 302). With redirect-following
	// disabled the client must NOT issue a second request to the Location; it
	// surfaces the 3xx as an upstream error instead.
	client, transport := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusFound,
			Status:     "302 Found",
			Header:     http.Header{"Location": []string{"/redirect-target"}},
			Body:       io.NopCloser(strings.NewReader("")),
			Request:    req,
		}, nil
	}, []domain.Space{testSpace(t, "acme")})

	_, err := client.ListRecordings(context.Background(), testSpace(t, "acme"), domain.ListRecordingsFilter{})
	if err == nil {
		t.Fatal("expected an error when redirect-following is disabled")
	}
	var kerr *Error
	if !errors.As(err, &kerr) || kerr.Kind != KindUpstream {
		t.Fatalf("error = %v, want KindUpstream", err)
	}
	if len(transport.requests()) != 1 {
		t.Fatalf("redirect target must not be hit; got %d requests", len(transport.requests()))
	}
}

func TestClientFilterQueryParams(t *testing.T) {
	var gotQuery url.Values
	client, transport := newTestClient(t, func(r *http.Request) (*http.Response, error) {
		gotQuery = r.URL.Query()

		return jsonResponse(200, `{"recordings":[],"next_page_token":null,"prev_page_token":null}`)(r)
	}, []domain.Space{testSpace(t, "acme")})

	filter := domain.ListRecordingsFilter{
		StartFrom:           "2026-01-01T00:00:00Z",
		StartTo:             "2026-02-01T00:00:00Z",
		Query:               "budget",
		Title:               "Standup",
		MaxParticipantCount: 5,
		Top:                 40,
		OrderMode:           domain.OrderModeByTimeNewFirst,
		PageToken:           "tok1",
	}
	if _, err := client.ListRecordings(context.Background(), testSpace(t, "acme"), filter); err != nil {
		t.Fatalf("ListRecordings: %v", err)
	}
	if len(transport.requests()) != 1 {
		t.Fatalf("expected 1 request, got %d", len(transport.requests()))
	}

	checks := map[string]string{
		"start_from":            "2026-01-01T00:00:00Z",
		"start_to":              "2026-02-01T00:00:00Z",
		"query":                 "budget",
		"title":                 "Standup",
		"max_participant_count": "5",
		"top":                   "40",
		"order_mode":            "by_time_new_first",
		"page_token":            "tok1",
	}
	for k, want := range checks {
		if got := gotQuery.Get(k); got != want {
			t.Fatalf("query param %q = %q, want %q (full: %v)", k, got, want, gotQuery)
		}
	}
}

func TestClientRejectsNonConfiguredSpace(t *testing.T) {
	// Only "acme" is configured. The client must reject "globex" up-front and
	// never reach the transport.
	client, transport := newTestClient(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("transport should not be hit for a rejected space")

		return nil, errors.New("transport must not be hit for a rejected space")
	}, []domain.Space{testSpace(t, "acme")})

	_, err := client.ListRecordings(context.Background(), testSpace(t, "globex"), domain.ListRecordingsFilter{})
	if err == nil {
		t.Fatal("expected a Validation error for a non-configured space")
	}
	var kerr *Error
	if !errors.As(err, &kerr) || kerr.Kind != KindValidation {
		t.Fatalf("error = %v, want KindValidation", err)
	}
	if len(transport.requests()) != 0 {
		t.Fatalf("transport must not be hit; got %d requests", len(transport.requests()))
	}
}

func TestClientStatusMapping(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		wantKind ErrorKind
	}{
		{name: "unauthorized", status: 401, wantKind: KindAuthentication},
		{name: "forbidden", status: 403, wantKind: KindPermission},
		{name: "not found", status: 404, wantKind: KindNotFound},
		{name: "rate limit", status: 429, wantKind: KindRateLimit},
		{name: "request timeout", status: 408, wantKind: KindTransient},
		{name: "server error", status: 500, wantKind: KindUpstream},
		{name: "bad gateway", status: 502, wantKind: KindUpstream},
		{name: "other 4xx", status: 400, wantKind: KindUpstream},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			c, _ := newTestClient(t, statusResponse(testCase.status), []domain.Space{testSpace(t, "acme")})

			_, err := c.ListRecordings(context.Background(), testSpace(t, "acme"), domain.ListRecordingsFilter{})
			if err == nil {
				t.Fatalf("expected error for status %d", testCase.status)
			}
			var kerr *Error
			if !errors.As(err, &kerr) {
				t.Fatalf("error = %v, want *Error", err)
			}
			if kerr.Kind != testCase.wantKind {
				t.Fatalf("status %d: Kind = %q, want %q", testCase.status, kerr.Kind, testCase.wantKind)
			}
			if kerr.StatusCode != testCase.status {
				t.Fatalf("status %d: StatusCode = %d, want %d", testCase.status, kerr.StatusCode, testCase.status)
			}
		})
	}
}

// timeoutNetError is a net.Error reporting Timeout()=true, used to exercise the
// transient classification without any real network.
type timeoutNetError struct{}

func (timeoutNetError) Error() string   { return "mock timeout" }
func (timeoutNetError) Timeout() bool   { return true }
func (timeoutNetError) Temporary() bool { return true }

func TestClientTimeoutIsTransient(t *testing.T) {
	// A transport error that is a timed-out net.Error must map to KindTransient.
	c, _ := newTestClient(t, func(*http.Request) (*http.Response, error) {
		return nil, timeoutNetError{}
	}, []domain.Space{testSpace(t, "acme")})

	_, err := c.ListRecordings(context.Background(), testSpace(t, "acme"), domain.ListRecordingsFilter{})
	if err == nil {
		t.Fatal("expected a timeout error")
	}
	var kerr *Error
	if !errors.As(err, &kerr) || kerr.Kind != KindTransient {
		t.Fatalf("error = %v, want KindTransient", err)
	}
}

func TestClientContextDeadlineIsTransient(t *testing.T) {
	// A context deadline exceeded surfaces as a transient error via the
	// transport error path.
	c, _ := newTestClient(t, func(*http.Request) (*http.Response, error) {
		return nil, context.DeadlineExceeded
	}, []domain.Space{testSpace(t, "acme")})

	_, err := c.ListRecordings(context.Background(), testSpace(t, "acme"), domain.ListRecordingsFilter{})
	if err == nil {
		t.Fatal("expected a transient error")
	}
	var kerr *Error
	if !errors.As(err, &kerr) || kerr.Kind != KindTransient {
		t.Fatalf("error = %v, want KindTransient", err)
	}
}

func TestClientGetTranscript(t *testing.T) {
	var gotPath string
	client, transport := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		gotPath = req.URL.Path

		return jsonResponse(200, `{
			"status":"ok","statusMessage":"","transcriptId":"tr-1",
			"tracks":[{"trackId":"t1","speaker":{"userInfo":{"key":"u1","firstname":"\u001b[31mAlice\u001b[0m"}},"chunks":[
				{"chunkId":"c1","text":"hello \u001b[1mworld\u001b[0m","words":[
					{"startTimeOffsetInMillis":0,"endTimeOffsetInMillis":5,"text":"hello","confidence":0.9}],"confidence":0.8}]}],
			"errors":[]}`)(req)
	}, []domain.Space{testSpace(t, "acme")})

	transcript, err := client.GetTranscript(context.Background(), testSpace(t, "acme"), "rec-1")
	if err != nil {
		t.Fatalf("GetTranscript: %v", err)
	}
	if len(transport.requests()) != 1 {
		t.Fatalf("expected 1 request, got %d", len(transport.requests()))
	}
	if gotPath != "/api/recordings/rec-1/transcript" {
		t.Fatalf("path = %q, want /api/recordings/rec-1/transcript", gotPath)
	}
	if transcript.TranscriptID != "tr-1" {
		t.Fatalf("TranscriptID = %q", transcript.TranscriptID)
	}
	if transcript.Tracks[0].Speaker.FirstName != "Alice" {
		t.Fatalf("speaker not sanitized: %q", transcript.Tracks[0].Speaker.FirstName)
	}
	if transcript.Tracks[0].Speaker.UserKey != "u1" {
		t.Fatalf("speaker user key = %q, want u1", transcript.Tracks[0].Speaker.UserKey)
	}
	if transcript.Tracks[0].Chunks[0].Text != "hello world" {
		t.Fatalf("chunk text not sanitized: %q", transcript.Tracks[0].Chunks[0].Text)
	}
	if transcript.Tracks[0].Chunks[0].Words[0].Text != "hello" {
		t.Fatalf("word text not sanitized: %q", transcript.Tracks[0].Chunks[0].Words[0].Text)
	}
}

func TestClientGetSummary(t *testing.T) {
	var gotPath, gotRawQuery string
	client, transport := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		gotPath = req.URL.Path
		gotRawQuery = req.URL.RawQuery

		return jsonResponse(200, `{
			"summaryId":"sm-1","status":"done","startedAt":"2026-01-01T00:00:00Z",
			"chunks":[
				{"type":"text","timestamp":0,"version":1,
					"text":"outcome \u001b[31mdecided\u001b[0m","hiddenStatus":{"isHidden":false}},
				{"type":"briefsummaryWithHighlights","timestamp":1,"version":2,
					"text":"{\"headline\":\"H\",\"summary\":\"S\"}"}
			],
			"hidden":false,"hiddenReason":"","hiddenBy":null,"hiddenAt":"","canChangeVisibility":true}`)(req)
	}, []domain.Space{testSpace(t, "acme")})

	summary, err := client.GetSummary(context.Background(), testSpace(t, "acme"), "rec-1",
		domain.SummarizationTypeProtocol)
	if err != nil {
		t.Fatalf("GetSummary: %v", err)
	}
	if len(transport.requests()) != 1 {
		t.Fatalf("expected 1 request, got %d", len(transport.requests()))
	}
	// The summarization type is a PATH SEGMENT, not a query param.
	if gotPath != "/api/recordings/rec-1/summary/protocol" {
		t.Fatalf("path = %q, want /api/recordings/rec-1/summary/protocol", gotPath)
	}
	// The query string must no longer carry summarization_type.
	if gotRawQuery != "" {
		t.Fatalf("raw query = %q, want empty (summarization_type must not be a query param)", gotRawQuery)
	}
	if summary.SummaryID != "sm-1" {
		t.Fatalf("SummaryID = %q", summary.SummaryID)
	}
	if summary.Chunks[0].Text != "outcome decided" {
		t.Fatalf("summary text not sanitized: %q", summary.Chunks[0].Text)
	}
	// A JSON-blob chunk decodes best-effort into Data on the client path too.
	if summary.Chunks[1].Data == nil ||
		summary.Chunks[1].Data["headline"] != "H" || summary.Chunks[1].Data["summary"] != "S" {
		t.Fatalf("Chunks[1].Data = %v, want headline=H summary=S", summary.Chunks[1].Data)
	}
	if !summary.CanChangeVisibility {
		t.Fatal("CanChangeVisibility should be true")
	}
}

func TestClientGetSummaryTypeAsPathSegment(t *testing.T) {
	tests := []struct {
		name     string
		typ      domain.SummarizationType
		wantPath string
	}{
		{
			name: "short summary", typ: domain.SummarizationTypeShortSummary,
			wantPath: "/api/recordings/rec-1/summary/shortSummary",
		},
		{
			name: "protocol", typ: domain.SummarizationTypeProtocol,
			wantPath: "/api/recordings/rec-1/summary/protocol",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var gotPath, gotRawQuery string
			client, transport := newTestClient(t, func(req *http.Request) (*http.Response, error) {
				gotPath = req.URL.Path
				gotRawQuery = req.URL.RawQuery

				return jsonResponse(200, `{
					"summaryId":"sm-1","status":"done","startedAt":"2026-01-01T00:00:00Z",
					"chunks":[],"hidden":false,"hiddenReason":"","hiddenBy":null,"hiddenAt":"","canChangeVisibility":true}`)(req)
			}, []domain.Space{testSpace(t, "acme")})

			if _, err := client.GetSummary(context.Background(), testSpace(t, "acme"), "rec-1", testCase.typ); err != nil {
				t.Fatalf("GetSummary(%s): %v", testCase.typ, err)
			}
			if len(transport.requests()) != 1 {
				t.Fatalf("expected 1 request, got %d", len(transport.requests()))
			}
			if gotPath != testCase.wantPath {
				t.Fatalf("path = %q, want %q", gotPath, testCase.wantPath)
			}
			// Type must be a path segment, never a query param.
			if gotRawQuery != "" {
				t.Fatalf("raw query = %q, want empty", gotRawQuery)
			}
		})
	}
}

func TestClientListRecordingsMaps(t *testing.T) {
	client, transport := newTestClient(t, jsonResponse(200, `{"recordings":[{"id":"k1","key":"key-1",
		"title":"Standup\u001b[31m","roomName":"r1","participantsCount":2,
		"duration":60,"size":100,"canBeRemoved":true,
		"participants":[{"userInfo":{"key":"p1","firstname":"Alice","surname":"Smith"}}]}],
		"nextPageToken":"next","prevPageToken":null}`), []domain.Space{testSpace(t, "acme")})

	list, err := client.ListRecordings(context.Background(), testSpace(t, "acme"), domain.ListRecordingsFilter{})
	if err != nil {
		t.Fatalf("ListRecordings: %v", err)
	}
	if len(transport.requests()) != 1 {
		t.Fatalf("expected 1 request, got %d", len(transport.requests()))
	}
	if len(list.Recordings) != 1 {
		t.Fatalf("got %d recordings", len(list.Recordings))
	}
	if list.Recordings[0].Title != "Standup" {
		t.Fatalf("title not sanitized: %q", list.Recordings[0].Title)
	}
	if list.Recordings[0].Key != "k1" {
		t.Fatalf("Key = %q, want k1 (from id)", list.Recordings[0].Key)
	}
	if list.NextPageToken == nil || *list.NextPageToken != "next" {
		t.Fatalf("NextPageToken = %+v", list.NextPageToken)
	}
	if list.Recordings[0].Participants[0].Name != "Alice Smith" {
		t.Fatalf("participant name = %q, want 'Alice Smith'", list.Recordings[0].Participants[0].Name)
	}
}

func TestClientMalformedJSONBodyIsUpstream(t *testing.T) {
	// A 2xx response whose body fails JSON decode surfaces as a non-transient
	// Execute error → KindUpstream.
	c, _ := newTestClient(t, jsonResponse(200, `{not valid json`), []domain.Space{testSpace(t, "acme")})

	_, err := c.ListRecordings(context.Background(), testSpace(t, "acme"), domain.ListRecordingsFilter{})
	if err == nil {
		t.Fatal("expected an error for a malformed upstream body")
	}
	var kerr *Error
	if !errors.As(err, &kerr) || kerr.Kind != KindUpstream {
		t.Fatalf("error = %v, want KindUpstream", err)
	}
}

func TestIsTransientErr(t *testing.T) {
	if !isTransientErr(context.DeadlineExceeded) {
		t.Fatal("context.DeadlineExceeded should be transient")
	}
	if !isTransientErr(timeoutNetError{}) {
		t.Fatal("net.Error with Timeout()=true should be transient")
	}
	if isTransientErr(errors.New("boom")) {
		t.Fatal("a plain error should not be transient")
	}
	if isTransientErr(nil) {
		t.Fatal("nil should not be transient")
	}
}

func TestErrorIsByKind(t *testing.T) {
	errA := &Error{Kind: KindNotFound, StatusCode: 404, Message: "x"}
	b := &Error{Kind: KindNotFound}
	if !errors.Is(errA, b) {
		t.Fatal("errors.Is should match by Kind")
	}
	c := &Error{Kind: KindRateLimit}
	if errors.Is(errA, c) {
		t.Fatal("different kinds should not match")
	}
	if errors.Is(errA, errors.New("other")) {
		t.Fatal("non-Error target should not match")
	}
}

func TestErrorString(t *testing.T) {
	e := &Error{Kind: KindNotFound, StatusCode: 404, Message: "not found (404)"}
	if got := e.Error(); got != "ktalk not_found (status 404): not found (404)" {
		t.Fatalf("Error() = %q", got)
	}

	// No status code (e.g. a validation error) has no "(status N)" segment.
	v := &Error{Kind: KindValidation, Message: "space not configured"}
	if got := v.Error(); got != "ktalk validation: space not configured" {
		t.Fatalf("Error() = %q", got)
	}
}

func TestWithTimeoutOption(t *testing.T) {
	space := testSpace(t, "acme")
	mt := &mockTransport{handler: jsonResponse(200, `{"recordings":[],"next_page_token":null,"prev_page_token":null}`)}
	c, err := NewClient("talkusr.tok", func() []domain.Space { return []domain.Space{space} }, "1.0.0",
		WithHTTPClient(&http.Client{Transport: mt}), WithTimeout(5*time.Second))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if _, err := c.ListRecordings(context.Background(), space, domain.ListRecordingsFilter{}); err != nil {
		t.Fatalf("ListRecordings: %v", err)
	}
}

func TestGetTranscriptErrorPath(t *testing.T) {
	c, _ := newTestClient(t, statusResponse(404), []domain.Space{testSpace(t, "acme")})

	_, err := c.GetTranscript(context.Background(), testSpace(t, "acme"), "rec-1")
	var kerr *Error
	if !errors.As(err, &kerr) || kerr.Kind != KindNotFound {
		t.Fatalf("GetTranscript error = %v, want KindNotFound", err)
	}
}

func TestGetSummaryErrorPath(t *testing.T) {
	c, _ := newTestClient(t, statusResponse(403), []domain.Space{testSpace(t, "acme")})

	_, err := c.GetSummary(context.Background(), testSpace(t, "acme"), "rec-1", domain.SummarizationTypeShortSummary)
	var kerr *Error
	if !errors.As(err, &kerr) || kerr.Kind != KindPermission {
		t.Fatalf("GetSummary error = %v, want KindPermission", err)
	}
}

func TestClientSearchUsers(t *testing.T) {
	var gotPath, gotRawQuery string
	client, _ := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		gotPath = req.URL.Path
		gotRawQuery = req.URL.RawQuery

		return jsonResponse(200, `{"users":[{"key":"u1","firstname":"Alice\u001b[31m",`+
			`"roleInfos":[{"title":"Manager"}],"roles":["fallback"]}],`+
			`"nextPageToken":"next"}`)(req)
	}, []domain.Space{testSpace(t, "acme")})

	list, err := client.SearchUsers(context.Background(), testSpace(t, "acme"),
		domain.SearchUsersFilter{Query: "ali", Skip: 5, Top: 20})
	if err != nil {
		t.Fatalf("SearchUsers: %v", err)
	}
	if gotPath != "/api/Users" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotRawQuery != "query=ali&skip=5&top=20" {
		t.Fatalf("query = %q", gotRawQuery)
	}
	if len(list.Users) != 1 || list.Users[0].FirstName != "Alice" {
		t.Fatalf("users = %+v", list.Users)
	}
	if list.Users[0].Role != "Manager" {
		t.Fatalf("users[0].Role = %q, want Manager", list.Users[0].Role)
	}
	if list.NextPageToken == nil || *list.NextPageToken != "next" {
		t.Fatalf("NextPageToken = %+v", list.NextPageToken)
	}
}

func TestClientSearchUsersNoFilters(t *testing.T) {
	var gotRawQuery string
	client, _ := newTestClient(t, func(req *http.Request) (*http.Response, error) {
		gotRawQuery = req.URL.RawQuery

		return jsonResponse(200, `{"users":[]}`)(req)
	}, []domain.Space{testSpace(t, "acme")})

	if _, err := client.SearchUsers(context.Background(), testSpace(t, "acme"), domain.SearchUsersFilter{}); err != nil {
		t.Fatalf("SearchUsers: %v", err)
	}
	if gotRawQuery != "" {
		t.Fatalf("query = %q, want empty", gotRawQuery)
	}
}
