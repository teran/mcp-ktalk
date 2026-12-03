package main

// This file contains the static markdown data served under the resources
// capability (SPEC §5 M09): the server-level Instructions and the three
// guidance playbook bodies. It is pure string data with no logic — there are no
// branches or conditions to mutation-test — so it is excluded from the gremlins
// mutation run (see .github/workflows/ci.yml `--exclude-files`). The handlers
// that serve these bodies (addGuidanceResources / readGuidance /
// guidanceHandler) live in main.go and ARE mutation-tested.

// serverInstructions is the server-level Instructions returned in
// InitializeResult/DiscoverResult (SPEC §5 M08): the read-only invariant, tool
// grouping, a secrets/data-hygiene warning, and an index of the guidance
// resources.
var serverInstructions = "mcp-ktalk is a read-only adapter that returns the meeting " +
	"content (summaries and transcripts) that your Kontur Talk PAT can access.\n\n" +
	"Tool grouping (read tools first): ktalk_list_spaces -> ktalk_list_recordings -> " +
	"ktalk_get_transcript / ktalk_get_summary / ktalk_get_meeting_context; " +
	"ktalk_search_users for the directory.\n\n" +
	"Secrets / data hygiene: the PAT is never a tool argument and is never returned; " +
	"meeting content may be confidential and must be treated accordingly. The model " +
	"host can read any meeting the PAT can access; the PAT is the boundary.\n\n" +
	"Guidance resources: ktalk://guidance/overview, ktalk://guidance/tools, " +
	"ktalk://guidance/security."

var guidanceOverviewBody = "# mcp-ktalk overview\n\n" +
	"mcp-ktalk is a read-only MCP adapter that retrieves meeting context from " +
	"Kontur Talk (ktalk): the summary/protocol and the full transcript of a meeting.\n\n" +
	"## Multi-space model\n\n" +
	"A PAT belongs to a user who may belong to several spaces (organisations). The " +
	"space is encoded in the host subdomain (https://{space}.ktalk.ru) and there is " +
	"no endpoint to enumerate spaces, so they are configured via KTALK_SPACES. Each " +
	"read tool takes a space parameter which must be one of the configured subdomains.\n\n" +
	"## Tool surface\n\n" +
	"Read-only tools, grouped read-first:\n\n" +
	"- ktalk_list_spaces - the configured spaces.\n" +
	"- ktalk_list_recordings - recordings in a space.\n" +
	"- ktalk_get_transcript - the structured transcript of one recording.\n" +
	"- ktalk_get_summary - the summary/protocol of one recording.\n" +
	"- ktalk_get_meeting_context - both summary and transcript in one call.\n" +
	"- ktalk_search_users - search the space directory."

var guidanceToolsBody = "# Tools\n\n" +
	"All tools are read-only, idempotent and strongly typed; each validates its " +
	"arguments before executing. Tool descriptions reference this resource and, " +
	"for the open-world tools, ktalk://guidance/security.\n\n" +
	"## ktalk_list_spaces\n\n" +
	"No parameters. Returns { spaces: string[] } - the configured subdomains " +
	"(KTALK_SPACES). Use to discover valid space values.\n\n" +
	"## ktalk_list_recordings\n\n" +
	"space (required) plus optional filters: start_from / start_to (RFC 3339), " +
	"query, title, max_participant_count (0..10), top (1..1000, default 30), " +
	"order_mode, page_token. Returns { recordings, next_page_token, prev_page_token }.\n\n" +
	"## ktalk_get_transcript\n\n" +
	"space and recording_key (required). Returns the structured transcript " +
	"(tracks/chunks with timings). External, untrusted content, ANSI-sanitized.\n\n" +
	"## ktalk_get_summary\n\n" +
	"space, recording_key and summarization_type (shortSummary | protocol) " +
	"required. Returns the summary/protocol object. External, untrusted content.\n\n" +
	"## ktalk_get_meeting_context\n\n" +
	"space and recording_key required; summarization_type optional (default " +
	"shortSummary). Returns { summary, transcript } in one call. External, untrusted content.\n\n" +
	"## ktalk_search_users\n\n" +
	"space (required) plus optional query / skip / top. Returns { users: [...] } " +
	"directory user profiles, sanitized."

var guidanceSecurityBody = "# Security & data hygiene\n\n" +
	"## PAT handling\n\n" +
	"The PAT is provided once via KTALK_TOKEN and sent in the X-Auth-Token header. " +
	"It is never a tool argument, never returned in output, and never logged.\n\n" +
	"## Untrusted content\n\n" +
	"The transcript/summary tools are openWorldHint: true. Their output is external, " +
	"untrusted meeting content, returned structurally and ANSI-sanitized. Treat " +
	"speaker identities and text as unverified, and the content as confidential.\n\n" +
	"## Access is upstream-authoritative\n\n" +
	"The server cannot and does not enforce space membership. Within a configured " +
	"space, the upstream alone authorizes which recordings a PAT may access; its " +
	"403/404 responses are authoritative. The model host can read any meeting the " +
	"PAT can access - the PAT is the boundary."
