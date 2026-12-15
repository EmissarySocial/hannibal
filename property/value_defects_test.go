package property

import (
	"encoding/json"
	"math"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestNewValue_EveryIntegerKind verifies that no integer kind is read as nil
func TestNewValue_EveryIntegerKind(t *testing.T) {

	for name, value := range map[string]any{
		"int8": int8(5), "int16": int16(5), "int32": int32(5), "uint8": uint8(5),
		"uint16": uint16(5), "uint32": uint32(5), "uint": uint(5), "uint64": uint64(5),
		"json.Number": json.Number("5"),
	} {
		wrapped := NewValue(value)
		require.False(t, wrapped.IsNil(), name)
		require.True(t, IsInt64(wrapped), name)
		require.Equal(t, int64(5), wrapped.(Int64Getter).Int64(), name)
	}

	// A document read back from a database holds an int32
	document := NewValue(map[string]any{"totalItems": int32(5)})
	require.Equal(t, int64(5), NewValue(document.Get("totalItems").Raw()).(Int64Getter).Int64())

	// The edges
	require.Equal(t, Int64(math.MaxUint32), NewValue(uint32(math.MaxUint32)))
	require.Equal(t, Int64(math.MaxInt64), NewValue(uint64(math.MaxInt64)))
	require.Equal(t, Float(float64(math.MaxUint64)), NewValue(uint64(math.MaxUint64)))
	require.Equal(t, Int(-128), NewValue(int8(-128)))
	require.Equal(t, Float(1.5), NewValue(json.Number("1.5")))
	require.Equal(t, Float(1e30), NewValue(json.Number("1e30")))
	require.Equal(t, Nil{}, NewValue(json.Number("not a number")))
	require.Equal(t, Nil{}, NewValue(json.Number("")))
}

// namedString is a string type with a name of its own
type namedString string

// namedBool is a bool type with a name of its own
type namedBool bool

// namedInt is an int type with a name of its own
type namedInt int

// namedInt32 is an int32 type with a name of its own
type namedInt32 int32

// namedInt64 is an int64 type with a name of its own
type namedInt64 int64

// namedUint64 is a uint64 type with a name of its own
type namedUint64 uint64

// namedFloat is a float64 type with a name of its own
type namedFloat float64

// pointerStringer has a String method that reads through its pointer, as url.URL does
type pointerStringer struct {
	text string
}

// String returns the text, and panics on a nil receiver
func (value *pointerStringer) String() string {
	return value.text
}

// TestNewValue_HandledTypesAreUnchanged pins what NewValue makes of the types it already read
func TestNewValue_HandledTypesAreUnchanged(t *testing.T) {

	moment := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

	check := func(name string, input any, expected Value) {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, expected, NewValue(input))
		})
	}

	check("[]byte", []byte("ab"), Slice{byte('a'), byte('b')})
	check("time.Time", moment, Time(moment))
	check("fmt.Stringer", &url.URL{Scheme: "https", Host: "example.com"}, String("https://example.com"))
	check("pointer Stringer", &pointerStringer{text: "hello"}, String("hello"))
	check("named map", namedMap{"a": "b"}, Map{"a": "b"})
	check("named slice", namedSlice{"a", "b"}, Slice{"a", "b"})
	check("typed map", map[string]string{"a": "b"}, Map{"a": "b"})
	check("typed slice", []string{"a", "b"}, Slice{"a", "b"})
	check("json.Number", json.Number("12"), Int64(12))
	check("named int64 with a String method", 7*time.Nanosecond, String("7ns"))
	check("nil map", map[string]any(nil), Map(nil))
	check("nil slice", []any(nil), Slice(nil))
	check("false", false, Bool(false))
	check("zero", 0, Int(0))
	check("struct", struct{ Name string }{Name: "x"}, Nil{})
	check("func", func() {}, Nil{})
	check("pointer to struct", &struct{ Name string }{Name: "x"}, Nil{})

	// A nil map or slice of a named type stays a Map or a Slice, as a nil built-in one does
	require.IsType(t, Map{}, NewValue(namedMap(nil)))
	require.IsType(t, Slice{}, NewValue(namedSlice(nil)))

	// These two report IsNil, although each has a value
	require.True(t, NewValue(false).IsNil())
	require.True(t, NewValue(0).IsNil())
}

// TestNewValue_TypedNilPointer confirms that a nil pointer reads as Nil, whatever methods its
// type has, and never reaches a method that would dereference it
func TestNewValue_TypedNilPointer(t *testing.T) {

	var nilURL *url.URL
	var nilStringer *pointerStringer
	var nilString *string
	var nilStruct *struct{ Name string }

	for name, value := range map[string]any{
		"*url.URL": nilURL, "pointer Stringer": nilStringer, "*string": nilString, "*struct": nilStruct,
	} {
		require.NotPanics(t, func() { NewValue(value) }, name)
		require.Equal(t, Nil{}, NewValue(value), name)
	}
}

// pointerValue is a Value whose methods are reached through its pointer, so each one panics on nil
type pointerValue struct {
	Nil
}

// TestNewValue_TypedNilValue confirms that a nil pointer to a type that implements Value reads
// as Nil, and is never returned for a caller to call a method on
func TestNewValue_TypedNilValue(t *testing.T) {

	var nilValue *pointerValue

	result := NewValue(nilValue)
	require.Equal(t, Nil{}, result)
	require.NotPanics(t, func() { result.Get("id") })

	// A pointer that is not nil is returned as it is
	live := &pointerValue{}
	require.Same(t, live, NewValue(live))
}

// TestNewValue_NamedScalars confirms that a named string, bool, integer, or float type reads as
// its underlying kind does, alone and behind a pointer
func TestNewValue_NamedScalars(t *testing.T) {

	text := "hello"
	named := namedString("hello")
	number := 7
	flag := true
	fraction := 1.5

	check := func(name string, input any, expected Value) {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, expected, NewValue(input))
		})
	}

	check("named string", namedString("hello"), String("hello"))
	check("named bool", namedBool(true), Bool(true))
	check("named int", namedInt(7), Int(7))
	check("named int32", namedInt32(7), Int(7))
	check("named int64", namedInt64(7), Int64(7))
	check("named uint64", namedUint64(7), Int64(7))
	check("named uint64 past int64", namedUint64(math.MaxUint64), Float(math.MaxUint64))
	check("named float", namedFloat(1.5), Float(1.5))

	check("*string", &text, String("hello"))
	check("*named string", &named, String("hello"))
	check("*int", &number, Int(7))
	check("*bool", &flag, Bool(true))
	check("*float64", &fraction, Float(1.5))

	// A pointer to a pointer is not followed
	pointer := &text
	check("**string", &pointer, Nil{})
}

// TestNewValue_NamedMapWritesThrough confirms that a named map[string]any is wrapped without a
// copy, so a write through a sub-value reaches the map, as it does for a plain map
func TestNewValue_NamedMapWritesThrough(t *testing.T) {

	// A named map is the same map, not a copy
	named := namedMap{"id": "https://example.com/1"}
	result := NewValue(named)
	require.IsType(t, Map{}, result)

	result.Set("name", "changed")
	require.Equal(t, "changed", named["name"], "a named map")

	// A named map inside a plain one is written through a sub-value
	inner := namedMap{"id": "https://example.com/1"}
	NewValue(map[string]any{"object": inner}).Get("object").Set("name", "changed")
	require.Equal(t, "changed", inner["name"], "a named map inside a map")

	// A plain map behaves the same way
	plain := map[string]any{"id": "https://example.com/1"}
	NewValue(map[string]any{"object": plain}).Get("object").Set("name", "changed")
	require.Equal(t, "changed", plain["name"], "a plain map inside a map")

	// A nil named map is still a Map, and can be set
	var empty namedMap
	require.IsType(t, Map{}, NewValue(empty))
	require.Equal(t, "value", NewValue(empty).Set("key", "value").Get("key").Raw())
}
