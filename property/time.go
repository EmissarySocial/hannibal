package property

import (
	"time"

	"github.com/EmissarySocial/hannibal/datetime"
	"github.com/benpate/rosetta/deep"
)

// Time is a property Value that wraps a timestamp.
type Time time.Time

// IsTime returns TRUE if this value is a timestamp.
func (value Time) IsTime() bool {
	return true
}

// Time returns the underlying timestamp value.
func (value Time) Time() time.Time {
	return time.Time(value)
}

// Get returns a value of the given property
func (value Time) Get(_ string) Value {
	return Nil{}
}

// Set returns the value with the given property set
func (value Time) Set(propertyName string, propertyValue any) Value {
	return Map{
		propertyName: propertyValue,
	}
}

// Head returns the first value in a slice
func (value Time) Head() Value {
	return value
}

// Tail returns all values in a slice except the first
func (value Time) Tail() Value {
	return Nil{}
}

// Len returns the number of elements in the value
func (value Time) Len() int {
	return 1
}

// IsNil returns TRUE if the value is nil
func (value Time) IsNil() bool {
	return time.Time(value).IsZero()
}

// String returns the string representation of the value
func (value Time) String() string {

	// Timestamps serialize as AS2-conformant date-times, which returns an empty
	// string for a zero time. https://www.w3.org/TR/activitystreams-core/#dates
	return datetime.Format(time.Time(value))
}

// Map returns the value as a map[string]any
func (value Time) Map() map[string]any {
	return make(map[string]any)
}

// Raw returns the raw, original value
func (value Time) Raw() any {
	return time.Time(value)
}

// Clone returns a copy of this value, which holds nothing that can be shared.
func (value Time) Clone() (Value, error) {
	return value, nil
}

// DeepClone returns this value to deep.Clone, which would otherwise refuse the pointer inside it.
func (value Time) DeepClone(_ deep.Counter) (any, error) {

	// A timestamp cannot be changed in place, so the location it points to is safe to share
	return value, nil
}

// Verify that Time satisfies the deep.Cloner interface.
var _ deep.Cloner = Time{}
