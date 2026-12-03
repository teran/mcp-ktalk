package application

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/teran/mcp-ktalk/domain"
)

func callReq(name string, args any) *mcp.CallToolRequest {
	var raw json.RawMessage
	if args != nil {
		b, err := json.Marshal(args)
		if err != nil {
			panic(err)
		}
		raw = b
	}

	return &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: name, Arguments: raw}}
}

func TestHandler_ListSpaces_OK(t *testing.T) {
	uc := newTestUseCases(&fakeKtalkAPI{})
	logger := &fakeLogger{}
	h := NewHandler(uc, logger)

	res, err := h(context.Background(), callReq(ToolListSpaces, nil))
	if err != nil {
		t.Fatalf("ListSpaces: %v", err)
	}
	if res.IsError {
		t.Fatal("ListSpaces should not be an error")
	}
	out := map[string]any{}
	json.Unmarshal(mustMarshal(t, res.StructuredContent), &out)
	spaces, _ := out["spaces"].([]any)
	if len(spaces) != 2 || spaces[0] != "acme" || spaces[1] != "globex" {
		t.Fatalf("ListSpaces structured content = %v", out)
	}
	if len(res.Content) != 1 {
		t.Fatalf("expected 1 text content block, got %d", len(res.Content))
	}
	assertLogged(t, logger, ToolListSpaces, "ok")
}

func TestHandler_ListRecordings_OK(t *testing.T) {
	api := &fakeKtalkAPI{}
	uc := newTestUseCases(api)
	logger := &fakeLogger{}
	h := NewHandler(uc, logger)

	res, err := h(context.Background(), callReq(ToolListRecordings, map[string]any{"space": "acme", "top": 5}))
	if err != nil {
		t.Fatalf("ListRecordings: %v", err)
	}
	if res.IsError {
		t.Fatal("ListRecordings should not be an error")
	}
	b := mustMarshal(t, res.StructuredContent)
	var m map[string]any
	json.Unmarshal(b, &m)
	if _, has := m["recordings"]; !has {
		t.Fatalf("structured content missing recordings: %s", b)
	}
	assertLogged(t, logger, ToolListRecordings, "ok")
}

func TestHandler_ListRecordings_SpaceNotConfigured_InvalidParams(t *testing.T) {
	api := &fakeKtalkAPI{}
	uc := newTestUseCases(api)
	logger := &fakeLogger{}
	h := NewHandler(uc, logger)

	res, err := h(context.Background(), callReq(ToolListRecordings, map[string]any{"space": "evil"}))
	if err == nil {
		t.Fatal("expected an error for non-configured space")
	}
	assertInvalidParams(t, err)
	if res != nil {
		t.Fatalf("expected nil result on InvalidParams, got %+v", res)
	}
	if len(api.calls) != 0 {
		t.Fatalf("port must not be called for non-configured space")
	}
	assertLogged(t, logger, ToolListRecordings, "error")
}

func TestHandler_ListRecordings_InvalidArguments_InvalidParams(t *testing.T) {
	uc := newTestUseCases(&fakeKtalkAPI{})
	h := NewHandler(uc, &fakeLogger{})

	// Malformed JSON body.
	req := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: ToolListRecordings, Arguments: json.RawMessage(`{`)}}
	res, err := h(context.Background(), req)
	if err == nil {
		t.Fatal("expected error for malformed arguments")
	}
	assertInvalidParams(t, err)
	if res != nil {
		t.Fatalf("expected nil result, got %+v", res)
	}
}

func TestHandler_GetTranscript_UpstreamError_ToolError(t *testing.T) {
	sentinel := errors.New("upstream 500")
	api := &fakeKtalkAPI{transcriptFn: func(context.Context, domain.Space, string) (domain.Transcript, error) {
		return domain.Transcript{}, sentinel
	}}
	uc := newTestUseCases(api)
	logger := &fakeLogger{}
	h := NewHandler(uc, logger)

	res, err := h(context.Background(), callReq(ToolGetTranscript, map[string]any{"space": "acme", "recording_key": "r"}))
	if err != nil {
		t.Fatalf("upstream error should become a tool error result, not a protocol error: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected IsError=true for upstream error")
	}
	assertLogged(t, logger, ToolGetTranscript, "error")
}

func TestHandler_GetTranscript_OK(t *testing.T) {
	uc := newTestUseCases(&fakeKtalkAPI{})
	h := NewHandler(uc, &fakeLogger{})
	res, err := h(context.Background(), callReq(ToolGetTranscript, map[string]any{"space": "acme", "recording_key": "r"}))
	if err != nil {
		t.Fatalf("GetTranscript: %v", err)
	}
	if res.IsError {
		t.Fatal("expected success")
	}
	if res.StructuredContent == nil {
		t.Fatal("expected structured content")
	}
}

func TestHandler_GetSummary_OK(t *testing.T) {
	uc := newTestUseCases(&fakeKtalkAPI{})
	h := NewHandler(uc, &fakeLogger{})
	res, err := h(context.Background(), callReq(ToolGetSummary, map[string]any{
		"space": "acme", "recording_key": "r", "summarization_type": "protocol",
	}))
	if err != nil {
		t.Fatalf("GetSummary: %v", err)
	}
	if res.IsError || res.StructuredContent == nil {
		t.Fatalf("expected success with structured content, got isError=%v", res.IsError)
	}
}

func TestHandler_GetMeetingContext_OK(t *testing.T) {
	uc := newTestUseCases(&fakeKtalkAPI{})
	h := NewHandler(uc, &fakeLogger{})
	res, err := h(context.Background(), callReq(ToolGetMeetingContext, map[string]any{
		"space": "acme", "recording_key": "r",
	}))
	if err != nil {
		t.Fatalf("GetMeetingContext: %v", err)
	}
	if res.IsError {
		t.Fatal("expected success")
	}
	data := mustMarshal(t, res.StructuredContent)
	var m map[string]any
	json.Unmarshal(data, &m)
	if _, hasSummary := m["summary"]; !hasSummary {
		t.Fatalf("meeting context missing summary: %s", data)
	}
	if _, hasTranscript := m["transcript"]; !hasTranscript {
		t.Fatalf("meeting context missing transcript: %s", data)
	}
}

func TestHandler_UnknownTool(t *testing.T) {
	uc := newTestUseCases(&fakeKtalkAPI{})
	h := NewHandler(uc, &fakeLogger{})
	res, err := h(context.Background(), callReq("ktalk_bogus", nil))
	if err == nil {
		t.Fatal("expected error for unknown tool")
	}
	var we *jsonrpc.Error
	if !errors.As(err, &we) || we.Code != jsonrpc.CodeMethodNotFound {
		t.Fatalf("expected MethodNotFound, got %v", err)
	}
	if res != nil {
		t.Fatalf("expected nil result, got %+v", res)
	}
}

func TestHandler_NilLogger(t *testing.T) {
	uc := newTestUseCases(&fakeKtalkAPI{})
	h := NewHandler(uc, nil) // must not panic
	res, err := h(context.Background(), callReq(ToolListSpaces, nil))
	if err != nil {
		t.Fatalf("ListSpaces: %v", err)
	}
	if res.IsError {
		t.Fatal("expected success")
	}
}

func TestHandler_ErrorMapping_ValidationToInvalidParams(t *testing.T) {
	uc := newTestUseCases(&fakeKtalkAPI{})
	h := NewHandler(uc, &fakeLogger{})
	// missing recording_key for a space-configured call -> ValidationError.
	res, err := h(context.Background(), callReq(ToolGetTranscript, map[string]any{"space": "acme"}))
	if err == nil {
		t.Fatal("expected InvalidParams for missing recording_key")
	}
	assertInvalidParams(t, err)
	if res != nil {
		t.Fatalf("expected nil result on InvalidParams, got %+v", res)
	}
}

func TestHandler_MalformedArgs_AllTools(t *testing.T) {
	useCases := newTestUseCases(&fakeKtalkAPI{})
	handler := NewHandler(useCases, &fakeLogger{})
	names := []string{
		ToolListRecordings, ToolGetTranscript, ToolGetSummary, ToolGetMeetingContext,
		ToolSearchUsers,
	}
	for _, name := range names {
		req := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: name, Arguments: json.RawMessage(`{`)}}
		res, err := handler(context.Background(), req)
		if err == nil {
			t.Fatalf("%s: expected InvalidParams for malformed args", name)
		}
		assertInvalidParams(t, err)
		if res != nil {
			t.Fatalf("%s: expected nil result, got %+v", name, res)
		}
	}
}

func TestHandler_GetSummary_UpstreamError_ToolError(t *testing.T) {
	sentinel := errors.New("summary upstream fail")
	api := &fakeKtalkAPI{summaryFn: func(context.Context, domain.Space, string,
		domain.SummarizationType,
	) (domain.Summary, error) {
		return domain.Summary{}, sentinel
	}}
	uc := newTestUseCases(api)
	h := NewHandler(uc, &fakeLogger{})
	res, err := h(context.Background(), callReq(ToolGetSummary, map[string]any{
		"space": "acme", "recording_key": "r", "summarization_type": "shortSummary",
	}))
	if err != nil {
		t.Fatalf("expected tool error result, got protocol error: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected IsError=true for upstream summary error")
	}
}

func TestHandler_GetMeetingContext_UpstreamError_ToolError(t *testing.T) {
	sentinel := errors.New("meeting upstream fail")
	api := &fakeKtalkAPI{summaryFn: func(context.Context, domain.Space, string,
		domain.SummarizationType,
	) (domain.Summary, error) {
		return domain.Summary{}, sentinel
	}}
	uc := newTestUseCases(api)
	h := NewHandler(uc, &fakeLogger{})
	res, err := h(context.Background(), callReq(ToolGetMeetingContext, map[string]any{
		"space": "acme", "recording_key": "r",
	}))
	if err != nil {
		t.Fatalf("expected tool error result, got protocol error: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected IsError=true for upstream meeting-context error")
	}
}

func TestHandler_SearchUsers_OK(t *testing.T) {
	api := &fakeKtalkAPI{}
	uc := newTestUseCases(api)
	logger := &fakeLogger{}
	h := NewHandler(uc, logger)
	res, err := h(context.Background(), callReq(ToolSearchUsers, map[string]any{"space": "acme", "query": "ali"}))
	if err != nil {
		t.Fatalf("SearchUsers: %v", err)
	}
	if res.IsError || res.StructuredContent == nil {
		t.Fatalf("expected success, isError=%v", res.IsError)
	}
	data := mustMarshal(t, res.StructuredContent)
	var m map[string]any
	json.Unmarshal(data, &m)
	if _, has := m["users"]; !has {
		t.Fatalf("users missing: %s", data)
	}
	if len(api.calls) != 1 || api.calls[0].filter.Query != "ali" {
		t.Fatalf("SearchUsers filter not forwarded: %+v", api.calls)
	}
	assertLogged(t, logger, ToolSearchUsers, "ok")
}

func TestHandler_SearchUsers_InvalidParams(t *testing.T) {
	api := &fakeKtalkAPI{}
	uc := newTestUseCases(api)
	h := NewHandler(uc, &fakeLogger{})
	res, err := h(context.Background(), callReq(ToolSearchUsers, map[string]any{"space": "acme", "top": 5000}))
	if err == nil {
		t.Fatal("expected InvalidParams for invalid top")
	}
	assertInvalidParams(t, err)
	if res != nil {
		t.Fatalf("expected nil result, got %+v", res)
	}
	if len(api.calls) != 0 {
		t.Fatalf("port must not be called")
	}
}

func TestHandler_SearchUsers_UpstreamError_ToolError(t *testing.T) {
	sentinel := errors.New("users upstream fail")
	api := &fakeKtalkAPI{usersFn: func(context.Context, domain.Space, domain.SearchUsersFilter) (domain.UserList, error) {
		return domain.UserList{}, sentinel
	}}
	uc := newTestUseCases(api)
	h := NewHandler(uc, &fakeLogger{})
	res, err := h(context.Background(), callReq(ToolSearchUsers, map[string]any{"space": "acme"}))
	if err != nil {
		t.Fatalf("expected tool error result, got protocol error: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected IsError=true")
	}
}

func TestSuccessResult_MarshalError(t *testing.T) {
	_, err := successResult(map[string]any{"bad": make(chan int)})
	if err == nil {
		t.Fatal("expected marshal error for unmarshalable value")
	}
}

func TestDispatch_Default(t *testing.T) {
	uc := newTestUseCases(&fakeKtalkAPI{})
	res, err := dispatch(context.Background(), uc, callReq("ktalk_nope", nil))
	if err == nil {
		t.Fatal("expected error for unknown tool")
	}
	var we *jsonrpc.Error
	if !errors.As(err, &we) || we.Code != jsonrpc.CodeMethodNotFound {
		t.Fatalf("expected MethodNotFound, got %v", err)
	}
	if res != nil {
		t.Fatalf("expected nil result, got %+v", res)
	}
}

func TestHandleGetTranscript_EmptyRecordingKey_InvalidParams(t *testing.T) {
	uc := newTestUseCases(&fakeKtalkAPI{})
	h := NewHandler(uc, &fakeLogger{})
	res, err := h(context.Background(), callReq(ToolGetTranscript, map[string]any{"space": "acme"}))
	if err == nil {
		t.Fatal("expected InvalidParams for missing recording_key")
	}
	assertInvalidParams(t, err)
	if res != nil {
		t.Fatalf("expected nil result, got %+v", res)
	}
}

func TestRegister(t *testing.T) {
	uc := newTestUseCases(&fakeKtalkAPI{})
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "v0.0.1"}, nil)
	Register(server, uc, &fakeLogger{})

	ctx := context.Background()
	clientSession, err := connectServer(ctx, server)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer clientSession.Close()

	count := 0
	names := map[string]bool{}
	for tool, err := range clientSession.Tools(ctx, nil) {
		if err != nil {
			t.Fatalf("Tools iteration: %v", err)
		}
		count++
		names[tool.Name] = true
	}
	if count != 6 {
		t.Fatalf("server registered %d tools, want 6", count)
	}
	registeredNames := []string{
		ToolListSpaces, ToolListRecordings, ToolGetTranscript,
		ToolGetSummary, ToolGetMeetingContext, ToolSearchUsers,
	}
	for _, n := range registeredNames {
		if !names[n] {
			t.Errorf("server missing tool %q", n)
		}
	}
}

func TestRegister_EndToEndCall(t *testing.T) {
	api := &fakeKtalkAPI{}
	uc := newTestUseCases(api)
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "v0.0.1"}, nil)
	Register(server, uc, &fakeLogger{})

	ctx := context.Background()
	clientSession, err := connectServer(ctx, server)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer clientSession.Close()

	res, err := clientSession.CallTool(ctx, &mcp.CallToolParams{Name: ToolListSpaces})
	if err != nil {
		t.Fatalf("CallTool ListSpaces: %v", err)
	}
	if res.IsError {
		t.Fatal("ListSpaces call should succeed")
	}
	if res.StructuredContent == nil {
		t.Fatal("expected structured content over the wire")
	}
}

// helpers

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	return b
}

func assertInvalidParams(t *testing.T, err error) {
	t.Helper()
	var we *jsonrpc.Error
	if !errors.As(err, &we) {
		t.Fatalf("expected *jsonrpc.Error (InvalidParams), got %T: %v", err, err)
	}
	if we.Code != jsonrpc.CodeInvalidParams {
		t.Fatalf("expected code %d (InvalidParams), got %d", jsonrpc.CodeInvalidParams, we.Code)
	}
}

func assertLogged(t *testing.T, logger *fakeLogger, tool, outcome string) {
	t.Helper()
	records := logger.all()
	if len(records) != 1 {
		t.Fatalf("expected 1 access record, got %d", len(records))
	}
	record := records[0]
	if record.Tool != tool {
		t.Errorf("access record tool = %q, want %q", record.Tool, tool)
	}
	if record.Outcome != outcome {
		t.Errorf("access record outcome = %q, want %q", record.Outcome, outcome)
	}
	if record.Source != SourceStdio {
		t.Errorf("access record source = %q, want %q", record.Source, SourceStdio)
	}
	if record.Duration < 0 {
		t.Errorf("access record duration must be >= 0")
	}
}

func TestRedactedArgs(t *testing.T) {
	if got := redactedArgs(nil); got != nil {
		t.Fatalf("redactedArgs(nil) = %v, want nil", got)
	}
	got := redactedArgs(json.RawMessage(`{"space":"acme"}`))
	if !reflect.DeepEqual(got, map[string]any{"space": "acme"}) {
		t.Fatalf("redactedArgs = %v", got)
	}
	got2 := redactedArgs(json.RawMessage(`{bad`))
	if len(got2) != 0 {
		t.Fatalf("redactedArgs(malformed) = %v, want empty", got2)
	}
}

func TestUnmarshalArgs(t *testing.T) {
	var args summaryArgs
	req := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{}}
	if err := unmarshalArgs(req, &args); err != nil {
		t.Fatalf("unmarshalArgs(empty): %v", err)
	}
	req2 := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Arguments: json.RawMessage(`null`)}}
	if err := unmarshalArgs(req2, &args); err != nil {
		t.Fatalf("unmarshalArgs(null): %v", err)
	}
	req3 := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Arguments: json.RawMessage(`{"space":"acme"}`)}}
	if err := unmarshalArgs(req3, &args); err != nil {
		t.Fatalf("unmarshalArgs(valid): %v", err)
	}
	if args.Space != "acme" {
		t.Fatalf("unmarshalArgs space = %q", args.Space)
	}
	req4 := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Arguments: json.RawMessage(`{`)}}
	if err := unmarshalArgs(req4, &args); err == nil {
		t.Fatal("unmarshalArgs(malformed) should error")
	}
}
