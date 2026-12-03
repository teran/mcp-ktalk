package application

import (
	"context"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/teran/mcp-ktalk/domain"
)

// fakeKtalkAPI is a boundary fake for the domain.KtalkAPI port, letting tests
// drive each use case and observe the arguments the use cases pass through.
type fakeKtalkAPI struct {
	mu     sync.Mutex
	listFn func(ctx context.Context, space domain.Space,
		filter domain.ListRecordingsFilter,
	) (domain.RecordingList, error)
	transcriptFn func(ctx context.Context, space domain.Space,
		recordingKey string,
	) (domain.Transcript, error)
	summaryFn func(ctx context.Context, space domain.Space, recordingKey string,
		t domain.SummarizationType,
	) (domain.Summary, error)
	usersFn func(ctx context.Context, space domain.Space,
		filter domain.SearchUsersFilter,
	) (domain.UserList, error)

	calls []apiCall
}

type apiCall struct {
	method string
	space  domain.Space
	key    string
	typ    domain.SummarizationType
	filter domain.SearchUsersFilter
}

func (f *fakeKtalkAPI) record(method string, space domain.Space, key string, typ domain.SummarizationType) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, apiCall{method: method, space: space, key: key, typ: typ})
}

func (f *fakeKtalkAPI) ListRecordings(ctx context.Context, space domain.Space,
	filter domain.ListRecordingsFilter,
) (domain.RecordingList, error) {
	f.record("ListRecordings", space, "", "")
	if f.listFn != nil {
		return f.listFn(ctx, space, filter)
	}

	return domain.RecordingList{Recordings: []domain.Recording{{Key: "k1", Title: space.String()}}}, nil
}

func (f *fakeKtalkAPI) GetTranscript(ctx context.Context, space domain.Space,
	recordingKey string,
) (domain.Transcript, error) {
	f.record("GetTranscript", space, recordingKey, "")
	if f.transcriptFn != nil {
		return f.transcriptFn(ctx, space, recordingKey)
	}

	return domain.Transcript{TranscriptID: recordingKey}, nil
}

func (f *fakeKtalkAPI) GetSummary(ctx context.Context, space domain.Space, recordingKey string,
	summaryType domain.SummarizationType,
) (domain.Summary, error) {
	f.record("GetSummary", space, recordingKey, summaryType)
	if f.summaryFn != nil {
		return f.summaryFn(ctx, space, recordingKey, summaryType)
	}

	return domain.Summary{SummaryID: recordingKey, Status: summaryType.String()}, nil
}

func (f *fakeKtalkAPI) SearchUsers(ctx context.Context, space domain.Space,
	filter domain.SearchUsersFilter,
) (domain.UserList, error) {
	f.mu.Lock()
	f.calls = append(f.calls, apiCall{method: "SearchUsers", space: space, filter: filter})
	f.mu.Unlock()
	if f.usersFn != nil {
		return f.usersFn(ctx, space, filter)
	}

	return domain.UserList{Users: []domain.User{{Key: "u1"}}}, nil
}

var _ domain.KtalkAPI = (*fakeKtalkAPI)(nil)

// fakeLogger captures AccessRecords for the handler tests.
type fakeLogger struct {
	mu      sync.Mutex
	records []AccessRecord
}

func (f *fakeLogger) LogAccess(_ context.Context, r AccessRecord) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.records = append(f.records, r)
}

func (f *fakeLogger) all() []AccessRecord {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]AccessRecord(nil), f.records...)
}

var _ AccessLogger = (*fakeLogger)(nil)

// connectServer wires an in-memory client to server for end-to-end tests.
func connectServer(ctx context.Context, server *mcp.Server) (*mcp.ClientSession, error) {
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		return nil, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "v0.0.1"}, nil)

	return client.Connect(ctx, clientTransport, nil)
}
