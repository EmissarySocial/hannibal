package property

import (
	"encoding/json"
	"math"
	"reflect"
	"time"

	"github.com/benpate/rosetta/convert"
	"github.com/benpate/rosetta/mapof"
	"github.com/benpate/rosetta/sliceof"
)

// Value is a wrapper for any kind of value that might be used in a streams.Document
type Value interface {

	// Get returns a value of the given property
	Get(string) Value

	// Set returns the value with the given property set
	Set(string, any) Value

	// Head returns the first value in a slices, or the value itself if it is not a slice
	Head() Value

	// Tail returns all values in a slice except the first
	Tail() Value

	// Len returns the number of elements in the value
	Len() int

	// IsNil returns TRUE if the value is empty
	IsNil() bool

	// Map returns the map representation of this value
	Map() map[string]any

	// Raw returns the raw, unwrapped value being stored
	Raw() any

	// Clone returns a deep copy of a value, or an error if it holds something that cannot be copied
	Clone() (Value, error)
}

// NewValue wraps an arbitrary Go value in the matching property.Value implementation.
func NewValue(value any) Value {

	// NILCHECK: If value is nil, then exit here.
	if value == nil {
		return Nil{}
	}

	switch typed := value.(type) {

	// We already have a value, so return it
	case Value:

		// RULE: A nil pointer is Nil, even when its type implements Value
		if reflected := reflect.ValueOf(typed); (reflected.Kind() == reflect.Pointer) && reflected.IsNil() {
			return Nil{}
		}

		return typed

	// Raw values
	case bool:
		return Bool(typed)

	case float32:
		return Float(typed)

	case float64:
		return Float(typed)

	case int:
		return Int(typed)

	case int64:
		return Int64(typed)

	// The narrower and unsigned kinds never come from JSON, but a database driver returns them
	case int8:
		return Int(typed)

	case int16:
		return Int(typed)

	case int32:
		return Int(typed)

	case uint8:
		return Int(typed)

	case uint16:
		return Int(typed)

	case uint32:
		return Int64(typed)

	case uint:
		return unsignedValue(uint64(typed))

	case uint64:
		return unsignedValue(typed)

	case json.Number:
		return numberValue(typed)

	case map[string]any:
		return Map(typed)

	case mapof.Any:
		return Map(typed)

	case []any:
		return Slice(typed)

	case sliceof.Any:
		return Slice(typed)

	case string:
		return String(typed)

	case time.Time:
		return Time(typed)
	}

	// RULE: A nil pointer is nil, whatever its type. A method called on one may panic.
	reflected := reflect.ValueOf(value)

	if (reflected.Kind() == reflect.Pointer) && reflected.IsNil() {
		return Nil{}
	}

	switch typed := value.(type) {

	// Conversion Interfaces
	case BoolGetter:
		return Bool(typed.Bool())

	case FloatGetter:
		return Float(typed.Float())

	case IntGetter:
		return Int(typed.Int())

	case Int64Getter:
		return Int64(typed.Int64())

	case MapGetter:
		return Map(typed.Map())

	case SliceGetter:
		return Slice(typed.Slice())

	case StringGetter:
		return String(typed.String())

	case TimeGetter:
		return Time(typed.Time())
	}

	// More checks for wayward values (like primitive.A)

	// RULE: A named map[string]any (like primitive.M) is converted, not copied, so writes reach it
	if reflected.Type().ConvertibleTo(reflect.TypeFor[map[string]any]()) {
		if converted, ok := reflected.Convert(reflect.TypeFor[map[string]any]()).Interface().(map[string]any); ok {
			return Map(converted)
		}
	}

	if convert.IsMap(value) {
		return Map(convert.MapOfAny(value))
	}

	if convert.IsSlice(value) {
		return Slice(convert.SliceOfAny(value))
	}

	// A pointer is read as the value it points to, one level deep
	if reflected.Kind() == reflect.Pointer {
		reflected = reflected.Elem()
	}

	return kindValue(reflected)
}

/******************************************
 * Introspection Functions
 ******************************************/

// IsBool returns TRUE if the value represents a bool
func IsBool(value any) bool {
	if is, ok := value.(IsBooler); ok {
		return is.IsBool()
	}
	return false
}

// IsFloat returns TRUE if the value represents a floating-point number.
func IsFloat(value any) bool {
	if is, ok := value.(IsFloater); ok {
		return is.IsFloat()
	}
	return false
}

// IsInt returns TRUE if the value represents an int
func IsInt(value any) bool {
	if is, ok := value.(IsInter); ok {
		return is.IsInt()
	}
	return false
}

// IsInt64 returns TRUE if the value represents an int64
func IsInt64(value any) bool {
	if is, ok := value.(IsInt64er); ok {
		return is.IsInt64()
	}
	return false
}

// IsMap returns TRUE if the value represents a map
func IsMap(value any) bool {
	if is, ok := value.(IsMapper); ok {
		return is.IsMap()
	}
	return false
}

// IsSlice returns TRUE if the value represents a slice
func IsSlice(value any) bool {
	if is, ok := value.(IsSlicer); ok {
		return is.IsSlice()
	}
	return false
}

// IsString returns TRUE if the value represents a string
func IsString(value any) bool {
	if is, ok := value.(IsStringer); ok {
		return is.IsString()
	}
	return false
}

// IsTime returns TRUE if the value represents a time.Time
func IsTime(value any) bool {
	if is, ok := value.(IsTimeer); ok {
		return is.IsTime()
	}
	return false
}

// unsignedValue returns an unsigned integer as an Int64, or as a Float when it is too large for one
func unsignedValue(value uint64) Value {

	if value > math.MaxInt64 {
		return Float(value)
	}

	return Int64(value) // #nosec G115 -- the value was just checked against MaxInt64
}

// numberValue returns a number that a JSON decoder kept as text: an Int64 when it is a whole
// number that fits in one, a Float when it is any other number, and Nil when it is not a number
func numberValue(value json.Number) Value {

	if whole, err := value.Int64(); err == nil {
		return Int64(whole)
	}

	if fraction, err := value.Float64(); err == nil {
		return Float(fraction)
	}

	return Nil{}
}

// kindValue returns a value whose type is a named string, bool, integer, or float as its
// underlying kind reads, and Nil for every other kind
func kindValue(value reflect.Value) Value {

	switch value.Kind() {

	case reflect.String:
		return String(value.String())

	case reflect.Bool:
		return Bool(value.Bool())

	case reflect.Float32, reflect.Float64:
		return Float(value.Float())

	case reflect.Int64:
		return Int64(value.Int())

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32:
		return Int(value.Int())

	case reflect.Uint8, reflect.Uint16:
		return Int(value.Uint()) // #nosec G115 -- a uint16 always fits in an int

	case reflect.Uint, reflect.Uint32, reflect.Uint64:
		return unsignedValue(value.Uint())
	}

	return Nil{}
}
