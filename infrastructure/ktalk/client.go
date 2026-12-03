// Package ktalk implements the infrastructure adapter for the Kontur Talk PAT
// API: a resty.dev/v3 HTTP client + mapper that satisfies the domain.KtalkAPI
// port (SPEC §6). It talks to https://{space}.ktalk.ru/api, authenticated with
// the user's PAT in the X-Auth-Token header, and never accepts a user-supplied
// URL (S11/V4).
//
// This package may depend only on domain (+ stdlib + third-party like resty);
// it never imports application/ or cmd/ (go-arch-lint).
package ktalk

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"time"

	resty "resty.dev/v3"

	"github.com/teran/mcp-ktalk/domain"
)

// DefaultTimeout is the default per-request timeout applied when the caller's
// context carries no deadline (SPEC §8 X03 — explicit timeouts on every call).
const DefaultTimeout = 30 * time.Second

// User-Agent (SPEC §7 M10): the identifying UA for outbound requests, with the
// public GitHub repo as reference. appVersion is injected at construction.
const (
	userAgentPrefix = "mcp-ktalk/"
	userAgentSuffix = " (https://github.com/teran/mcp-ktalk)"
)

// Header names.
const (
	headerAuth      = "X-Auth-Token"
	headerRequestID = "X-Request-ID"
)

// Upstream resource paths under the per-space base URL https://{space}.ktalk.ru/api.
const (
	pathRecordings  = "/recordings"
	pathTranscript  = "/recordings/{recordingKey}/transcript"
	pathSummary     = "/recordings/{recordingKey}/summary/{summarizationType}"
	pathSearchUsers = "/Users"
)

// ErrorKind categorises an upstream failure so the application layer can map it
// to an MCP/JSON-RPC code (SPEC §6 error-handling table).
type ErrorKind string

// Error categories (SPEC §6).
const (
	KindValidation     ErrorKind = "validation"
	KindAuthentication ErrorKind = "authentication"
	KindPermission     ErrorKind = "permission"
	KindNotFound       ErrorKind = "not_found"
	KindRateLimit      ErrorKind = "rate_limit"
	KindTransient      ErrorKind = "transient"
	KindUpstream       ErrorKind = "upstream"
)

// Error is the typed error returned by the client. It carries a Kind category
// and, for HTTP-status-derived errors, the upstream status code.
type Error struct {
	Kind       ErrorKind
	StatusCode int
	Message    string
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e.StatusCode != 0 {
		return fmt.Sprintf("ktalk %s (status %d): %s", e.Kind, e.StatusCode, e.Message)
	}

	return fmt.Sprintf("ktalk %s: %s", e.Kind, e.Message)
}

// Is allows errors.Is to match an *Error by its Kind (so callers can compare
// with a sentinel of the same Kind).
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	if !ok {
		return false
	}

	return e.Kind == t.Kind
}

// Option configures a Client.
type Option func(*Client)

// WithHTTPClient injects the underlying *http.Client used by resty, enabling
// tests to control transport behaviour (e.g. routing to an httptest.Server).
// Only the client's Transport is adopted; the request context/deadline still
// governs timeouts (SPEC §8 X03).
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil && hc.Transport != nil {
			c.resty.SetTransport(hc.Transport)
		}
	}
}

// WithTimeout sets the per-request timeout (SPEC §8 X03). Defaults to
// DefaultTimeout.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		c.timeout = d
	}
}

// Client is a stateless, read-only HTTP client for the Kontur Talk PAT API. It
// implements domain.KtalkAPI. A Client holds the PAT in memory only (never
// logged, never a tool argument — S02/V4).
type Client struct {
	token      string
	spaces     func() []domain.Space
	appVersion string
	timeout    time.Duration
	resty      *resty.Client
}

// NewClient constructs a Client.
//
//   - token: the user's PAT (with its talkusr. prefix), sent verbatim in
//     X-Auth-Token — never altered (S02).
//   - spaces: a func returning the configured domain.Space values (e.g.
//     config.Config.SpaceList); used for configuration scoping (S08) — a
//     request for a non-configured space is rejected with a Validation error.
//   - appVersion: the build version, embedded in the User-Agent (M10).
//
// An injectable *http.Client (for tests) and timeout can be supplied via
// options. The resty client disables redirect-following so the PAT is never
// replayed to another origin (V4).
func NewClient(token string, spaces func() []domain.Space, appVersion string, opts ...Option) (*Client, error) {
	if token == "" {
		return nil, fmt.Errorf("ktalk: empty PAT token")
	}
	if spaces == nil {
		return nil, fmt.Errorf("ktalk: spaces provider must not be nil")
	}
	if appVersion == "" {
		return nil, fmt.Errorf("ktalk: empty app version")
	}

	client := &Client{
		token:      token,
		spaces:     spaces,
		appVersion: appVersion,
		timeout:    DefaultTimeout,
		resty:      resty.New(),
	}

	// Disable redirect-following so X-Auth-Token is never replayed to a
	// redirected origin (SPEC §7 V4).
	client.resty.SetRedirectPolicy(resty.RedirectNoPolicy())
	client.resty.SetHeader(headerAuth, token)
	client.resty.SetHeader("User-Agent", userAgentPrefix+appVersion+userAgentSuffix)
	client.resty.SetTimeout(DefaultTimeout)

	for _, opt := range opts {
		opt(client)
	}

	// Reflect any Option-provided timeout (and default) on the resty client.
	client.resty.SetTimeout(client.timeout)

	return client, nil
}

// baseURL derives the allowlisted base URL for a space. The space is a
// validated domain.Space (a well-formed lowercase DNS label), so this
// interpolation is safe — no user-supplied URL is accepted anywhere (S11).
func (c *Client) baseURL(space domain.Space) string {
	return "https://" + space.String() + ".ktalk.ru/api"
}

// isAllowed reports whether space is one of the configured spaces (S08
// configuration scoping). It calls the spaces provider on each request so a
// re-loaded config is honoured; the call is cheap.
func (c *Client) isAllowed(space domain.Space) bool {
	return slices.Contains(c.spaces(), space)
}

// ListRecordings implements domain.KtalkAPI (SPEC §4.1 ktalk_list_recordings).
func (c *Client) ListRecordings(ctx context.Context, space domain.Space,
	filter domain.ListRecordingsFilter,
) (domain.RecordingList, error) {
	query := url.Values{}
	if filter.StartFrom != "" {
		query.Set("start_from", filter.StartFrom)
	}
	if filter.StartTo != "" {
		query.Set("start_to", filter.StartTo)
	}
	if filter.Query != "" {
		query.Set("query", filter.Query)
	}
	if filter.Title != "" {
		query.Set("title", filter.Title)
	}
	if filter.MaxParticipantCount != 0 {
		query.Set("max_participant_count", fmt.Sprintf("%d", filter.MaxParticipantCount))
	}
	if filter.Top != 0 {
		query.Set("top", fmt.Sprintf("%d", filter.Top))
	}
	if filter.OrderMode != "" {
		query.Set("order_mode", filter.OrderMode.String())
	}
	if filter.PageToken != "" {
		query.Set("page_token", filter.PageToken)
	}

	var up talkRecordingList
	if err := c.do(ctx, space, resty.MethodGet, pathRecordings, nil, query, &up); err != nil {
		return domain.RecordingList{}, err
	}

	return mapRecordingList(up), nil
}

// GetTranscript implements domain.KtalkAPI (SPEC §4.1 ktalk_get_transcript).
func (c *Client) GetTranscript(ctx context.Context, space domain.Space,
	recordingKey string,
) (domain.Transcript, error) {
	var transcript talkTranscript
	if err := c.do(ctx, space, resty.MethodGet, pathTranscript,
		map[string]string{"recordingKey": recordingKey}, nil, &transcript); err != nil {
		return domain.Transcript{}, err
	}

	return mapTranscript(transcript), nil
}

// GetSummary implements domain.KtalkAPI (SPEC §4.1 ktalk_get_summary).
// The summarization type is a PATH SEGMENT, not a query param — the upstream
// endpoint is /recordings/{recordingKey}/summary/{summarizationType}
// (GetRecordingTranscriptSummaryByType).
func (c *Client) GetSummary(ctx context.Context, space domain.Space, recordingKey string,
	summaryType domain.SummarizationType,
) (domain.Summary, error) {
	var summary talkSummary
	if err := c.do(ctx, space, resty.MethodGet, pathSummary,
		map[string]string{
			"recordingKey":      recordingKey,
			"summarizationType": summaryType.String(),
		}, nil, &summary); err != nil {
		return domain.Summary{}, err
	}

	return mapSummary(summary), nil
}

// SearchUsers implements domain.KtalkAPI (SPEC §4.2 ktalk_search_users).
func (c *Client) SearchUsers(ctx context.Context, space domain.Space,
	filter domain.SearchUsersFilter,
) (domain.UserList, error) {
	query := url.Values{}
	if filter.Query != "" {
		query.Set("query", filter.Query)
	}
	if filter.Skip != 0 {
		query.Set("skip", fmt.Sprintf("%d", filter.Skip))
	}
	if filter.Top != 0 {
		query.Set("top", fmt.Sprintf("%d", filter.Top))
	}

	var userList talkUserList
	if err := c.do(ctx, space, resty.MethodGet, pathSearchUsers, nil, query, &userList); err != nil {
		return domain.UserList{}, err
	}

	return mapUserList(userList), nil
}

// do performs one authenticated GET against the upstream, mapping errors onto
// the Error taxonomy (SPEC §6) and propagating X-Request-ID from the context
// (SPEC §9 L09). It never retries (SPEC §8 X03 / N26).
func (c *Client) do(ctx context.Context, space domain.Space, method, path string,
	pathParams map[string]string, query url.Values, out any,
) error {
	// Configuration scoping: reject a non-configured space up front (S08).
	if !c.isAllowed(space) {
		return &Error{
			Kind:    KindValidation,
			Message: fmt.Sprintf("space %q is not among the configured spaces", space.String()),
		}
	}

	req := c.resty.R().SetContext(ctx).SetResult(out)
	for k, v := range pathParams {
		req.SetPathParam(k, v)
	}
	if len(query) > 0 {
		req.SetQueryParamsFromValues(query)
	}
	if rid := RequestIDFromContext(ctx); rid != "" {
		req.SetHeader(headerRequestID, rid)
	}

	resp, err := req.Execute(method, c.baseURL(space)+path)
	if err != nil {
		if isTransientErr(err) {
			return &Error{Kind: KindTransient, Message: err.Error()}
		}

		return &Error{Kind: KindUpstream, Message: err.Error()}
	}

	if resp.IsStatusFailure() {
		return classifyStatus(resp.StatusCode())
	}

	// Redirect-following is disabled (V4); a 3xx is not a valid terminal result
	// for a resource read, so surface it as an upstream error rather than
	// silently returning an empty/unfollowed body.
	if resp.StatusCode() >= 300 && resp.StatusCode() < 400 {
		return &Error{
			Kind: KindUpstream, StatusCode: resp.StatusCode(),
			Message: fmt.Sprintf("upstream returned redirect status %d; redirect-following is disabled", resp.StatusCode()),
		}
	}

	// A 2xx status with a body that failed to decode is surfaced by resty as an
	// error above; here the body decoded into out (or was an empty 2xx body).
	return nil
}

// classifyStatus maps an upstream HTTP status to an Error category (SPEC §6
// error-handling table).
func classifyStatus(code int) error {
	switch code {
	case http.StatusUnauthorized:
		return &Error{Kind: KindAuthentication, StatusCode: code, Message: "authentication failed (401)"}
	case http.StatusForbidden:
		return &Error{Kind: KindPermission, StatusCode: code, Message: "permission denied / no access (403)"}
	case http.StatusNotFound:
		return &Error{Kind: KindNotFound, StatusCode: code, Message: "not found (404)"}
	case http.StatusTooManyRequests:
		return &Error{Kind: KindRateLimit, StatusCode: code, Message: "rate limit exceeded (429)"}
	case http.StatusRequestTimeout:
		return &Error{Kind: KindTransient, StatusCode: code, Message: "upstream request timeout (408)"}
	default:
		if code >= http.StatusInternalServerError {
			return &Error{Kind: KindUpstream, StatusCode: code, Message: fmt.Sprintf("upstream error (%d)", code)}
		}
		// Any other client error (4xx) not otherwise classified.
		return &Error{Kind: KindUpstream, StatusCode: code, Message: fmt.Sprintf("upstream returned status %d", code)}
	}
}

// isTransientErr reports whether err represents a timeout or transient
// transport failure (SPEC §6 Transient / X03).
func isTransientErr(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}

	return false
}

// requestIDKey is the context key for the per-request correlation ID (SPEC §9
// L09/L04GO).
type requestIDKey struct{}

// WithRequestID returns a context carrying id, which the client propagates as
// the X-Request-ID header on outbound calls.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestIDFromContext returns the request ID stored in ctx, or "" if absent.
func RequestIDFromContext(ctx context.Context) string {
	if id, ok := ctx.Value(requestIDKey{}).(string); ok {
		return id
	}

	return ""
}
