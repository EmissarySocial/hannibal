package property

import (
	"github.com/benpate/derp"
	"github.com/benpate/rosetta/deep"
)

// Slice is a property Value that wraps a slice of values.
type Slice []any

// IsSlice returns TRUE if this value is a slice.
func (value Slice) IsSlice() bool {
	return true
}

// Slice returns the underlying slice value.
func (value Slice) Slice() []any {
	return []any(value)
}

// Get returns a value of the given property
func (value Slice) Get(name string) Value {
	return value.first().Get(name)
}

// first returns the first item that is not itself a list, looking through nested lists
func (value Slice) first() Value {

	// RULE: A list that contains itself reads as empty, instead of overflowing the stack
	for range maxDepth {

		head := value.Head()
		nested, isList := head.(Slice)

		if !isList {
			return head
		}

		value = nested
	}

	return Nil{}
}

// Set returns the value with the given property set
func (value Slice) Set(name string, newValue any) Value {
	return value.setAt(name, newValue, 0)
}

// setAt sets the property on the first item of a list that is nested depth levels deep
func (value Slice) setAt(name string, newValue any, depth int) Value {

	if len(value) == 0 {
		// Promote into a single-element slice holding a Map with the property.
		// Routing through Nil{}.Set() would discard the value, so build the Map
		// directly -- the same promotion a scalar's Set() performs.
		first := Map{}.Set(name, newValue)
		return Slice([]any{first.Raw()})
	}

	// RULE: A list that contains itself is left as it is, instead of overflowing the stack
	if depth >= maxDepth {
		return value
	}

	head := value.Head()
	var first Value

	if nested, isList := head.(Slice); isList {
		first = nested.setAt(name, newValue, depth+1)
	} else {
		first = head.Set(name, newValue)
	}

	// RULE: An item whose Set breaks the Value contract by returning nil is written as nil
	if first == nil {
		first = Nil{}
	}

	return Slice(append([]any{first.Raw()}, value[1:]...))
}

// Head returns the first value in a slice
func (value Slice) Head() Value {
	if len(value) == 0 {
		return Nil{}
	}

	return NewValue(value[0])
}

// Tail returns all values in a slice except the first
func (value Slice) Tail() Value {
	if len(value) == 0 {
		return Nil{}
	}

	return Slice(value[1:])
}

// Len returns the number of elements in the value
func (value Slice) Len() int {
	return len(value)
}

// IsNil returns true if the value is nil
func (value Slice) IsNil() bool {
	return len(value) == 0
}

// String returns a string representation of the value
func (value Slice) String() string {
	return "" // value.Head().String()
}

// Map returns the value as a map
func (value Slice) Map() map[string]any {
	return value.first().Map()
}

// Raw returns the original wrapped value
func (value Slice) Raw() any {
	return []any(value)
}

// Clone returns a deep copy of this value, which shares no map or slice with the original.
func (value Slice) Clone() (Value, error) {

	const location = "hannibal.property.Slice.Clone"

	result, err := deep.Clone(value)

	if err != nil {
		return Nil{}, derp.Wrap(err, location, "Unable to copy slice")
	}

	// Send in the clones
	return result, nil
}

// DeepClone returns a deep copy of this value to deep.Clone, one level below the Counter.
func (value Slice) DeepClone(counter deep.Counter) (any, error) {

	// RULE: Clone the underlying slice, because deep would call this method again on a Slice
	result, err := deep.CloneWith([]any(value), counter.Next())

	// The error is returned as it is, because deep.Clone wraps it once at the top of the walk
	if err != nil {
		return nil, err
	}

	return Slice(result), nil
}

// Verify that Slice satisfies the deep.Cloner interface.
var _ deep.Cloner = Slice{}
