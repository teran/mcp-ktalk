package domain

import "fmt"

// User is a directory user returned by ktalk_search_users (SPEC §4.2). It is
// structural, closed-domain content (openWorldHint: false); free-text fields are
// ANSI-sanitized in infrastructure mapping (S09).
type User struct {
	Key       string `json:"key"`
	FirstName string `json:"firstname"`
	Surname   string `json:"surname"`
	Email     string `json:"email"`
	Post      string `json:"post"`
	Role      string `json:"role"`
}

// UserList is the paginated result of ktalk_search_users. A nil token means no
// further page in that direction (SPEC §4.2).
type UserList struct {
	Users         []User  `json:"users"`
	NextPageToken *string `json:"next_page_token"`
}

// SearchUsersFilter carries the optional filters and pagination for
// ktalk_search_users (SPEC §4.2). Zero values mean "not set"; the concrete
// defaults are applied in application/infra when building the upstream request.
type SearchUsersFilter struct {
	Query string // free text on user identity
	Skip  int32  // offset, >= 0 (0 => unset/default)
	Top   int32  // page size, 1..MaxTop (0 => unset/default)
}

// Validate checks the filter's value-object invariants (SPEC §4.2): skip must
// be non-negative and top, when set, must be in 1..MaxTop.
func (f SearchUsersFilter) Validate() error {
	if f.Skip < 0 {
		return fmt.Errorf("skip must be >= 0, got %d", f.Skip)
	}
	if f.Top != 0 && (f.Top < MinTop || f.Top > MaxTop) {
		return fmt.Errorf("top must be in [%d,%d], got %d", MinTop, MaxTop, f.Top)
	}

	return nil
}
