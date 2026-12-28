package property

import (
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/benpate/rosetta/convert"
	"github.com/benpate/rosetta/deep"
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

// Clone returns a deep copy of this value, which shares no map or slice with the original.
func (value Map) Clone() (Value, error) {

	const location = "hannibal.property.Map.Clone"

	result, err := deep.Clone(value)

	if err != nil {
		return Nil{}, derp.Wrap(err, location, "Unable to copy map")
	}

	// Seeing double
	return result, nil
}

// DeepClone returns a deep copy of this value to deep.Clone, one level below the Counter.
func (value Map) DeepClone(counter deep.Counter) (any, error) {

	// RULE: Clone the underlying map, because deep would call this method again on a Map
	result, err := deep.CloneWith(map[string]any(value), counter.Next())

	// The error is returned as it is, because deep.Clone wraps it once at the top of the walk
	if err != nil {
		return nil, err
	}

	return Map(result), nil
}

// Verify that Map satisfies the deep.Cloner interface.
var _ deep.Cloner = Map{}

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
