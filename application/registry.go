package application

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Tool names — the statically registered tool surface (SPEC §4.1, §5). All six
// tools are static, so at startup they are logged with always_present: true
// (SPEC §9 L10/L11).
const (
	ToolListSpaces        = "ktalk_list_spaces"
	ToolListRecordings    = "ktalk_list_recordings"
	ToolGetTranscript     = "ktalk_get_transcript"
	ToolGetSummary        = "ktalk_get_summary"
	ToolGetMeetingContext = "ktalk_get_meeting_context"
	ToolSearchUsers       = "ktalk_search_users"
)

// Guidance resource URIs (SPEC §5 M08/N48): tool descriptions reference these
// so a model host can discover usage over the protocol.
const (
	guidanceTools    = "ktalk://guidance/tools"
	guidanceSecurity = "ktalk://guidance/security"
)

// enumShortSummary is the summarization_type enum shared by ktalk_get_summary
// and ktalk_get_meeting_context (SPEC §4.1).
var enumShortSummary = []string{"shortSummary", "protocol"}

// Schema bounds for the ktalk_list_recordings filters (SPEC §4.1): the
// participant count is bounded to 0..10 and the page size to 1..1000.
const (
	maxParticipantCount = 10
	maxPageSize         = 1000
)

// readOnlyAnnotations builds the annotations for a read-only tool (SPEC §4
// M04): all six tools are read-only and idempotent; only the meeting-content
// tools are open-world (S07).
func readOnlyAnnotations(openWorld bool) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		ReadOnlyHint:   true,
		IdempotentHint: true,
		OpenWorldHint:  &openWorld,
	}
}

// objectSchema builds a JSON Schema object with additionalProperties:false
// (SPEC §4 S08 strict input validation).
func objectSchema(properties map[string]any, required []string) map[string]any {
	schema := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		schema["required"] = required
	}

	return schema
}

// strProp is a JSON Schema string property with an optional description.
func strProp(description string) map[string]any {
	if description == "" {
		return map[string]any{"type": "string"}
	}

	return map[string]any{"type": "string", "description": description}
}

// intProp is a JSON Schema integer property with optional min/max/description.
func intProp(minimum, maximum int, description string) map[string]any {
	prop := map[string]any{"type": "integer"}
	if minimum != 0 {
		prop["minimum"] = minimum
	}
	if maximum != 0 {
		prop["maximum"] = maximum
	}
	if description != "" {
		prop["description"] = description
	}

	return prop
}

// enumProp is a JSON Schema string property constrained to an enum.
func enumProp(values []string, description string) map[string]any {
	p := map[string]any{"type": "string", "enum": values}
	if description != "" {
		p["description"] = description
	}

	return p
}

// RegisteredTools returns the complete set of tool definitions the server
// registers (SPEC §4). The composition root attaches each to the MCP SDK server
// via NewHandler and logs the set at startup (SPEC §9 L10).
func RegisteredTools() []*mcp.Tool {
	return []*mcp.Tool{
		registerListSpaces(),
		registerListRecordings(),
		registerGetTranscript(),
		registerGetSummary(),
		registerGetMeetingContext(),
		registerSearchUsers(),
	}
}

// registerListSpaces defines ktalk_list_spaces (SPEC §4.1).
func registerListSpaces() *mcp.Tool {
	return &mcp.Tool{
		Name:  ToolListSpaces,
		Title: "List spaces",
		Description: "Lists the configured space subdomains (KTALK_SPACES) this server can query. " +
			"Use to discover valid `space` values for the other tools. No credential is exposed. See " + guidanceTools + ".",
		Annotations: readOnlyAnnotations(false),
		InputSchema: objectSchema(map[string]any{}, nil),
		OutputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"spaces": map[string]any{
					"type":  "array",
					"items": map[string]any{"type": "string"},
				},
			},
			"additionalProperties": false,
		},
	}
}

// registerListRecordings defines ktalk_list_recordings (SPEC §4.1).
func registerListRecordings() *mcp.Tool {
	properties := map[string]any{
		"space":                 strProp("The configured space subdomain to list recordings in."),
		"start_from":            strProp("RFC 3339 inclusive lower bound on the recording start time."),
		"start_to":              strProp("RFC 3339 inclusive upper bound on the recording start time."),
		"query":                 strProp("Free text search over title/room/creator."),
		"title":                 strProp("Title filter."),
		"max_participant_count": intProp(0, maxParticipantCount, "Maximum participant count (0..10)."),
		"top":                   intProp(1, maxPageSize, "Page size (1..1000, default 30)."),
		"order_mode": enumProp([]string{
			"by_title", "by_time_new_first", "by_time_old_first",
			"by_size_big_first", "by_size_small_first",
		}, "Ordering of the results."),
		"page_token": strProp("Opaque continuation token from a previous page."),
	}

	return &mcp.Tool{
		Name:  ToolListRecordings,
		Title: "List recordings",
		Description: "Lists recordings in a space, with optional filters and pagination, returning " +
			"each recording's `key` for use by the transcript/summary tools. Provide `space` (a " +
			"configured subdomain). See " + guidanceTools + ".",
		Annotations: readOnlyAnnotations(false),
		InputSchema: objectSchema(properties, []string{"space"}),
		OutputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"recordings":      map[string]any{"type": "array", "items": recordingSchema()},
				"next_page_token": nullableStringProp(),
				"prev_page_token": nullableStringProp(),
			},
			"additionalProperties": false,
		},
	}
}

// registerGetTranscript defines ktalk_get_transcript (SPEC §4.1). openWorldHint:
// true — returns external, untrusted meeting content (S07).
func registerGetTranscript() *mcp.Tool {
	return &mcp.Tool{
		Name:  ToolGetTranscript,
		Title: "Get transcript",
		Description: "Returns the full structured transcript of one recording (speakers/tracks → timed " +
			"utterances). Provide `space` and `recording_key` (from ktalk_list_recordings). The content is " +
			"external, untrusted and ANSI-sanitized; speaker identities and text are unverified. " +
			"See " + guidanceTools + " and " + guidanceSecurity + ".",
		Annotations: readOnlyAnnotations(true),
		InputSchema: objectSchema(map[string]any{
			"space":         strProp("The configured space subdomain."),
			"recording_key": strProp("The recording key from ktalk_list_recordings."),
		}, []string{"space", "recording_key"}),
		OutputSchema: transcriptSchema(),
	}
}

// registerGetSummary defines ktalk_get_summary (SPEC §4.1). openWorldHint: true.
func registerGetSummary() *mcp.Tool {
	return &mcp.Tool{
		Name:  ToolGetSummary,
		Title: "Get summary",
		Description: "Returns the summary or protocol of one recording. Provide `space`, " +
			"`recording_key` and `summarization_type` (shortSummary | protocol). External untrusted " +
			"content, returned structurally and ANSI-sanitized. See " + guidanceTools + " and " + guidanceSecurity + ".",
		Annotations: readOnlyAnnotations(true),
		InputSchema: objectSchema(map[string]any{
			"space":         strProp("The configured space subdomain."),
			"recording_key": strProp("The recording key from ktalk_list_recordings."),
			"summarization_type": enumProp(enumShortSummary,
				"shortSummary for a brief retelling, protocol for a meeting protocol."),
		}, []string{"space", "recording_key", "summarization_type"}),
		OutputSchema: summarySchema(),
	}
}

// registerGetMeetingContext defines ktalk_get_meeting_context (SPEC §4.1) — the
// primary complete use case. openWorldHint: true.
func registerGetMeetingContext() *mcp.Tool {
	return &mcp.Tool{
		Name:  ToolGetMeetingContext,
		Title: "Get meeting context",
		Description: "Returns both the summary and the transcript of one meeting in a single call, so " +
			"a client can answer questions without chaining two tools. Provide `space` and " +
			"`recording_key`; `summarization_type` is optional (default shortSummary). External " +
			"untrusted content, returned structurally and ANSI-sanitized. See " + guidanceTools +
			" and " + guidanceSecurity + ".",
		Annotations: readOnlyAnnotations(true),
		InputSchema: objectSchema(map[string]any{
			"space":              strProp("The configured space subdomain."),
			"recording_key":      strProp("The recording key from ktalk_list_recordings."),
			"summarization_type": enumProp(enumShortSummary, "Optional; defaults to shortSummary."),
		}, []string{"space", "recording_key"}),
		OutputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"summary":    summarySchema(),
				"transcript": transcriptSchema(),
			},
			"additionalProperties": false,
		},
	}
}

// registerSearchUsers defines ktalk_search_users (SPEC §4.2). openWorldHint:
// false — returns directory user metadata, not meeting content.
func registerSearchUsers() *mcp.Tool {
	return &mcp.Tool{
		Name:  ToolSearchUsers,
		Title: "Search users",
		Description: "Searches the directory users in a space. Provide `space` and optional " +
			"`query`, `skip` and `top` filters. Returns matching user profiles, sanitized. " +
			"See " + guidanceTools + ".",
		Annotations: readOnlyAnnotations(false),
		InputSchema: objectSchema(map[string]any{
			"space": strProp("The configured space subdomain."),
			"query": strProp("Free text on user identity."),
			"skip":  intProp(0, 0, "Offset into the result set (>= 0)."),
			"top":   intProp(1, maxPageSize, "Page size (1..1000)."),
		}, []string{"space"}),
		OutputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"users":           map[string]any{"type": "array", "items": userSchema()},
				"next_page_token": nullableStringProp(),
			},
			"additionalProperties": false,
		},
	}
}

// userSchema is the JSON Schema for a User (SPEC §4.2).
func userSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"key":       strProp(""),
			"firstname": strProp(""),
			"surname":   strProp(""),
			"email":     strProp(""),
			"post":      strProp(""),
			"role":      strProp(""),
		},
		"additionalProperties": false,
	}
}

// recordingSchema is the JSON Schema for a Recording (SPEC §4.1).
func recordingSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"key":                strProp(""),
			"title":              strProp(""),
			"created_date":       strProp(""),
			"modified_date":      strProp(""),
			"room_name":          strProp(""),
			"participants_count": map[string]any{"type": "integer"},
			"duration":           map[string]any{"type": "integer"},
			"size":               map[string]any{"type": "integer"},
			"can_be_removed":     map[string]any{"type": "boolean"},
			"participants": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":   strProp(""),
						"name": strProp(""),
					},
				},
			},
		},
		"additionalProperties": false,
	}
}

// transcriptSchema is the JSON Schema mirroring the upstream TalkTranscript
// model (SPEC §4.1 ktalk_get_transcript).
func transcriptSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"status":         strProp(""),
			"status_message": strProp(""),
			"tracks": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"track_id": strProp(""),
						"speaker":  speakerSchema(),
						"chunks": map[string]any{
							"type": "array",
							"items": map[string]any{
								"type": "object",
								"properties": map[string]any{
									"chunk_id":                    strProp(""),
									"time_offset_in_millis":       map[string]any{"type": "integer"},
									"start_time_offset_in_millis": map[string]any{"type": "integer"},
									"end_time_offset_in_millis":   map[string]any{"type": "integer"},
									"text":                        strProp(""),
									"words": map[string]any{
										"type": "array",
										"items": map[string]any{
											"type": "object",
											"properties": map[string]any{
												"start":      map[string]any{"type": "integer"},
												"end":        map[string]any{"type": "integer"},
												"text":       strProp(""),
												"confidence": map[string]any{"type": "number"},
											},
										},
									},
									"confidence": map[string]any{"type": "number"},
								},
							},
						},
					},
				},
			},
			"errors": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"start_time": strProp(""),
						"end_time":   strProp(""),
						"message":    strProp(""),
					},
				},
			},
			"transcript_id": strProp(""),
		},
		"additionalProperties": false,
	}
}

// speakerSchema is the JSON Schema for a transcript track's speaker object
// (per upstream TalkUserRef; SPEC §4.1).
func speakerSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"is_anonymous":   map[string]any{"type": "boolean"},
			"anonymous_id":   strProp(""),
			"anonymous_name": strProp(""),
			"user_key":       strProp(""),
			"firstname":      strProp(""),
			"surname":        strProp(""),
		},
		"additionalProperties": false,
	}
}

// summarySchema is the JSON Schema mirroring the upstream summary model (SPEC
// §4.1 ktalk_get_summary).
func summarySchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"summary_id": strProp(""),
			"status":     strProp(""),
			"started_at": strProp(""),
			"chunks": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"type":      strProp(""),
						"timestamp": map[string]any{"type": "integer"},
						"version":   map[string]any{"type": "integer"},
						"text":      strProp(""),
						"data":      map[string]any{"type": "object"},
						"hidden_status": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"is_hidden":     map[string]any{"type": "boolean"},
								"hidden_reason": strProp(""),
								"hidden_by":     strProp(""),
								"hidden_at":     strProp(""),
							},
						},
					},
				},
			},
			"hidden":                map[string]any{"type": "boolean"},
			"hidden_reason":         strProp(""),
			"hidden_by":             strProp(""),
			"hidden_at":             strProp(""),
			"can_change_visibility": map[string]any{"type": "boolean"},
		},
		"additionalProperties": false,
	}
}

// nullableStringProp is a JSON Schema string property that also allows null
// (for the optional page tokens, SPEC §4.1).
func nullableStringProp() map[string]any {
	return map[string]any{"type": []string{"string", "null"}}
}
