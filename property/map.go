package property

import (
	"github.com/benpate/hannibal/vocab"
	"github.com/benpate/rosetta/convert"
)

// Map is a property Value that wraps a string-keyed map.
type Map map[string]any

// Get returns a value of the given property
func (value Map) Get(name string) Value {

	if property, ok := value[name]; ok {
		return NewValue(property)
	}

	return Nil{}
}

// Set returns the value with the given property set
func (value Map) Set(name string, newValue any) Value {

	// A nil map cannot be written to, so the property goes into a new one
	if value == nil {
		value = Map{}
	}

	value[name] = newValue
	return value
}

// Head returns the first value in a slice
func (value Map) Head() Value {
	return value
}

// Tail returns all values in a slice except the first
func (value Map) Tail() Value {
	return Nil{}
}

// Len returns the number of elements in the value
func (value Map) Len() int {
	return 1
}

// IsNil returns TRUE if this value is nil (empty).
func (value Map) IsNil() bool {
	return len(value) == 0
}

func (value Map) String() string {
	return convert.String(value[vocab.PropertyID])
}

// Raw returns the underlying Go value.
func (value Map) Raw() any {
	return map[string]any(value)
}

// Clone returns a deep copy of this value. Nested containers are cloned too, so no container in
// the result is shared with the original.
func (value Map) Clone() Value {
	return Map(cloneMap(value))
}

/******************************************
 * IsMapper Interface
 ******************************************/

// IsMap returns TRUE if this value is a map.
func (value Map) IsMap() bool {
	return true
}

// Map returns the value as a map[string]any.
func (value Map) Map() map[string]any {
	return value
}

// MapKeys returns the keys of the underlying map.
func (value Map) MapKeys() []string {
	result := make([]string, 0, len(value))
	for key := range value {
		result = append(result, key)
	}
	return result
}
