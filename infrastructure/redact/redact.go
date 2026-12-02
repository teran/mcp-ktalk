// Package redact provides a single reflection-based redaction helper used to
// mask fields annotated `secret:"true"` in tool output and access-log arguments
// (SPEC §7 S02, §6). It uses no heuristics or regular expressions: a field is
// redacted if and only if its struct tag is exactly `secret:"true"`.
package redact

import "reflect"

// redactedMarker is the value substituted for every secret-annotated field.
const redactedMarker = "[REDACTED]"

// Redact returns a deep copy of v in which every field whose struct tag
// includes `secret:"true"` is replaced by the string "[REDACTED]". Structs,
// pointers, maps, slices, arrays and interfaces are walked recursively; all
// other values are copied unchanged. The input value is never mutated.
//
// It is safe to call Redact on nil, on nil pointers/maps/slices, and on values
// that contain reference cycles (a cycle is broken by emitting a zero value).
//
// A `secret:"true"` field of string kind is masked with the literal marker. A
// secret field of any other kind is zeroed in the copy (still masked, so the
// secret value never leaks into logs or output). Unexported struct fields are
// not copied (they are zeroed in the returned value), matching the helper's
// purpose of producing a safe, loggable / returnable representation of
// exported configuration and argument structs.
func Redact(v any) any {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return nil
	}
	return redactValue(rv, make(map[visit]bool)).Interface()
}

// visit identifies a reference value (pointer/map/slice) already being walked,
// used to break reference cycles.
type visit struct {
	ptr uintptr
	typ reflect.Type
}

func redactValue(v reflect.Value, seen map[visit]bool) reflect.Value {
	switch v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice:
		if v.IsNil() {
			return v
		}
		key := visit{ptr: v.Pointer(), typ: v.Type()}
		if seen[key] {
			return reflect.Zero(v.Type())
		}
		seen[key] = true
		defer delete(seen, key)
	}

	switch v.Kind() {
	case reflect.Pointer:
		ptr := reflect.New(v.Type().Elem())
		ptr.Elem().Set(redactValue(v.Elem(), seen))
		return ptr

	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		elem := redactValue(v.Elem(), seen)
		iface := reflect.New(elem.Type()).Elem()
		iface.Set(elem)
		return iface

	case reflect.Struct:
		out := reflect.New(v.Type()).Elem()
		t := v.Type()
		for i := 0; i < v.NumField(); i++ {
			sf := t.Field(i)
			if sf.PkgPath != "" { // unexported field
				continue
			}
			if sf.Tag.Get("secret") == "true" {
				// Mask a string secret with the marker; any unexpected non-string
				// secret field is zeroed (still masked) rather than panicking or
				// leaking.
				if out.Field(i).Kind() == reflect.String {
					out.Field(i).SetString(redactedMarker)
				} else {
					out.Field(i).Set(reflect.Zero(out.Field(i).Type()))
				}
				continue
			}
			out.Field(i).Set(redactValue(v.Field(i), seen))
		}
		return out

	case reflect.Map:
		out := reflect.MakeMapWithSize(v.Type(), v.Len())
		iter := v.MapRange()
		for iter.Next() {
			out.SetMapIndex(redactValue(iter.Key(), seen), redactValue(iter.Value(), seen))
		}
		return out

	case reflect.Slice:
		out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := 0; i < v.Len(); i++ {
			out.Index(i).Set(redactValue(v.Index(i), seen))
		}
		return out

	case reflect.Array:
		out := reflect.New(v.Type()).Elem()
		for i := 0; i < v.Len(); i++ {
			out.Index(i).Set(redactValue(v.Index(i), seen))
		}
		return out

	default:
		return v
	}
}
