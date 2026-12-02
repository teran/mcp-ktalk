package domain

import "testing"

func TestOrderModeValid(t *testing.T) {
	tests := []struct {
		name string
		mode OrderMode
		want bool
	}{
		{name: "by_title", mode: OrderModeByTitle, want: true},
		{name: "by_time_new_first", mode: OrderModeByTimeNewFirst, want: true},
		{name: "by_time_old_first", mode: OrderModeByTimeOldFirst, want: true},
		{name: "by_size_big_first", mode: OrderModeBySizeBigFirst, want: true},
		{name: "by_size_small_first", mode: OrderModeBySizeSmallFirst, want: true},
		{name: "empty", mode: OrderMode(""), want: false},
		{name: "unknown", mode: OrderMode("by_unknown"), want: false},
		{name: "uppercase", mode: OrderMode("BY_TITLE"), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.mode.Valid(); got != tt.want {
				t.Fatalf("OrderMode(%q).Valid() = %v, want %v", tt.mode, got, tt.want)
			}
		})
	}
}

func TestOrderModeString(t *testing.T) {
	if got := OrderModeByTitle.String(); got != "by_title" {
		t.Fatalf("String() = %q, want %q", got, "by_title")
	}
}

func TestListRecordingsFilterValidate(t *testing.T) {
	tests := []struct {
		name    string
		filter  ListRecordingsFilter
		wantErr bool
	}{
		{name: "zero value ok", filter: ListRecordingsFilter{}, wantErr: false},
		{
			name: "valid full",
			filter: ListRecordingsFilter{
				StartFrom:           "2024-01-01T00:00:00Z",
				StartTo:             "2024-12-31T23:59:59Z",
				Query:               "standup",
				Title:               "Daily",
				MaxParticipantCount: 5,
				Top:                 30,
				OrderMode:           OrderModeByTimeNewFirst,
				PageToken:           "tok",
			},
			wantErr: false,
		},
		{name: "top 1 ok", filter: ListRecordingsFilter{Top: 1}, wantErr: false},
		{name: "top 1000 ok", filter: ListRecordingsFilter{Top: 1000}, wantErr: false},
		{name: "top 0 ok (unset)", filter: ListRecordingsFilter{Top: 0}, wantErr: false},
		{name: "top below 1", filter: ListRecordingsFilter{Top: -5}, wantErr: true},
		{name: "top above 1000", filter: ListRecordingsFilter{Top: 1001}, wantErr: true},
		{name: "max participants above 10", filter: ListRecordingsFilter{MaxParticipantCount: 11}, wantErr: true},
		{name: "max participants below 0", filter: ListRecordingsFilter{MaxParticipantCount: -1}, wantErr: true},
		{name: "max participants 0 ok", filter: ListRecordingsFilter{MaxParticipantCount: 0}, wantErr: false},
		{name: "max participants 10 ok", filter: ListRecordingsFilter{MaxParticipantCount: 10}, wantErr: false},
		{name: "invalid order mode", filter: ListRecordingsFilter{OrderMode: "bogus"}, wantErr: true},
		{name: "empty order mode ok", filter: ListRecordingsFilter{OrderMode: ""}, wantErr: false},
		{name: "invalid start_from", filter: ListRecordingsFilter{StartFrom: "not-a-time"}, wantErr: true},
		{name: "invalid start_to", filter: ListRecordingsFilter{StartTo: "12/12/2024"}, wantErr: true},
		{name: "empty timestamps ok", filter: ListRecordingsFilter{StartFrom: "", StartTo: ""}, wantErr: false},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := testCase.filter.Validate()
			if testCase.wantErr && err == nil {
				t.Fatalf("Validate() expected error, got none: %+v", testCase.filter)
			}
			if !testCase.wantErr && err != nil {
				t.Fatalf("Validate() unexpected error: %v (filter=%+v)", err, testCase.filter)
			}
		})
	}
}

func TestRecordingListConstruction(t *testing.T) {
	next := "next"
	list := RecordingList{
		Recordings: []Recording{
			{
				Key:               "key-1",
				Title:             "Standup",
				CreatedDate:       "2024-01-01T09:00:00Z",
				ModifiedDate:      "2024-01-01T10:00:00Z",
				RoomName:          "Team room",
				ParticipantsCount: 3,
				Duration:          3600,
				Size:              1024,
				CanBeRemoved:      true,
				Participants: []Participant{
					{ID: "u1", Name: "Alice"},
					{ID: "u2", Name: "Bob"},
				},
			},
		},
		NextPageToken: &next,
		PrevPageToken: nil,
	}

	if len(list.Recordings) != 1 {
		t.Fatalf("len(Recordings) = %d, want 1", len(list.Recordings))
	}
	rec := list.Recordings[0]
	if rec.Key != "key-1" || rec.Title != "Standup" || rec.RoomName != "Team room" {
		t.Fatalf("recording fields mismatch: %+v", rec)
	}
	if rec.ParticipantsCount != 3 || rec.Duration != 3600 || rec.Size != 1024 || !rec.CanBeRemoved {
		t.Fatalf("numeric recording fields mismatch: %+v", rec)
	}
	if len(rec.Participants) != 2 || rec.Participants[0].Name != "Alice" {
		t.Fatalf("participants mismatch: %+v", rec.Participants)
	}
	if list.NextPageToken == nil || *list.NextPageToken != "next" {
		t.Fatalf("NextPageToken mismatch: %+v", list.NextPageToken)
	}
	if list.PrevPageToken != nil {
		t.Fatalf("PrevPageToken should be nil, got %+v", list.PrevPageToken)
	}
}

func TestRecordingListZero(t *testing.T) {
	var list RecordingList
	if list.NextPageToken != nil || list.PrevPageToken != nil {
		t.Fatal("zero RecordingList should have nil tokens")
	}
	if len(list.Recordings) != 0 {
		t.Fatalf("zero RecordingList should have no recordings, got %d", len(list.Recordings))
	}
}
