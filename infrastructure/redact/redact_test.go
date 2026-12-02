package redact

import (
	"reflect"
	"testing"
)

type inner struct {
	Public  string
	Private string `secret:"true"`
}

type outer struct {
	Name   string
	Secret string `secret:"true"`
	Nested inner
}

func TestRedactSecretFieldMasked(t *testing.T) {
	in := outer{Name: "alice", Secret: "supersecret", Nested: inner{Public: "p", Private: "pp"}}
	got, ok := Redact(in).(outer)
	if !ok {
		t.Fatalf("Redact returned %T, want outer", Redact(in))
	}
	if got.Secret != "[REDACTED]" {
		t.Fatalf("secret field = %q, want [REDACTED]", got.Secret)
	}
	if got.Name != "alice" {
		t.Fatalf("non-secret field = %q, want alice", got.Name)
	}
}

func TestRedactNestedStruct(t *testing.T) {
	in := outer{Nested: inner{Public: "keep", Private: "dropme"}}
	got, ok := Redact(in).(outer)
	if !ok {
		t.Fatalf("Redact returned %T, want outer", Redact(in))
	}
	if got.Nested.Private != "[REDACTED]" {
		t.Fatalf("nested secret = %q, want [REDACTED]", got.Nested.Private)
	}
	if got.Nested.Public != "keep" {
		t.Fatalf("nested public = %q, want keep", got.Nested.Public)
	}
}

func TestRedactPointer(t *testing.T) {
	orig := outer{Name: "x", Secret: "s"}
	in := &orig
	got, ok := Redact(in).(*outer)
	if !ok {
		t.Fatalf("Redact returned %T, want *outer", Redact(in))
	}
	if got.Secret != "[REDACTED]" {
		t.Fatalf("pointer secret = %q, want [REDACTED]", got.Secret)
	}
	if got.Name != "x" {
		t.Fatalf("pointer name = %q, want x", got.Name)
	}
	// original untouched
	if orig.Secret != "s" {
		t.Fatalf("input mutated: %q", orig.Secret)
	}
}

func TestRedactNilPointer(t *testing.T) {
	var p *outer
	got, ok := Redact(p).(*outer)
	if !ok || got != nil {
		t.Fatalf("Redact(nil ptr) = %#v (ok=%v), want typed nil *outer", got, ok)
	}
}

func TestRedactMap(t *testing.T) {
	input := map[string]inner{
		"a": {Public: "p1", Private: "s1"},
		"b": {Public: "p2", Private: "s2"},
	}
	got, ok := Redact(input).(map[string]inner)
	if !ok {
		t.Fatalf("Redact returned %T, want map[string]inner", Redact(input))
	}
	for _, v := range got {
		if v.Private != "[REDACTED]" {
			t.Fatalf("map value secret = %q, want [REDACTED]", v.Private)
		}
		if v.Public == "" {
			t.Fatalf("map value public lost")
		}
	}
}

func TestRedactSlice(t *testing.T) {
	in := []inner{{Public: "p", Private: "s"}}
	got, ok := Redact(in).([]inner)
	if !ok {
		t.Fatalf("Redact returned %T, want []inner", Redact(in))
	}
	if len(got) != 1 {
		t.Fatalf("slice length = %d, want 1", len(got))
	}
	if got[0].Private != "[REDACTED]" {
		t.Fatalf("slice secret = %q, want [REDACTED]", got[0].Private)
	}
}

func TestRedactArray(t *testing.T) {
	in := [2]inner{{Public: "p", Private: "s"}, {Public: "q", Private: "t"}}
	got, ok := Redact(in).([2]inner)
	if !ok {
		t.Fatalf("Redact returned %T, want [2]inner", Redact(in))
	}
	if got[1].Private != "[REDACTED]" {
		t.Fatalf("array secret = %q, want [REDACTED]", got[1].Private)
	}
}

func TestRedactNil(t *testing.T) {
	if got := Redact(nil); got != nil {
		t.Fatalf("Redact(nil) = %#v, want nil", got)
	}
}

func TestRedactNilSlice(t *testing.T) {
	var in []inner
	got, ok := Redact(in).([]inner)
	if !ok || got != nil {
		t.Fatalf("Redact(nil slice) = %#v (ok=%v), want typed nil []inner", got, ok)
	}
}

func TestRedactInterface(t *testing.T) {
	var v any = outer{Name: "n", Secret: "s"}
	got, ok := Redact(v).(outer)
	if !ok {
		t.Fatalf("Redact returned %T, want outer", Redact(v))
	}
	if got.Secret != "[REDACTED]" {
		t.Fatalf("interface secret = %q, want [REDACTED]", got.Secret)
	}
}

func TestRedactCycle(t *testing.T) {
	type node struct {
		Val    string
		Secret string `secret:"true"`
		Next   *node
	}
	a := &node{Val: "a", Secret: "sa"}
	b := &node{Val: "b", Secret: "sb", Next: a}
	a.Next = b // cycle a<->b
	got, ok := Redact(a).(*node)
	if !ok {
		t.Fatalf("Redact returned %T, want *node", Redact(a))
	}
	if got.Secret != "[REDACTED]" {
		t.Fatalf("cycle secret = %q, want [REDACTED]", got.Secret)
	}
	if got.Next.Secret != "[REDACTED]" {
		t.Fatalf("cycle next secret = %q, want [REDACTED]", got.Next.Secret)
	}
	// must terminate (would hang otherwise); the back-reference is broken to nil
	if got.Next.Next != nil {
		t.Fatal("cycle should be broken with a nil back-reference")
	}
}

func TestRedactBasicKindsUnchanged(t *testing.T) {
	if got := Redact(42); got != 42 {
		t.Fatalf("Redact(42) = %#v, want 42", got)
	}
	if got := Redact("hello"); got != "hello" {
		t.Fatalf("Redact(hello) = %#v, want hello", got)
	}
}

func TestRedactUnexportedFieldZeroed(t *testing.T) {
	type withUnexp struct {
		Exported   string
		unexported string
		Secret     string `secret:"true"`
	}
	in := withUnexp{Exported: "e", unexported: "u", Secret: "s"}
	got, ok := Redact(in).(withUnexp)
	if !ok {
		t.Fatalf("Redact returned %T, want withUnexp", Redact(in))
	}
	if got.Exported != "e" {
		t.Fatalf("exported = %q, want e", got.Exported)
	}
	if got.Secret != "[REDACTED]" {
		t.Fatalf("secret = %q, want [REDACTED]", got.Secret)
	}
	if !reflect.ValueOf(got).FieldByName("unexported").IsZero() {
		t.Fatal("unexported field should be zeroed in the redacted copy")
	}
}

func TestRedactNilInterfaceField(t *testing.T) {
	type s struct {
		V any
	}
	in := s{V: nil}
	got, ok := Redact(in).(s)
	if !ok {
		t.Fatalf("Redact returned %T, want s", Redact(in))
	}
	if got.V != nil {
		t.Fatalf("nil interface field = %#v, want nil", got.V)
	}
}

func TestRedactInterfaceField(t *testing.T) {
	type s struct {
		V any
	}
	in := s{V: inner{Public: "p", Private: "secret"}}
	got, ok := Redact(in).(s)
	if !ok {
		t.Fatalf("Redact returned %T, want s", Redact(in))
	}
	nested, ok := got.V.(inner)
	if !ok {
		t.Fatalf("interface field type = %T, want inner", got.V)
	}
	if nested.Private != "[REDACTED]" {
		t.Fatalf("interface field secret = %q, want [REDACTED]", nested.Private)
	}
	if nested.Public != "p" {
		t.Fatalf("interface field public = %q, want p", nested.Public)
	}
}

func TestRedactNonStringSecretField(t *testing.T) {
	type m struct {
		Secrets map[string]string `secret:"true"`
		N       int               `secret:"true"`
	}
	in := m{Secrets: map[string]string{"a": "s1"}, N: 42}
	got, ok := Redact(in).(m)
	if !ok {
		t.Fatalf("Redact returned %T, want m", Redact(in))
	}
	// non-string secret fields are zeroed (masked) — the secret value never leaks
	if got.Secrets != nil {
		t.Fatalf("secret map field leaked: %#v", got.Secrets)
	}
	if got.N != 0 {
		t.Fatalf("secret int field leaked: %d", got.N)
	}
}
