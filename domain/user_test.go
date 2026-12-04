package domain

import "testing"

func TestSearchUsersFilterValidate(t *testing.T) {
	tests := []struct {
		name    string
		filter  SearchUsersFilter
		wantErr bool
	}{
		{name: "zero value ok", filter: SearchUsersFilter{}, wantErr: false},
		{name: "valid full", filter: SearchUsersFilter{Query: "alice", Skip: 10, Top: 50}, wantErr: false},
		{name: "skip 0 ok", filter: SearchUsersFilter{Skip: 0}, wantErr: false},
		{name: "skip negative", filter: SearchUsersFilter{Skip: -1}, wantErr: true},
		{name: "top 1 ok", filter: SearchUsersFilter{Top: 1}, wantErr: false},
		{name: "top 1000 ok", filter: SearchUsersFilter{Top: 1000}, wantErr: false},
		{name: "top 0 ok (unset)", filter: SearchUsersFilter{Top: 0}, wantErr: false},
		{name: "top above 1000", filter: SearchUsersFilter{Top: 1001}, wantErr: true},
		{name: "top negative", filter: SearchUsersFilter{Top: -5}, wantErr: true},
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

func TestUserListConstruction(t *testing.T) {
	next := "next"
	list := UserList{
		Users:         []User{{Key: "u1", FirstName: "Alice", Surname: "Smith", Email: "a@x", Post: "Eng", Role: "Manager"}},
		NextPageToken: &next,
	}
	if len(list.Users) != 1 || list.Users[0].Key != "u1" || list.Users[0].Email != "a@x" {
		t.Fatalf("UserList mismatch: %+v", list)
	}
	if list.Users[0].Role != "Manager" {
		t.Fatalf("User.Role = %q, want Manager", list.Users[0].Role)
	}
	if list.NextPageToken == nil || *list.NextPageToken != "next" {
		t.Fatalf("NextPageToken mismatch: %+v", list.NextPageToken)
	}
}
