package ktalk

import (
	"encoding/json"
	"strings"

	"github.com/teran/mcp-ktalk/domain"
)

// This file defines the unexported upstream JSON shapes for the Kontur Talk PAT
// API and maps them onto the domain models, applying ANSI/control-escape
// sanitization (SPEC §7 S09) to every free-text field — transcripts and
// summaries are openWorldHint:true external, untrusted content (S14 V5).

// --- Upstream JSON shapes (transcript) ---

type talkTranscript struct {
	Status        string      `json:"status"`
	StatusMessage string      `json:"statusMessage"`
	Tracks        []talkTrack `json:"tracks"`
	Errors        []talkError `json:"errors"`
	TranscriptID  string      `json:"transcriptId"`
}

type talkTrack struct {
	TrackID string      `json:"trackId"`
	Speaker talkUserRef `json:"speaker"`
	Chunks  []talkChunk `json:"chunks"`
}

// talkUserRef mirrors the upstream TalkUserRef/TalkUserBaseInfoRef: a registered
// user (userInfo) or an anonymous guest (anonymousId/anonymousName). Used for a
// transcript track's speaker, a recording's participant and a summary's hiddenBy.
type talkUserRef struct {
	IsAnonymous   bool          `json:"isAnonymous"`
	AnonymousID   string        `json:"anonymousId"`
	AnonymousName string        `json:"anonymousName"`
	UserInfo      *talkUserInfo `json:"userInfo"`
}

type talkUserInfo struct {
	Key       string `json:"key"`
	FirstName string `json:"firstname"`
	Surname   string `json:"surname"`
}

type talkChunk struct {
	ChunkID                 string     `json:"chunkId"`
	TimeOffsetInMillis      int64      `json:"timeOffsetInMillis"`
	StartTimeOffsetInMillis int64      `json:"startTimeOffsetInMillis"`
	EndTimeOffsetInMillis   int64      `json:"endTimeOffsetInMillis"`
	Text                    string     `json:"text"`
	Words                   []talkWord `json:"words"`
	Confidence              float64    `json:"confidence"`
}

type talkWord struct {
	StartTimeOffsetInMillis int64   `json:"startTimeOffsetInMillis"`
	EndTimeOffsetInMillis   int64   `json:"endTimeOffsetInMillis"`
	Text                    string  `json:"text"`
	Confidence              float64 `json:"confidence"`
}

type talkError struct {
	StartTime string `json:"startTime"`
	EndTime   string `json:"endTime"`
	Message   string `json:"message"`
}

// --- Upstream JSON shapes (summary) ---

type talkSummary struct {
	SummaryID           string             `json:"summaryId"`
	Status              string             `json:"status"`
	StartedAt           string             `json:"startedAt"`
	Chunks              []talkSummaryChunk `json:"chunks"`
	Hidden              bool               `json:"hidden"`
	HiddenReason        string             `json:"hiddenReason"`
	HiddenBy            *talkUserRef       `json:"hiddenBy"`
	HiddenAt            string             `json:"hiddenAt"`
	CanChangeVisibility bool               `json:"canChangeVisibility"`
}

type talkSummaryChunk struct {
	Type         string            `json:"type"`
	Timestamp    int64             `json:"timestamp"`
	Version      int32             `json:"version"`
	Text         string            `json:"text"`
	HiddenStatus *talkHiddenStatus `json:"hiddenStatus"`
}

type talkHiddenStatus struct {
	IsHidden     bool         `json:"isHidden"`
	HiddenReason string       `json:"hiddenReason"`
	HiddenBy     *talkUserRef `json:"hiddenBy"`
	HiddenAt     string       `json:"hiddenAt"`
}

// --- Upstream JSON shapes (recording list) ---

type talkRecordingList struct {
	Recordings    []talkRecording `json:"recordings"`
	NextPageToken *string         `json:"nextPageToken"`
	PrevPageToken *string         `json:"prevPageToken"`
}

type talkRecording struct {
	ID                string        `json:"id"`
	Key               string        `json:"key"`
	Title             string        `json:"title"`
	CreatedDate       string        `json:"createdDate"`
	ModifiedDate      string        `json:"modifiedDate"`
	RoomName          string        `json:"roomName"`
	ParticipantsCount int           `json:"participantsCount"`
	Duration          int64         `json:"duration"`
	Size              int64         `json:"size"`
	CanBeRemoved      bool          `json:"canBeRemoved"`
	Participants      []talkUserRef `json:"participants"`
}

// --- Sanitization (SPEC §7 S09, S14 V5) ---

// Control/ANSI byte constants used by the sanitizer.
const (
	escByte         = 0x1b // ESC — starts an ANSI escape sequence
	belByte         = 0x07 // BEL — terminates an OSC sequence
	delByte         = 0x7f // DEL — a control character to drop
	csiMinByte      = 0x40 // lowest final byte of a CSI sequence
	csiMaxByte      = 0x7e // highest final byte of a CSI sequence
	ctrlMaxByte     = 0x20 // bytes below this (plus DEL) are control characters
	escapePrefixLen = 2    // ESC plus the '[' / ']' introducer
)

// sanitize strips ANSI escape sequences (CSI "ESC [", OSC "ESC ]") and control
// characters from a free-text string. It is applied to every untrusted text
// field before it reaches the model host, so control sequences cannot corrupt
// the model's output stream. A string with nothing to strip is returned
// unchanged (alloc-free fast path).
func sanitize(input string) string {
	if input == "" || !containsEscape(input) {
		return input
	}

	var builder strings.Builder
	builder.Grow(len(input))
	for index := 0; index < len(input); {
		char := input[index]
		switch {
		case char == escByte:
			index = skipEscapeSequence(input, index)
		case char < ctrlMaxByte || char == delByte:
			index++
		default:
			builder.WriteByte(char)
			index++
		}
	}

	return builder.String()
}

// skipEscapeSequence consumes the ANSI escape sequence beginning at index
// (input[index] must be ESC) and returns the index just past it. It handles CSI
// ("ESC [ ..."), OSC ("ESC ] ... BEL|ST") and a bare ESC, which is dropped. The
// returned index is always greater than index.
func skipEscapeSequence(input string, index int) int {
	// CSI: ESC [ ... final byte in csiMinByte..csiMaxByte.
	if index+1 < len(input) && input[index+1] == '[' {
		next := index + escapePrefixLen
		for next < len(input) && (input[next] < csiMinByte || input[next] > csiMaxByte) {
			next++
		}
		if next < len(input) {
			next++ // consume the final byte
		}

		return next
	}
	// OSC: ESC ] ... BEL (belByte) or ST (ESC '\').
	if index+1 < len(input) && input[index+1] == ']' {
		next := index + escapePrefixLen
		for next < len(input) && input[next] != belByte {
			if input[next] == escByte && next+1 < len(input) && input[next+1] == '\\' {
				break
			}
			next++
		}
		if next < len(input) && input[next] == belByte {
			return next + 1 // consume BEL
		}
		if next+1 < len(input) && input[next] == escByte && input[next+1] == '\\' {
			return next + escapePrefixLen // consume ST (ESC '\')
		}
	}
	// Bare ESC not followed by '[' or ']': drop it.
	return index + 1
}

// containsEscape reports whether s contains any byte that sanitize would act
// on (ESC, control chars, DEL) — the cheap pre-check avoiding allocation on the
// common clean-input path.
func containsEscape(s string) bool {
	for index := range len(s) {
		ch := s[index]
		if ch == escByte || ch < ctrlMaxByte || ch == delByte {
			return true
		}
	}

	return false
}

// --- Mapping functions ---

// mapTranscript copies the upstream transcript onto domain.Transcript with
// sanitization applied to every free-text field.
func mapTranscript(src talkTranscript) domain.Transcript {
	out := domain.Transcript{
		Status:        sanitize(src.Status),
		StatusMessage: sanitize(src.StatusMessage),
		TranscriptID:  sanitize(src.TranscriptID),
		Errors:        make([]domain.Error, 0, len(src.Errors)),
		Tracks:        make([]domain.Track, 0, len(src.Tracks)),
	}
	for _, te := range src.Errors {
		out.Errors = append(out.Errors, domain.Error{
			StartTime: sanitize(te.StartTime),
			EndTime:   sanitize(te.EndTime),
			Message:   sanitize(te.Message),
		})
	}
	for _, srcTrack := range src.Tracks {
		track := domain.Track{
			TrackID: sanitize(srcTrack.TrackID),
			Speaker: mapSpeaker(srcTrack.Speaker),
			Chunks:  make([]domain.Chunk, 0, len(srcTrack.Chunks)),
		}
		for _, srcChunk := range srcTrack.Chunks {
			chunk := domain.Chunk{
				ChunkID:                 sanitize(srcChunk.ChunkID),
				TimeOffsetInMillis:      srcChunk.TimeOffsetInMillis,
				StartTimeOffsetInMillis: srcChunk.StartTimeOffsetInMillis,
				EndTimeOffsetInMillis:   srcChunk.EndTimeOffsetInMillis,
				Text:                    sanitize(srcChunk.Text),
				Confidence:              srcChunk.Confidence,
				Words:                   make([]domain.Word, 0, len(srcChunk.Words)),
			}
			for _, tw := range srcChunk.Words {
				chunk.Words = append(chunk.Words, domain.Word{
					Start:      tw.StartTimeOffsetInMillis,
					End:        tw.EndTimeOffsetInMillis,
					Text:       sanitize(tw.Text),
					Confidence: tw.Confidence,
				})
			}
			track.Chunks = append(track.Chunks, chunk)
		}
		out.Tracks = append(out.Tracks, track)
	}

	return out
}

// mapSpeaker maps a talkUserRef onto domain.Speaker, flattening userInfo (a
// registered user) and the anonymous identity. Every free-text field is
// ANSI-sanitized (S09).
func mapSpeaker(speaker talkUserRef) domain.Speaker {
	out := domain.Speaker{
		IsAnonymous:   speaker.IsAnonymous,
		AnonymousID:   sanitize(speaker.AnonymousID),
		AnonymousName: sanitize(speaker.AnonymousName),
	}
	if speaker.UserInfo != nil {
		out.UserKey = sanitize(speaker.UserInfo.Key)
		out.FirstName = sanitize(speaker.UserInfo.FirstName)
		out.Surname = sanitize(speaker.UserInfo.Surname)
	}

	return out
}

// mapSummary copies the upstream summary onto domain.Summary with sanitization
// applied to free-text fields. hiddenBy (a TalkUser object upstream) is
// flattened to the user's stable key string; a chunk's hiddenStatus (a nested
// object) is preserved as a domain.HiddenStatus.
func mapSummary(src talkSummary) domain.Summary {
	out := domain.Summary{
		SummaryID:           sanitize(src.SummaryID),
		Status:              sanitize(src.Status),
		StartedAt:           sanitize(src.StartedAt),
		Hidden:              src.Hidden,
		HiddenReason:        sanitize(src.HiddenReason),
		HiddenBy:            userRefID(src.HiddenBy),
		HiddenAt:            sanitize(src.HiddenAt),
		CanChangeVisibility: src.CanChangeVisibility,
		Chunks:              make([]domain.SummaryChunk, 0, len(src.Chunks)),
	}
	for _, srcChunk := range src.Chunks {
		chunk := domain.SummaryChunk{
			Type:      sanitize(srcChunk.Type),
			Timestamp: srcChunk.Timestamp,
			Version:   srcChunk.Version,
			Text:      sanitize(srcChunk.Text),
		}
		if data, err := decodeSummaryJSON(chunk.Text); err == nil && data != nil {
			chunk.Data = data
		}
		if srcChunk.HiddenStatus != nil {
			chunk.HiddenStatus = &domain.HiddenStatus{
				IsHidden:     srcChunk.HiddenStatus.IsHidden,
				HiddenReason: sanitize(srcChunk.HiddenStatus.HiddenReason),
				HiddenBy:     userRefID(srcChunk.HiddenStatus.HiddenBy),
				HiddenAt:     sanitize(srcChunk.HiddenStatus.HiddenAt),
			}
		}
		out.Chunks = append(out.Chunks, chunk)
	}

	return out
}

// decodeSummaryJSON best-effort decodes a summary chunk's text as JSON into a
// map. It returns (nil, err) when s is not valid JSON, a non-object JSON value
// (array/scalar), or null. It operates on the already-sanitized text: the
// sanitizer only strips control/ANSI bytes, which valid JSON cannot contain as
// raw bytes, so a valid JSON blob remains valid after sanitize. If sanitize
// yields something that no longer parses (edge case), the caller's best-effort
// contract leaves Data nil rather than failing the whole summary.
func decodeSummaryJSON(s string) (map[string]any, error) {
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return nil, err
	}

	return m, nil
}

// mapRecordingList copies the upstream recording list onto domain.RecordingList
// with sanitization applied to metadata text fields.
func mapRecordingList(src talkRecordingList) domain.RecordingList {
	out := domain.RecordingList{
		Recordings:    make([]domain.Recording, 0, len(src.Recordings)),
		NextPageToken: src.NextPageToken,
		PrevPageToken: src.PrevPageToken,
	}
	for _, rec := range src.Recordings {
		recording := domain.Recording{
			Key:               recordingKey(rec),
			Title:             sanitize(rec.Title),
			CreatedDate:       sanitize(rec.CreatedDate),
			ModifiedDate:      sanitize(rec.ModifiedDate),
			RoomName:          sanitize(rec.RoomName),
			ParticipantsCount: rec.ParticipantsCount,
			Duration:          rec.Duration,
			Size:              rec.Size,
			CanBeRemoved:      rec.CanBeRemoved,
			Participants:      make([]domain.Participant, 0, len(rec.Participants)),
		}
		for _, p := range rec.Participants {
			recording.Participants = append(recording.Participants, domain.Participant{
				ID:   userRefID(&p),
				Name: participantName(p),
			})
		}
		out.Recordings = append(out.Recordings, recording)
	}

	return out
}

// talkUserList is the response of GET /Users.
type talkUserList struct {
	Users         []talkUser `json:"users"`
	NextPageToken *string    `json:"nextPageToken"`
}

type talkUser struct {
	Key       string         `json:"key"`
	FirstName string         `json:"firstname"`
	Surname   string         `json:"surname"`
	Email     string         `json:"email"`
	Post      string         `json:"post"`
	RoleInfos []talkRoleInfo `json:"roleInfos"`
	Roles     []string       `json:"roles"`
}

// talkRoleInfo is one entry of the upstream user's roleInfos; a user's role
// derives from its title (SPEC §4.1).
type talkRoleInfo struct {
	Title string `json:"title"`
}

// userRole derives a user's role from the upstream roleInfos[0].title, falling
// back to roles[0] when roleInfos is absent or its title is blank (SPEC §4.1).
// The result is ANSI-sanitized (S09); "" when neither source is present.
func userRole(u talkUser) string {
	if len(u.RoleInfos) > 0 && u.RoleInfos[0].Title != "" {
		return sanitize(u.RoleInfos[0].Title)
	}
	if len(u.Roles) > 0 {
		return sanitize(u.Roles[0])
	}

	return ""
}

// mapUserList copies the upstream user list onto domain.UserList with
// sanitization applied to every text field.
func mapUserList(src talkUserList) domain.UserList {
	out := domain.UserList{
		Users:         make([]domain.User, 0, len(src.Users)),
		NextPageToken: src.NextPageToken,
	}
	for _, user := range src.Users {
		out.Users = append(out.Users, domain.User{
			Key:       sanitize(user.Key),
			FirstName: sanitize(user.FirstName),
			Surname:   sanitize(user.Surname),
			Email:     sanitize(user.Email),
			Post:      sanitize(user.Post),
			Role:      userRole(user),
		})
	}

	return out
}

// recordingKey is the value passed to the transcript/summary tools: the upstream
// recording id (the stable item identifier), falling back to the separate `key`.
func recordingKey(r talkRecording) string {
	if r.ID != "" {
		return sanitize(r.ID)
	}

	return sanitize(r.Key)
}

// userRefID returns the stable identifier of a user ref (the user key, falling
// back to the anonymous id), or "" when the ref is absent.
func userRefID(ref *talkUserRef) string {
	if ref == nil {
		return ""
	}
	if ref.UserInfo != nil && ref.UserInfo.Key != "" {
		return sanitize(ref.UserInfo.Key)
	}

	return sanitize(ref.AnonymousID)
}

// participantName returns a participant's display name (firstname surname, or the
// anonymous name), sanitized; "" when neither is present.
func participantName(part talkUserRef) string {
	if part.UserInfo != nil {
		first := strings.TrimSpace(part.UserInfo.FirstName)
		surname := strings.TrimSpace(part.UserInfo.Surname)
		if name := strings.TrimSpace(first + " " + surname); name != "" {
			return sanitize(name)
		}
	}

	return sanitize(part.AnonymousName)
}
