package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestNewSpace(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{name: "simple", in: "acme", wantErr: false},
		{name: "alphanumeric", in: "globex", wantErr: false},
		{name: "with digits", in: "team42", wantErr: false},
		{name: "single char", in: "a", wantErr: false},
		{name: "digit only", in: "123", wantErr: false},
		{name: "with hyphens", in: "my-space", wantErr: false},
		{name: "interior hyphen", in: "a-b", wantErr: false},
		{name: "max length 63", in: strings.Repeat("a", 63), wantErr: false},
		{name: "empty", in: "", wantErr: true},
		{name: "too long 64", in: strings.Repeat("a", 64), wantErr: true},
		{name: "leading hyphen", in: "-acme", wantErr: true},
		{name: "trailing hyphen", in: "acme-", wantErr: true},
		{name: "only hyphen", in: "-", wantErr: true},
		{name: "uppercase", in: "ACME", wantErr: true},
		{name: "underscore", in: "ac_me", wantErr: true},
		{name: "dot", in: "a.b", wantErr: true},
		{name: "space char", in: "ac me", wantErr: true},
		{name: "slash", in: "a/b", wantErr: true},
		{name: "unicode", in: "acmé", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := NewSpace(tt.in)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("NewSpace(%q) expected error, got none (space=%q)", tt.in, s)
				}
				if !errors.Is(err, ErrInvalidSpace) {
					t.Fatalf("NewSpace(%q) error = %v, want ErrInvalidSpace", tt.in, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewSpace(%q) unexpected error: %v", tt.in, err)
			}
			if s.String() != tt.in {
				t.Fatalf("NewSpace(%q).String() = %q, want %q", tt.in, s.String(), tt.in)
			}
			if !s.Valid() {
				t.Fatalf("NewSpace(%q).Valid() = false, want true", tt.in)
			}
		})
	}
}

func TestSpaceValid(t *testing.T) {
	tests := []struct {
		name string
		in   Space
		want bool
	}{
		{name: "valid simple", in: Space("acme"), want: true},
		{name: "valid hyphen", in: Space("a-b"), want: true},
		{name: "valid max", in: Space(strings.Repeat("b", 63)), want: true},
		{name: "empty", in: Space(""), want: false},
		{name: "too long", in: Space(strings.Repeat("b", 64)), want: false},
		{name: "leading hyphen", in: Space("-x"), want: false},
		{name: "trailing hyphen", in: Space("x-"), want: false},
		{name: "uppercase", in: Space("ACME"), want: false},
		{name: "underscore", in: Space("a_b"), want: false},
		{name: "dot", in: Space("a.b"), want: false},
		{name: "space", in: Space("a b"), want: false},
		{name: "unicode", in: Space("ä"), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.in.Valid(); got != tt.want {
				t.Fatalf("Space(%q).Valid() = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestSpaceString(t *testing.T) {
	if got := Space("acme").String(); got != "acme" {
		t.Fatalf("String() = %q, want %q", got, "acme")
	}
}

func TestSpaceEqual(t *testing.T) {
	if Space("acme") != Space("acme") {
		t.Fatal("two spaces with same subdomain should be equal (value type)")
	}
	if Space("acme") == Space("globex") {
		t.Fatal("different spaces should not be equal")
	}
}
