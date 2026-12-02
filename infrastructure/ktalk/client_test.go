package ktalk

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/teran/mcp-ktalk/domain"
)

// rewriteTransport rewrites every outbound request to point at a test server,
// regardless of the fixed https://{space}.ktalk.ru/api base URL the client
// uses. This lets tests run the real resty client against an httptest.Server.
type rewriteTransport struct {
	target *url.URL
}

func (rt *rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	u := *req.URL
	u.Scheme = rt.target.Scheme
	u.Host = rt.target.Host
	req2 := req.Clone(req.Context())
	req2.URL = &u
	return http.DefaultTransport.RoundTrip(req2)
}

// newTestClient builds a Client wired to ts with the given configured spaces.
func newTestClient(t *testing.T, ts *httptest.Server, spaces []domain.Space) *Client {
	t.Helper()
	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatalf("parse test server url: %v", err)
	}
	hc := &http.Client{Transport: &rewriteTransport{target: u}}
	c, err := NewClient("talkusr.testtoken", func() []domain.Space { return spaces }, "1.2.3", WithHTTPClient(hc))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return c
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
	sp := func() []domain.Space { return nil }
	if _, err := NewClient("", sp, "1.0.0"); err == nil {
		t.Fatal("expected error for empty token")
	}
	if _, err := NewClient("tok", nil, "1.0.0"); err == nil {
		t.Fatal("expected error for nil spaces provider")
	}
	if _, err := NewClient("tok", sp, ""); err == nil {
		t.Fatal("expected error for empty app version")
	}
}

func TestClientSetsAuthAndUserAgent(t *testing.T) {
	var mu sync.Mutex
	var gotAuth, gotUA, gotReqID string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		gotAuth = r.Header.Get("X-Auth-Token")
		gotUA = r.Header.Get("User-Agent")
		gotReqID = r.Header.Get("X-Request-ID")
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"recordings":[],"next_page_token":null,"prev_page_token":null}`))
	}))
	defer ts.Close()

	sp := testSpace(t, "acme")
	c := newTestClient(t, ts, []domain.Space{sp})

	ctx := WithRequestID(context.Background(), "req-123")
	if _, err := c.ListRecordings(ctx, sp, domain.ListRecordingsFilter{}); err != nil {
		t.Fatalf("ListRecordings: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if gotAuth != "talkusr.testtoken" {
		t.Fatalf("X-Auth-Token = %q, want the full PAT verbatim", gotAuth)
	}
	wantUA := "mcp-ktalk/1.2.3 (https://github.com/teran/mcp-ktalk)"
	if gotUA != wantUA {
		t.Fatalf("User-Agent = %q, want %q", gotUA, wantUA)
	}
	if gotReqID != "req-123" {
		t.Fatalf("X-Request-ID = %q, want req-123", gotReqID)
	}
}

func TestClientDisablesRedirect(t *testing.T) {
	var redirectTargetHits int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect-target" {
			redirectTargetHits++
			w.WriteHeader(http.StatusOK)
			return
		}
		// /recordings redirects to another origin path.
		http.Redirect(w, r, "/redirect-target", http.StatusFound)
	}))
	defer ts.Close()

	sp := testSpace(t, "acme")
	c := newTestClient(t, ts, []domain.Space{sp})

	_, err := c.ListRecordings(context.Background(), sp, domain.ListRecordingsFilter{})
	if err == nil {
		t.Fatal("expected an error when redirect-following is disabled")
	}
	if redirectTargetHits != 0 {
		t.Fatalf("redirect target was hit %d times; X-Auth-Token must not be replayed to a redirected origin", redirectTargetHits)
	}
}

func TestClientFilterQueryParams(t *testing.T) {
	var gotQuery url.Values
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"recordings":[],"next_page_token":null,"prev_page_token":null}`))
	}))
	defer ts.Close()

	sp := testSpace(t, "acme")
	c := newTestClient(t, ts, []domain.Space{sp})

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
	if _, err := c.ListRecordings(context.Background(), sp, filter); err != nil {
		t.Fatalf("ListRecordings: %v", err)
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
	ts := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Fatal("server should not be hit for a rejected space")
	}))
	defer ts.Close()

	// Only "acme" is configured.
	c := newTestClient(t, ts, []domain.Space{testSpace(t, "acme")})

	_, err := c.ListRecordings(context.Background(), testSpace(t, "globex"), domain.ListRecordingsFilter{})
	if err == nil {
		t.Fatal("expected a Validation error for a non-configured space")
	}
	var kerr *Error
	if !errors.As(err, &kerr) || kerr.Kind != KindValidation {
		t.Fatalf("error = %v, want KindValidation", err)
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

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
			}))
			defer ts.Close()

			sp := testSpace(t, "acme")
			c := newTestClient(t, ts, []domain.Space{sp})

			_, err := c.ListRecordings(context.Background(), sp, domain.ListRecordingsFilter{})
			if err == nil {
				t.Fatalf("expected error for status %d", tt.status)
			}
			var kerr *Error
			if !errors.As(err, &kerr) {
				t.Fatalf("error = %v, want *Error", err)
			}
			if kerr.Kind != tt.wantKind {
				t.Fatalf("status %d: Kind = %q, want %q", tt.status, kerr.Kind, tt.wantKind)
			}
			if kerr.StatusCode != tt.status {
				t.Fatalf("status %d: StatusCode = %d, want %d", tt.status, kerr.StatusCode, tt.status)
			}
		})
	}
}

func TestClientTimeoutIsTransient(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		// Block until the request context is cancelled.
		<-r.Context().Done()
	}))
	defer ts.Close()

	sp := testSpace(t, "acme")
	c := newTestClient(t, ts, []domain.Space{sp})

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := c.ListRecordings(ctx, sp, domain.ListRecordingsFilter{})
	if err == nil {
		t.Fatal("expected a timeout error")
	}
	var kerr *Error
	if !errors.As(err, &kerr) || kerr.Kind != KindTransient {
		t.Fatalf("error = %v, want KindTransient", err)
	}
}

func TestClientGetTranscript(t *testing.T) {
	var gotPath string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"status":"ok","status_message":"","transcript_id":"tr-1",
			"tracks":[{"track_id":"t1","speaker":"\u001b[31mAlice\u001b[0m","chunks":[
				{"chunk_id":"c1","text":"hello \u001b[1mworld\u001b[0m","words":[
					{"start":0,"end":5,"text":"hello","confidence":0.9}],"confidence":0.8}]}],
			"errors":[]}`))
	}))
	defer ts.Close()

	sp := testSpace(t, "acme")
	c := newTestClient(t, ts, []domain.Space{sp})

	tr, err := c.GetTranscript(context.Background(), sp, "rec-1")
	if err != nil {
		t.Fatalf("GetTranscript: %v", err)
	}
	if gotPath != "/api/recordings/rec-1/transcript" {
		t.Fatalf("path = %q, want /api/recordings/rec-1/transcript", gotPath)
	}
	if tr.TranscriptID != "tr-1" {
		t.Fatalf("TranscriptID = %q", tr.TranscriptID)
	}
	if tr.Tracks[0].Speaker != "Alice" {
		t.Fatalf("speaker not sanitized: %q", tr.Tracks[0].Speaker)
	}
	if tr.Tracks[0].Chunks[0].Text != "hello world" {
		t.Fatalf("chunk text not sanitized: %q", tr.Tracks[0].Chunks[0].Text)
	}
	if tr.Tracks[0].Chunks[0].Words[0].Text != "hello" {
		t.Fatalf("word text not sanitized: %q", tr.Tracks[0].Chunks[0].Words[0].Text)
	}
}

func TestClientGetSummary(t *testing.T) {
	var gotPath, gotType string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotType = r.URL.Query().Get("summarization_type")
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"summary_id":"sm-1","status":"done","started_at":"2026-01-01T00:00:00Z",
			"chunks":[{"type":"text","timestamp":"0","version":1,"text":"outcome \u001b[31mdecided\u001b[0m","hidden_status":"visible"}],
			"hidden":false,"hidden_reason":"","hidden_by":"","hidden_at":"","can_change_visibility":true}`))
	}))
	defer ts.Close()

	sp := testSpace(t, "acme")
	c := newTestClient(t, ts, []domain.Space{sp})

	sm, err := c.GetSummary(context.Background(), sp, "rec-1", domain.SummarizationTypeProtocol)
	if err != nil {
		t.Fatalf("GetSummary: %v", err)
	}
	if gotPath != "/api/recordings/rec-1/summary" {
		t.Fatalf("path = %q, want /api/recordings/rec-1/summary", gotPath)
	}
	if gotType != "protocol" {
		t.Fatalf("summarization_type = %q, want protocol", gotType)
	}
	if sm.SummaryID != "sm-1" {
		t.Fatalf("SummaryID = %q", sm.SummaryID)
	}
	if sm.Chunks[0].Text != "outcome decided" {
		t.Fatalf("summary text not sanitized: %q", sm.Chunks[0].Text)
	}
	if !sm.CanChangeVisibility {
		t.Fatal("CanChangeVisibility should be true")
	}
}

func TestClientListRecordingsMaps(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"recordings":[{"key":"k1","title":"Standup\u001b[31m","room_name":"r1","participants_count":2,
			"duration":60,"size":100,"can_be_removed":true,
			"participants":[{"id":"p1","name":"Alice"}]}],
			"next_page_token":"next","prev_page_token":null}`))
	}))
	defer ts.Close()

	sp := testSpace(t, "acme")
	c := newTestClient(t, ts, []domain.Space{sp})

	list, err := c.ListRecordings(context.Background(), sp, domain.ListRecordingsFilter{})
	if err != nil {
		t.Fatalf("ListRecordings: %v", err)
	}
	if len(list.Recordings) != 1 {
		t.Fatalf("got %d recordings", len(list.Recordings))
	}
	if list.Recordings[0].Title != "Standup" {
		t.Fatalf("title not sanitized: %q", list.Recordings[0].Title)
	}
	if list.NextPageToken == nil || *list.NextPageToken != "next" {
		t.Fatalf("NextPageToken = %+v", list.NextPageToken)
	}
	if list.Recordings[0].Participants[0].Name != "Alice" {
		t.Fatalf("participant name = %q", list.Recordings[0].Participants[0].Name)
	}
}

func TestClientMalformedJSONBodyIsUpstream(t *testing.T) {
	// A 2xx response whose body fails JSON decode surfaces as a non-transient
	// Execute error → KindUpstream.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{not valid json`))
	}))
	defer ts.Close()

	sp := testSpace(t, "acme")
	c := newTestClient(t, ts, []domain.Space{sp})

	_, err := c.ListRecordings(context.Background(), sp, domain.ListRecordingsFilter{})
	if err == nil {
		t.Fatal("expected an error for a malformed upstream body")
	}
	var kerr *Error
	if !errors.As(err, &kerr) || kerr.Kind != KindUpstream {
		t.Fatalf("error = %v, want KindUpstream", err)
	}
}

// timeoutNetErr is a net.Error that reports Timeout()=true, to exercise the
// net.Error branch of isTransientErr without a real network.
type timeoutNetErr struct{}

func (timeoutNetErr) Error() string   { return "timeout" }
func (timeoutNetErr) Timeout() bool   { return true }
func (timeoutNetErr) Temporary() bool { return true }

func TestIsTransientErr(t *testing.T) {
	if !isTransientErr(context.DeadlineExceeded) {
		t.Fatal("context.DeadlineExceeded should be transient")
	}
	if !isTransientErr(timeoutNetErr{}) {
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
	a := &Error{Kind: KindNotFound, StatusCode: 404, Message: "x"}
	b := &Error{Kind: KindNotFound}
	if !errors.Is(a, b) {
		t.Fatal("errors.Is should match by Kind")
	}
	c := &Error{Kind: KindRateLimit}
	if errors.Is(a, c) {
		t.Fatal("different kinds should not match")
	}
	if errors.Is(a, errors.New("other")) {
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
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"recordings":[],"next_page_token":null,"prev_page_token":null}`))
	}))
	defer ts.Close()

	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	hc := &http.Client{Transport: &rewriteTransport{target: u}}
	sp := testSpace(t, "acme")
	c, err := NewClient("talkusr.tok", func() []domain.Space { return []domain.Space{sp} }, "1.0.0",
		WithHTTPClient(hc), WithTimeout(5*time.Second))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if _, err := c.ListRecordings(context.Background(), sp, domain.ListRecordingsFilter{}); err != nil {
		t.Fatalf("ListRecordings: %v", err)
	}
}

func TestGetTranscriptErrorPath(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	sp := testSpace(t, "acme")
	c := newTestClient(t, ts, []domain.Space{sp})

	_, err := c.GetTranscript(context.Background(), sp, "rec-1")
	var kerr *Error
	if !errors.As(err, &kerr) || kerr.Kind != KindNotFound {
		t.Fatalf("GetTranscript error = %v, want KindNotFound", err)
	}
}

func TestGetSummaryErrorPath(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer ts.Close()

	sp := testSpace(t, "acme")
	c := newTestClient(t, ts, []domain.Space{sp})

	_, err := c.GetSummary(context.Background(), sp, "rec-1", domain.SummarizationTypeShortSummary)
	var kerr *Error
	if !errors.As(err, &kerr) || kerr.Kind != KindPermission {
		t.Fatalf("GetSummary error = %v, want KindPermission", err)
	}
}
