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

func redactValue(value reflect.Value, seen map[visit]bool) reflect.Value {
	if value.Kind() == reflect.Pointer || value.Kind() == reflect.Map || value.Kind() == reflect.Slice {
		if value.IsNil() {
			return value
		}
		key := visit{ptr: value.Pointer(), typ: value.Type()}
		if seen[key] {
			return reflect.Zero(value.Type())
		}
		seen[key] = true
		defer delete(seen, key)
	}

	switch value.Kind() {
	case reflect.Pointer:
		return redactPointer(value, seen)
	case reflect.Interface:
		return redactInterface(value, seen)
	case reflect.Struct:
		return redactStruct(value, seen)
	case reflect.Map:
		return redactMap(value, seen)
	case reflect.Slice:
		return redactSlice(value, seen)
	case reflect.Array:
		return redactArray(value, seen)
	case reflect.Invalid, reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16,
		reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16,
		reflect.Uint32, reflect.Uint64, reflect.Uintptr, reflect.Float32,
		reflect.Float64, reflect.Complex64, reflect.Complex128, reflect.Chan,
		reflect.Func, reflect.String, reflect.UnsafePointer:
		return value
	}

	return value
}

func redactPointer(value reflect.Value, seen map[visit]bool) reflect.Value {
	ptr := reflect.New(value.Type().Elem())
	ptr.Elem().Set(redactValue(value.Elem(), seen))

	return ptr
}

func redactInterface(value reflect.Value, seen map[visit]bool) reflect.Value {
	if value.IsNil() {
		return value
	}
	elem := redactValue(value.Elem(), seen)
	iface := reflect.New(elem.Type()).Elem()
	iface.Set(elem)

	return iface
}

func redactStruct(value reflect.Value, seen map[visit]bool) reflect.Value {
	out := reflect.New(value.Type()).Elem()
	t := value.Type()
	for fieldIndex := range value.NumField() {
		sf := t.Field(fieldIndex)
		if sf.PkgPath != "" { // unexported field
			continue
		}
		if sf.Tag.Get("secret") == "true" {
			// Mask a string secret with the marker; any unexpected non-string
			// secret field is zeroed (still masked) rather than panicking or
			// leaking.
			if out.Field(fieldIndex).Kind() == reflect.String {
				out.Field(fieldIndex).SetString(redactedMarker)
			} else {
				out.Field(fieldIndex).Set(reflect.Zero(out.Field(fieldIndex).Type()))
			}

			continue
		}
		out.Field(fieldIndex).Set(redactValue(value.Field(fieldIndex), seen))
	}

	return out
}

func redactMap(v reflect.Value, seen map[visit]bool) reflect.Value {
	out := reflect.MakeMapWithSize(v.Type(), v.Len())
	iter := v.MapRange()
	for iter.Next() {
		out.SetMapIndex(redactValue(iter.Key(), seen), redactValue(iter.Value(), seen))
	}

	return out
}

func redactSlice(v reflect.Value, seen map[visit]bool) reflect.Value {
	out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
	for i := range v.Len() {
		out.Index(i).Set(redactValue(v.Index(i), seen))
	}

	return out
}

func redactArray(v reflect.Value, seen map[visit]bool) reflect.Value {
	out := reflect.New(v.Type()).Elem()
	for i := range v.Len() {
		out.Index(i).Set(redactValue(v.Index(i), seen))
	}

	return out
}
