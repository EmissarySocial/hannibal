package property

import (
	"testing"

	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/benpate/rosetta/deep"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSlice exercises the Value contract for a populated Slice.
func TestSlice(t *testing.T) {

	value := Slice{"first", "second", "third"}

	assert.True(t, value.IsSlice())
	assert.Equal(t, []any{"first", "second", "third"}, value.Slice())
	assert.True(t, IsSlice(value))

	// Head is the first element (wrapped); Tail is everything after it.
	assert.Equal(t, String("first"), value.Head())
	assert.Equal(t, Slice{"second", "third"}, value.Tail())

	assert.Equal(t, 3, value.Len())
	assert.False(t, value.IsNil())
	assert.Equal(t, []any{"first", "second", "third"}, value.Raw())

	// String is intentionally empty for slices.
	assert.Equal(t, "", value.String())
}

// TestSlice_Map confirms Map delegates to the head element's Map representation.
func TestSlice_Map(t *testing.T) {

	value := Slice{
		map[string]any{vocab.PropertyName: "Alice"},
		map[string]any{vocab.PropertyName: "Bob"},
	}

	assert.Equal(t, map[string]any{vocab.PropertyName: "Alice"}, value.Map())
}

// TestSlice_Empty confirms an empty slice degrades gracefully to Nil for
// Head/Tail and reports itself as nil.
func TestSlice_Empty(t *testing.T) {

	value := Slice{}

	assert.Equal(t, Nil{}, value.Head())
	assert.Equal(t, Nil{}, value.Tail())
	assert.Equal(t, 0, value.Len())
	assert.True(t, value.IsNil())
}

// TestSlice_Get confirms Get reads a property from the first element of the slice.
func TestSlice_Get(t *testing.T) {

	value := Slice{
		map[string]any{vocab.PropertyName: "Alice"},
		map[string]any{vocab.PropertyName: "Bob"},
	}

	// Get delegates to the head element.
	assert.Equal(t, "Alice", value.Get(vocab.PropertyName).Raw())
}

// TestSlice_Set confirms Set writes a property onto the first element, leaving
// the tail untouched.
func TestSlice_Set(t *testing.T) {

	value := Slice{
		map[string]any{vocab.PropertyName: "Alice"},
		map[string]any{vocab.PropertyName: "Bob"},
	}

	result := value.Set(vocab.PropertyName, "Changed")

	assert.Equal(t, "Changed", result.Get(vocab.PropertyName).Raw())
	assert.Equal(t, 2, result.Len())
	assert.Equal(t, "Bob", result.Tail().Get(vocab.PropertyName).Raw())
}

// TestSlice_SetEmpty confirms setting a property on an empty slice produces a
// one-element slice carrying that property.
func TestSlice_SetEmpty(t *testing.T) {

	value := Slice{}
	result := value.Set(vocab.PropertyName, "Alice")

	assert.Equal(t, 1, result.Len())
	assert.Equal(t, "Alice", result.Get(vocab.PropertyName).Raw())
}

// TestSlice_Clone confirms a clone is independent of the original: mutating the
// clone's backing array must not affect the source.
func TestSlice_Clone(t *testing.T) {

	original := Slice{"a", "b", "c"}
	clone := requireClone(t, original)

	// The clone starts out equal to the original.
	assert.Equal(t, original.Raw(), clone.Raw())

	// Mutating the clone's backing array must NOT affect the original.
	clone.Raw().([]any)[0] = "MUTATED"
	assert.Equal(t, "a", original[0], "Clone() must return an independent copy")
}

// TestSlice_CloneIsDeep confirms that no nested container is shared with the original.
func TestSlice_CloneIsDeep(t *testing.T) {

	original := Slice{
		"scalar",
		map[string]any{"nested": "original"},
		[]any{map[string]any{"nested": "original"}},
	}

	clone := requireClone(t, original).(Slice)

	clone[1].(map[string]any)["nested"] = "MUTATED"
	clone[2].([]any)[0].(map[string]any)["nested"] = "MUTATED"

	assert.Equal(t, "original", original[1].(map[string]any)["nested"])
	assert.Equal(t, "original", original[2].([]any)[0].(map[string]any)["nested"])
	assert.Equal(t, "scalar", original[0])
}

// TestSlice_Clone_EmptyAndNil confirms an empty slice copies to an empty slice, and a nil
// slice stays nil.
func TestSlice_Clone_EmptyAndNil(t *testing.T) {
	assert.Equal(t, Slice{}, requireClone(t, Slice{}))
	assert.Equal(t, Slice(nil), requireClone(t, Slice(nil)))
}

// TestSlice_Clone_Refused confirms that a value deep cannot copy is an error, including a
// slice that contains itself.
func TestSlice_Clone_Refused(t *testing.T) {

	t.Run("Pointer", func(t *testing.T) {
		clone, err := Slice{&struct{ Name string }{}}.Clone()
		require.Error(t, err)
		assert.True(t, derp.IsInternal(err))
		assert.Equal(t, Nil{}, clone)
	})

	t.Run("Cycle", func(t *testing.T) {
		original := Slice{nil}
		original[0] = original

		clone, err := original.Clone()
		require.Error(t, err)
		assert.Equal(t, Nil{}, clone)
	})
}

// TestSlice_DeepClone confirms deep.Clone calls Slice.DeepClone wherever a Slice is held, and that
// each copy keeps the Slice type and shares nothing with the original.
func TestSlice_DeepClone(t *testing.T) {

	t.Run("TopLevel", func(t *testing.T) {
		original := Slice{map[string]any{"value": "original"}}

		clone, err := deep.Clone(original)
		require.NoError(t, err)

		clone[0].(map[string]any)["value"] = "MUTATED"
		assert.Equal(t, "original", original[0].(map[string]any)["value"])
	})

	t.Run("InAnySlice", func(t *testing.T) {
		inner := Slice{"original"}

		clone, err := deep.Clone([]any{inner})
		require.NoError(t, err)

		copied, isSlice := clone[0].(Slice)
		require.True(t, isSlice, "a Slice in a []any must copy to a Slice, not %T", clone[0])

		copied[0] = "MUTATED"
		assert.Equal(t, "original", inner[0])
	})

	t.Run("InAnyMap", func(t *testing.T) {
		inner := Slice{"original"}

		clone, err := deep.Clone(map[string]any{"inner": inner})
		require.NoError(t, err)

		copied, isSlice := clone["inner"].(Slice)
		require.True(t, isSlice, "a Slice in a map[string]any must copy to a Slice, not %T", clone["inner"])

		copied[0] = "MUTATED"
		assert.Equal(t, "original", inner[0])
	})

	t.Run("InTypedSlice", func(t *testing.T) {
		inner := Slice{"original"}

		clone, err := deep.Clone([]Slice{inner})
		require.NoError(t, err)

		clone[0][0] = "MUTATED"
		assert.Equal(t, "original", inner[0])
	})
}

// selfContainingSlice returns a Slice whose only item is the Slice itself
func selfContainingSlice() Slice {
	result := make([]any, 1)
	result[0] = result
	return Slice(result)
}

// TestSlice_SelfContaining confirms that a list which holds itself reads and writes as empty,
// instead of recursing until the stack overflows
func TestSlice_SelfContaining(t *testing.T) {

	t.Run("Get", func(t *testing.T) {
		require.Equal(t, Nil{}, selfContainingSlice().Get(vocab.PropertyID))
	})

	t.Run("Map", func(t *testing.T) {
		require.Empty(t, selfContainingSlice().Map())
	})

	t.Run("Set", func(t *testing.T) {
		value := selfContainingSlice()
		result := value.Set(vocab.PropertyID, "https://example.com")
		require.IsType(t, Slice{}, result)
		require.Len(t, result.(Slice), 1)
	})
}

// TestSlice_DeeplyNested confirms that a list nested many levels inside other lists still
// reads, writes, and maps through to its first object
func TestSlice_DeeplyNested(t *testing.T) {

	var value any = map[string]any{vocab.PropertyID: "https://example.com"}

	for range 1000 {
		value = []any{value}
	}

	slice := value.([]any)
	require.Equal(t, String("https://example.com"), Slice(slice).Get(vocab.PropertyID))
	require.Equal(t, "https://example.com", Slice(slice).Map()[vocab.PropertyID])

	updated := Slice(slice).Set(vocab.PropertyName, "Alice")
	require.Equal(t, String("Alice"), updated.Get(vocab.PropertyName))
}

// nilSetter is a Value whose Set breaks the Value contract by returning nil
type nilSetter struct {
	Nil
}

// Set returns nil, which no Value should
func (value nilSetter) Set(string, any) Value {
	return nil
}

// TestSlice_Set_ItemReturnsNil confirms that an item whose Set returns nil is written as nil,
// and is never dereferenced
func TestSlice_Set_ItemReturnsNil(t *testing.T) {

	value := Slice{nilSetter{}, "second"}

	require.NotPanics(t, func() { value.Set(vocab.PropertyID, "x") })
	require.Equal(t, Slice{nil, "second"}, value.Set(vocab.PropertyID, "x"))
}

// BenchmarkSlice_Get reads a property through a list of one object, and through a list nested in a list.
func BenchmarkSlice_Get(b *testing.B) {

	flat := Slice{map[string]any{vocab.PropertyID: "https://example.com/1"}}
	nested := Slice{[]any{map[string]any{vocab.PropertyID: "https://example.com/1"}}}

	b.Run("flat", func(b *testing.B) {
		for b.Loop() {
			benchmarkSink = flat.Get(vocab.PropertyID)
		}
	})

	b.Run("nested", func(b *testing.B) {
		for b.Loop() {
			benchmarkSink = nested.Get(vocab.PropertyID)
		}
	})
}
