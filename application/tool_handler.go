package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/teran/mcp-ktalk/domain"
)

// Source identifies the transport a tool call arrived over (SPEC §9 L08). This
// server is Local (stdio-only), so it is always SourceStdio.
type Source string

const (
	// SourceStdio marks a call that arrived over the stdio transport.
	SourceStdio Source = "STDIO"
)

// AccessRecord is one per-tool-call access-log entry (SPEC §9 L08): tool,
// redacted args, source, duration, outcome. It contains no secrets and no
// meeting content by construction (V2/domain-N1) — the PAT is never a tool
// argument and upstream response bodies are never logged.
type AccessRecord struct {
	Tool     string
	Args     map[string]any // redacted; never the PAT or meeting content
	Source   Source
	Duration time.Duration
	Outcome  string // "ok" or "error"
}

// AccessLogger records per-tool-call access records. application depends only on
// this narrow interface; the concrete implementation lives in
// infrastructure/logging (keeps application free of infrastructure,
// go-arch-lint).
type AccessLogger interface {
	LogAccess(ctx context.Context, record AccessRecord)
}

// ToolHandlerFactory wires the use cases to the MCP SDK tool surface.
type ToolHandlerFactory struct {
	uc     *UseCases
	logger AccessLogger
}

// NewHandler returns the single dispatcher ToolHandler that routes every
// registered tool to its use case. The composition root binds it to each
// *mcp.Tool from RegisteredTools() via mcp.Server.AddTool.
func NewHandler(uc *UseCases, logger AccessLogger) mcp.ToolHandler {
	f := &ToolHandlerFactory{uc: uc, logger: logger}

	return f.handle
}

// Register attaches every registered tool to the SDK server using the shared
// dispatcher handler.
func Register(s *mcp.Server, uc *UseCases, logger AccessLogger) {
	handler := NewHandler(uc, logger)
	for _, tool := range RegisteredTools() {
		s.AddTool(tool, handler)
	}
}

// handle is the mcp.ToolHandler entry point: it dispatches the call, emits the
// access record (SPEC §9 L08) and maps errors onto SDK outcomes.
func (f *ToolHandlerFactory) handle(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	start := time.Now()
	result, err := dispatch(ctx, f.uc, req)

	outcome := "ok"
	if err != nil || (result != nil && result.IsError) {
		outcome = "error"
	}
	if f.logger != nil {
		f.logger.LogAccess(ctx, AccessRecord{
			Tool:     req.Params.Name,
			Args:     redactedArgs(req.Params.Arguments),
			Source:   SourceStdio,
			Duration: time.Since(start),
			Outcome:  outcome,
		})
	}

	return result, err
}

// dispatch routes a tools/call to the matching use case.
func dispatch(ctx context.Context, useCases *UseCases, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	switch req.Params.Name {
	case ToolListSpaces:
		return handleListSpaces(ctx, useCases)
	case ToolListRecordings:
		return handleListRecordings(ctx, useCases, req)
	case ToolGetTranscript:
		return handleGetTranscript(ctx, useCases, req)
	case ToolGetSummary:
		return handleGetSummary(ctx, useCases, req)
	case ToolGetMeetingContext:
		return handleGetMeetingContext(ctx, useCases, req)
	case ToolSearchUsers:
		return handleSearchUsers(ctx, useCases, req)
	default:
		return nil, &jsonrpc.Error{Code: jsonrpc.CodeMethodNotFound, Message: fmt.Sprintf("unknown tool %q", req.Params.Name)}
	}
}

func handleListSpaces(_ context.Context, useCases *UseCases) (*mcp.CallToolResult, error) {
	spaces := useCases.ListSpaces()
	out := listSpacesOutput{Spaces: make([]string, 0, len(spaces))}
	for _, s := range spaces {
		out.Spaces = append(out.Spaces, s.String())
	}

	return successResult(out)
}

func handleListRecordings(ctx context.Context, useCases *UseCases,
	req *mcp.CallToolRequest,
) (*mcp.CallToolResult, error) {
	var args listRecordingsArgs
	if err := unmarshalArgs(req, &args); err != nil {
		return nil, invalidParams(err.Error())
	}
	filter := domain.ListRecordingsFilter{
		StartFrom:           args.StartFrom,
		StartTo:             args.StartTo,
		Query:               args.Query,
		Title:               args.Title,
		MaxParticipantCount: args.MaxParticipantCount,
		Top:                 args.Top,
		OrderMode:           domain.OrderMode(args.OrderMode),
		PageToken:           args.PageToken,
	}
	list, err := useCases.ListRecordings(ctx, args.Space, filter)
	if err != nil {
		return errorResult(err)
	}

	return successResult(list)
}

func handleGetTranscript(ctx context.Context, useCases *UseCases,
	req *mcp.CallToolRequest,
) (*mcp.CallToolResult, error) {
	var args recordingKeyArgs
	if err := unmarshalArgs(req, &args); err != nil {
		return nil, invalidParams(err.Error())
	}
	tr, err := useCases.GetTranscript(ctx, args.Space, args.RecordingKey)
	if err != nil {
		return errorResult(err)
	}

	return successResult(tr)
}

func handleGetSummary(ctx context.Context, useCases *UseCases, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var args summaryArgs
	if err := unmarshalArgs(req, &args); err != nil {
		return nil, invalidParams(err.Error())
	}
	sm, err := useCases.GetSummary(ctx, args.Space, args.RecordingKey, args.SummarizationType)
	if err != nil {
		return errorResult(err)
	}

	return successResult(sm)
}

func handleGetMeetingContext(ctx context.Context, useCases *UseCases,
	req *mcp.CallToolRequest,
) (*mcp.CallToolResult, error) {
	var args meetingContextArgs
	if err := unmarshalArgs(req, &args); err != nil {
		return nil, invalidParams(err.Error())
	}
	mc, err := useCases.GetMeetingContext(ctx, args.Space, args.RecordingKey, args.SummarizationType)
	if err != nil {
		return errorResult(err)
	}

	return successResult(mc)
}

func handleSearchUsers(ctx context.Context, useCases *UseCases,
	req *mcp.CallToolRequest,
) (*mcp.CallToolResult, error) {
	var args searchUsersArgs
	if err := unmarshalArgs(req, &args); err != nil {
		return nil, invalidParams(err.Error())
	}
	list, err := useCases.SearchUsers(ctx, args.Space, domain.SearchUsersFilter{
		Query: args.Query,
		Skip:  args.Skip,
		Top:   args.Top,
	})
	if err != nil {
		return errorResult(err)
	}

	return successResult(list)
}

// errorResult maps a use-case error onto an SDK outcome (SPEC §6): a
// ValidationError becomes an InvalidParams protocol error; every other error
// (upstream kinds: authentication, permission, not-found, rate-limit,
// transient, upstream) is returned to the model as a tool error with
// IsError=true.
func errorResult(err error) (*mcp.CallToolResult, error) {
	if ve, ok := errors.AsType[*ValidationError](err); ok {
		return nil, invalidParams(ve.Error())
	}
	res := &mcp.CallToolResult{}
	res.SetError(err)

	return res, nil
}

// successResult builds a concrete object result (SPEC §4 S09/N47 — never a bare
// boolean): a JSON text content block plus the structured content object.
func successResult(out any) (*mcp.CallToolResult, error) {
	data, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("marshaling output: %w", err)
	}

	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: string(data)}},
		StructuredContent: out,
	}, nil
}

// invalidParams builds a JSON-RPC InvalidParams error (SPEC §6 Validation).
func invalidParams(message string) *jsonrpc.Error {
	return &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: message}
}

// unmarshalArgs decodes the raw tool arguments into out. An empty or null body
// is treated as an empty object (all tools with required params are validated
// downstream by the use case, which reports InvalidParams).
func unmarshalArgs(req *mcp.CallToolRequest, out any) error {
	raw := req.Params.Arguments
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}

	return nil
}

// redactedArgs returns the tool arguments for the access log (SPEC §9 L08).
// Tool arguments never carry secrets — the PAT is never a tool argument (S02) —
// and never carry meeting content, so the raw argument map is safe to log. A
// malformed body logs an empty map rather than echoing anything unexpected.
func redactedArgs(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return map[string]any{}
	}

	return m
}

// listSpacesOutput is the output object of ktalk_list_spaces (SPEC §4.1).
type listSpacesOutput struct {
	Spaces []string `json:"spaces"`
}

// listRecordingsArgs are the input arguments of ktalk_list_recordings.
type listRecordingsArgs struct {
	Space               string `json:"space"`
	StartFrom           string `json:"start_from,omitempty"`
	StartTo             string `json:"start_to,omitempty"`
	Query               string `json:"query,omitempty"`
	Title               string `json:"title,omitempty"`
	MaxParticipantCount int32  `json:"max_participant_count,omitempty"`
	Top                 int32  `json:"top,omitempty"`
	OrderMode           string `json:"order_mode,omitempty"`
	PageToken           string `json:"page_token,omitempty"`
}

// recordingKeyArgs are the input arguments of ktalk_get_transcript.
type recordingKeyArgs struct {
	Space        string `json:"space"`
	RecordingKey string `json:"recording_key"`
}

// summaryArgs are the input arguments of ktalk_get_summary.
type summaryArgs struct {
	Space             string `json:"space"`
	RecordingKey      string `json:"recording_key"`
	SummarizationType string `json:"summarization_type"`
}

// meetingContextArgs are the input arguments of ktalk_get_meeting_context.
type meetingContextArgs struct {
	Space             string `json:"space"`
	RecordingKey      string `json:"recording_key"`
	SummarizationType string `json:"summarization_type,omitempty"`
}

// searchUsersArgs are the input arguments of ktalk_search_users.
type searchUsersArgs struct {
	Space string `json:"space"`
	Query string `json:"query,omitempty"`
	Skip  int32  `json:"skip,omitempty"`
	Top   int32  `json:"top,omitempty"`
}
