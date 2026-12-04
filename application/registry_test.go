package application

import (
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRegisteredTools_AllFivePresent(t *testing.T) {
	tools := RegisteredTools()
	if len(tools) != 6 {
		t.Fatalf("RegisteredTools() returned %d tools, want 6", len(tools))
	}

	wantNames := []string{
		ToolListSpaces,
		ToolListRecordings,
		ToolGetTranscript,
		ToolGetSummary,
		ToolGetMeetingContext,
		ToolSearchUsers,
	}
	for i, want := range wantNames {
		if tools[i].Name != want {
			t.Fatalf("tools[%d].Name = %q, want %q", i, tools[i].Name, want)
		}
	}
}

func TestRegisteredTools_Annotations(t *testing.T) {
	openWorld := map[string]bool{
		ToolListSpaces:        false,
		ToolListRecordings:    false,
		ToolGetTranscript:     true,
		ToolGetSummary:        true,
		ToolGetMeetingContext: true,
		ToolSearchUsers:       false,
	}
	for _, tool := range RegisteredTools() {
		if tool.Annotations == nil {
			t.Fatalf("%s: annotations are nil", tool.Name)
		}
		if !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s: ReadOnlyHint should be true", tool.Name)
		}
		if !tool.Annotations.IdempotentHint {
			t.Errorf("%s: IdempotentHint should be true", tool.Name)
		}
		if tool.Annotations.OpenWorldHint == nil {
			t.Fatalf("%s: OpenWorldHint is nil", tool.Name)
		}
		if *tool.Annotations.OpenWorldHint != openWorld[tool.Name] {
			t.Errorf("%s: OpenWorldHint = %v, want %v", tool.Name, *tool.Annotations.OpenWorldHint, openWorld[tool.Name])
		}
	}
}

func TestRegisteredTools_InputSchemaObjectAndStrict(t *testing.T) {
	for _, tool := range RegisteredTools() {
		s := asSchema(t, tool)
		if s["type"] != "object" {
			t.Errorf("%s: input schema type = %v, want object", tool.Name, s["type"])
		}
		if s["additionalProperties"] != false {
			t.Errorf("%s: input schema additionalProperties = %v, want false", tool.Name, s["additionalProperties"])
		}
	}
}

func TestRegisteredTools_RequiredParams(t *testing.T) {
	wantRequired := map[string][]string{
		ToolListSpaces:        nil,
		ToolListRecordings:    {"space"},
		ToolGetTranscript:     {"space", "recording_key"},
		ToolGetSummary:        {"space", "recording_key", "summarization_type"},
		ToolGetMeetingContext: {"space", "recording_key"},
		ToolSearchUsers:       {"space"},
	}
	for _, tool := range RegisteredTools() {
		s := asSchema(t, tool)
		required, _ := s["required"].([]any)
		got := make([]string, 0, len(required))
		for _, r := range required {
			v, _ := r.(string)
			got = append(got, v)
		}
		want := wantRequired[tool.Name]
		if !equalStrings(got, want) {
			t.Errorf("%s: required = %v, want %v", tool.Name, got, want)
		}
	}
}

func TestRegisteredTools_SummarizationTypeEnum(t *testing.T) {
	for _, name := range []string{ToolGetSummary, ToolGetMeetingContext} {
		for _, tool := range RegisteredTools() {
			if tool.Name != name {
				continue
			}
			s := asSchema(t, tool)
			props, _ := s["properties"].(map[string]any)
			st, ok := props["summarization_type"].(map[string]any)
			if !ok {
				t.Fatalf("%s: no summarization_type property", tool.Name)
			}
			enum, _ := st["enum"].([]any)
			if len(enum) != 2 || enum[0] != "shortSummary" || enum[1] != "protocol" {
				t.Errorf("%s: summarization_type enum = %v, want [shortSummary protocol]", tool.Name, enum)
			}
		}
	}
}

func TestRegisteredTools_OutputSchemaObject(t *testing.T) {
	for _, tool := range RegisteredTools() {
		out, ok := tool.OutputSchema.(map[string]any)
		if !ok {
			t.Fatalf("%s: OutputSchema is not a map: %T", tool.Name, tool.OutputSchema)
		}
		if out["type"] != "object" {
			t.Errorf("%s: output schema type = %v, want object", tool.Name, out["type"])
		}
	}
}

func TestRegisteredTools_DescriptionsReferenceGuidance(t *testing.T) {
	for _, tool := range RegisteredTools() {
		if tool.Description == "" {
			t.Errorf("%s: description is empty", tool.Name)
		}
		if !contains(tool.Description, "ktalk://guidance/tools") {
			t.Errorf("%s: description should reference ktalk://guidance/tools", tool.Name)
		}
		openWorld := tool.Annotations != nil && tool.Annotations.OpenWorldHint != nil && *tool.Annotations.OpenWorldHint
		if openWorld && !contains(tool.Description, "ktalk://guidance/security") {
			t.Errorf("%s: openWorld tool description should reference ktalk://guidance/security", tool.Name)
		}
	}
}

func TestToolNameConstantsUnique(t *testing.T) {
	seen := map[string]bool{}
	names := []string{
		ToolListSpaces, ToolListRecordings, ToolGetTranscript,
		ToolGetSummary, ToolGetMeetingContext, ToolSearchUsers,
	}
	for _, n := range names {
		if seen[n] {
			t.Errorf("duplicate tool name constant %q", n)
		}
		seen[n] = true
	}
}

// TestTranscriptSchema_SpeakerIsObject pins that the transcript output schema
// models `speaker` as an object (matching the real upstream TalkUserRef), so
// strict clients receive the correct shape (SPEC §4.1 / S09).
func TestTranscriptSchema_SpeakerIsObject(t *testing.T) {
	var tool *mcp.Tool
	for _, t2 := range RegisteredTools() {
		if t2.Name == ToolGetTranscript {
			tool = t2
		}
	}
	if tool == nil {
		t.Fatal("ktalk_get_transcript not registered")
	}
	out, _ := tool.OutputSchema.(map[string]any)
	props, _ := out["properties"].(map[string]any)
	tracks, _ := props["tracks"].(map[string]any)
	items, _ := tracks["items"].(map[string]any)
	tprops, _ := items["properties"].(map[string]any)
	spk, ok := tprops["speaker"].(map[string]any)
	if !ok || spk["type"] != "object" {
		t.Fatalf("speaker schema = %v, want object", tprops["speaker"])
	}
	sprops, _ := spk["properties"].(map[string]any)
	for _, k := range []string{"is_anonymous", "anonymous_id", "anonymous_name", "user_key", "firstname", "surname"} {
		if _, ok := sprops[k]; !ok {
			t.Errorf("speaker schema missing key %q", k)
		}
	}
	if spk["additionalProperties"] != false {
		t.Fatalf("speaker schema additionalProperties = %v, want false", spk["additionalProperties"])
	}
}

// TestSearchUsersSchema_UserHasRole pins that ktalk_search_users' output schema
// exposes a `role` string property and is strict (additionalProperties:false)
// (SPEC §4.2).
func TestSearchUsersSchema_UserHasRole(t *testing.T) {
	var tool *mcp.Tool
	for _, t2 := range RegisteredTools() {
		if t2.Name == ToolSearchUsers {
			tool = t2
		}
	}
	if tool == nil {
		t.Fatal("ktalk_search_users not registered")
	}
	out, _ := tool.OutputSchema.(map[string]any)
	if out["additionalProperties"] != false {
		t.Fatalf("search_users output schema additionalProperties = %v, want false", out["additionalProperties"])
	}
	props, _ := out["properties"].(map[string]any)
	users, _ := props["users"].(map[string]any)
	items, _ := users["items"].(map[string]any)
	uprops, _ := items["properties"].(map[string]any)
	role, ok := uprops["role"].(map[string]any)
	if !ok || role["type"] != "string" {
		t.Fatalf("user schema role = %v, want string property", uprops["role"])
	}
}

// TestSummarySchema_HiddenStatusObject pins that the summary output schema
// models each chunk's hidden_status as a nested object (matching the real
// upstream TalkSummaryHiddenStatus).
func TestSummarySchema_HiddenStatusObject(t *testing.T) {
	var tool *mcp.Tool
	for _, t2 := range RegisteredTools() {
		if t2.Name == ToolGetSummary {
			tool = t2
		}
	}
	if tool == nil {
		t.Fatal("ktalk_get_summary not registered")
	}
	out, _ := tool.OutputSchema.(map[string]any)
	props, _ := out["properties"].(map[string]any)
	chunks, _ := props["chunks"].(map[string]any)
	items, _ := chunks["items"].(map[string]any)
	cprops, _ := items["properties"].(map[string]any)
	hs, ok := cprops["hidden_status"].(map[string]any)
	if !ok || hs["type"] != "object" {
		t.Fatalf("hidden_status schema = %v, want object", cprops["hidden_status"])
	}
	hprops, _ := hs["properties"].(map[string]any)
	for _, k := range []string{"is_hidden", "hidden_reason", "hidden_by", "hidden_at"} {
		if _, ok := hprops[k]; !ok {
			t.Errorf("hidden_status schema missing key %q", k)
		}
	}
}

// TestSummarySchema_ChunkTextAndData pins that each summary chunk's schema
// exposes BOTH `text` (string) and `data` (object) properties — `data` is the
// best-effort decoded JSON blob.
func TestSummarySchema_ChunkTextAndData(t *testing.T) {
	var tool *mcp.Tool
	for _, t2 := range RegisteredTools() {
		if t2.Name == ToolGetSummary {
			tool = t2
		}
	}
	if tool == nil {
		t.Fatal("ktalk_get_summary not registered")
	}
	out, _ := tool.OutputSchema.(map[string]any)
	props, _ := out["properties"].(map[string]any)
	chunks, _ := props["chunks"].(map[string]any)
	items, _ := chunks["items"].(map[string]any)
	cprops, _ := items["properties"].(map[string]any)

	text, present := cprops["text"].(map[string]any)
	if !present || text["type"] != "string" {
		t.Fatalf("chunk text schema = %v, want string", cprops["text"])
	}

	data, isObj := cprops["data"].(map[string]any)
	if !isObj || data["type"] != "object" {
		t.Fatalf("chunk data schema = %v, want object", cprops["data"])
	}
}

// asSchema returns the tool's InputSchema normalized through JSON so all array
// values are []any regardless of how the schema was built.
func asSchema(t *testing.T, tool *mcp.Tool) map[string]any {
	t.Helper()
	if tool.InputSchema == nil {
		t.Fatalf("%s: InputSchema is nil", tool.Name)
	}
	b, err := json.Marshal(tool.InputSchema)
	if err != nil {
		t.Fatalf("%s: marshal input schema: %v", tool.Name, err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("%s: unmarshal input schema: %v", tool.Name, err)
	}

	return m
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}

		return false
	}()
}
