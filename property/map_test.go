package property

import (
	"encoding/json"
	"sort"
	"testing"
	"time"

	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/benpate/rosetta/deep"
	"github.com/benpate/rosetta/mapof"
	"github.com/benpate/rosetta/sliceof"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMap exercises the Value contract for a populated Map.
func TestMap(t *testing.T) {

	value := Map{
		vocab.PropertyID:   "https://example.com/1",
		vocab.PropertyName: "Alice",
	}

	assert.True(t, value.IsMap())
	assert.True(t, IsMap(value))
	assert.Equal(t, 1, value.Len()) // a map counts as a single element
	assert.False(t, value.IsNil())

	// Head is the map itself; Tail is Nil.
	assert.Equal(t, value, value.Head())
	assert.Equal(t, Nil{}, value.Tail())

	// Raw round-trips to the underlying map[string]any.
	assert.Equal(t, map[string]any(value), value.Raw())
	assert.Equal(t, map[string]any(value), value.Map())
}

// TestMap_Get confirms Get returns the wrapped value for present keys and Nil for absent.
func TestMap_Get(t *testing.T) {

	value := Map{vocab.PropertyName: "Alice"}

	assert.Equal(t, "Alice", value.Get(vocab.PropertyName).Raw())
	assert.Equal(t, Nil{}, value.Get(vocab.PropertyID))
}

// TestMap_Set confirms Set mutates the map in place and returns it.
func TestMap_Set(t *testing.T) {

	value := Map{}
	result := value.Set(vocab.PropertyName, "Alice")

	assert.Equal(t, "Alice", result.Get(vocab.PropertyName).Raw())
	// Set mutates in place, so the original sees the change too.
	assert.Equal(t, "Alice", value.Get(vocab.PropertyName).Raw())
}

// TestMap_Set_NilMap confirms that Set on a nil map returns a new map that holds the property,
// where writing to the nil map would panic
func TestMap_Set_NilMap(t *testing.T) {

	var value Map

	var result Value
	require.NotPanics(t, func() { result = value.Set(vocab.PropertyName, "Alice") })
	assert.Equal(t, Map{vocab.PropertyName: "Alice"}, result)

	// A nil map that arrives through NewValue, as a Document's value does, is set the same way
	for name, empty := range map[string]any{"map[string]any": map[string]any(nil), "mapof.Any": mapof.Any(nil), "named map": namedMap(nil)} {
		wrapped := NewValue(empty)
		require.NotPanics(t, func() { wrapped = wrapped.Set(vocab.PropertyName, "Alice") }, name)
		assert.Equal(t, Map{vocab.PropertyName: "Alice"}, wrapped, name)
		assert.Equal(t, "Alice", wrapped.Get(vocab.PropertyName).Raw(), name)
	}
}

// TestMap_String confirms String returns the id property rendered as a string.
func TestMap_String(t *testing.T) {

	value := Map{vocab.PropertyID: "https://example.com/1"}
	assert.Equal(t, "https://example.com/1", value.String())

	// A map with no id renders to an empty string.
	assert.Equal(t, "", Map{}.String())
}

// TestMap_IsNil confirms an empty map is nil and a populated one is not.
func TestMap_IsNil(t *testing.T) {
	assert.True(t, Map{}.IsNil())
	assert.False(t, Map{"x": 1}.IsNil())
}

// TestMap_MapKeys confirms MapKeys returns all keys (order-independent).
func TestMap_MapKeys(t *testing.T) {

	value := Map{"b": 2, "a": 1, "c": 3}
	keys := value.MapKeys()

	sort.Strings(keys)
	assert.Equal(t, []string{"a", "b", "c"}, keys)
}

// namedSlice stands in for the Mongo driver's primitive.A: a named slice type that no type
// switch can match, which deep copies by reflection.
type namedSlice []any

// namedMap stands in for the Mongo driver's primitive.M, a named map type.
type namedMap map[string]any

/******************************************
 * Map.Clone
 ******************************************/

// TestMap_Clone confirms a clone is independent of the original: mutating the
// clone must not affect the source.
func TestMap_Clone(t *testing.T) {

	original := Map{"key": "original"}
	clone := requireClone(t, original)

	assert.Equal(t, original.Raw(), clone.Raw())

	// Mutating the clone must NOT affect the original.
	clone.Set("key", "MUTATED")
	assert.Equal(t, "original", original["key"], "Clone() must return an independent copy")
}

// TestMap_CloneIsDeep confirms that no nested container is shared with the original.
func TestMap_CloneIsDeep(t *testing.T) {

	original := Map{
		"scalar": "unchanged",
		"object": map[string]any{
			"nested": "original",
			"deeper": map[string]any{"nested": "original"},
		},
		"array": []any{
			map[string]any{"nested": "original"},
		},
	}

	clone := requireClone(t, original).(Map)

	// Mutate every nested container in the clone
	clone["object"].(map[string]any)["nested"] = "MUTATED"
	clone["object"].(map[string]any)["deeper"].(map[string]any)["nested"] = "MUTATED"
	clone["array"].([]any)[0].(map[string]any)["nested"] = "MUTATED"

	// The original must be untouched at every level
	object := original["object"].(map[string]any)
	assert.Equal(t, "original", object["nested"])
	assert.Equal(t, "original", object["deeper"].(map[string]any)["nested"])
	assert.Equal(t, "original", original["array"].([]any)[0].(map[string]any)["nested"])
	assert.Equal(t, "unchanged", original["scalar"])
}

// TestMap_Clone_KeepsContainerTypes confirms every nested container keeps its own type,
// including named types that deep copies by reflection.
func TestMap_Clone_KeepsContainerTypes(t *testing.T) {

	original := Map{
		"map":           map[string]any{"nested": "original"},
		"slice":         []any{"original"},
		"mapofAny":      mapof.Any{"nested": "original"},
		"sliceofAny":    sliceof.Any{"original"},
		"propertyMap":   Map{"nested": "original"},
		"propertySlice": Slice{"original"},
		"namedMap":      namedMap{"nested": "original"},
		"namedSlice":    namedSlice{"original"},
		"mapString":     map[string]string{"nested": "original"},
		"sliceString":   []string{"original"},
	}

	clone := requireClone(t, original).(Map)

	for key, value := range original {
		assert.IsType(t, value, clone[key], "%s keeps its type", key)
		assert.Equal(t, value, clone[key], "%s keeps its content", key)
	}

	// Each copy is independent of its source
	clone["propertyMap"].(Map)["nested"] = "MUTATED"
	clone["namedSlice"].(namedSlice)[0] = "MUTATED"
	clone["mapString"].(map[string]string)["nested"] = "MUTATED"

	assert.Equal(t, "original", original["propertyMap"].(Map)["nested"])
	assert.Equal(t, "original", original["namedSlice"].(namedSlice)[0])
	assert.Equal(t, "original", original["mapString"].(map[string]string)["nested"])
}

// TestMap_Clone_ByteSlices confirms byte slices and raw JSON are copied, keeping their type
// and sharing no memory with the original.
func TestMap_Clone_ByteSlices(t *testing.T) {

	bytes := []byte("abc")
	raw := json.RawMessage(`{"a":1}`)
	original := Map{"bytes": bytes, "raw": raw}

	clone := requireClone(t, original).(Map)

	require.IsType(t, []byte(nil), clone["bytes"])
	require.IsType(t, json.RawMessage(nil), clone["raw"])

	// Changing the originals must not reach the clone
	bytes[0] = 'Z'
	raw[2] = 'Z'

	assert.Equal(t, []byte("abc"), clone["bytes"])
	assert.Equal(t, json.RawMessage(`{"a":1}`), clone["raw"])

	// Raw JSON still writes out as the object it holds
	encoded, err := json.Marshal(clone)
	require.NoError(t, err)
	assert.JSONEq(t, `{"bytes":"YWJj","raw":{"a":1}}`, string(encoded))
}

// TestMap_Clone_ScalarTypes confirms cloning does not change number types: an int64 must not
// come back as a float64, the way a JSON round trip would leave it.
func TestMap_Clone_ScalarTypes(t *testing.T) {

	now := time.Now()

	original := Map{
		"int64":         int64(1754750000000),
		"int":           42,
		"int32":         int32(7),
		"float32":       float32(1.5),
		"float64":       1.5,
		"bool":          true,
		"string":        "text",
		"time":          now,
		"nil":           nil,
		"propertyNil":   Nil{},
		"propertyInt64": Int64(7),
		"propertyTime":  Time(now),
		"simpleStruct":  struct{ Name string }{Name: "kept"},
	}

	clone := requireClone(t, original).(Map)

	for key, value := range original {
		assert.IsType(t, value, clone[key], "%s keeps its type", key)
		assert.Equal(t, value, clone[key], "%s keeps its value", key)
	}
}

// TestMap_Clone_Refused confirms that a value deep cannot copy is an error, and never a copy
// that still shares it.
func TestMap_Clone_Refused(t *testing.T) {

	type custom struct{ Name string }

	inner := map[string]any{"a": 1}

	refused := map[string]any{
		"pointerToStruct": &custom{Name: "shared"},
		"pointerToMap":    &inner,
		"chan":            make(chan int),
		"func":            TestMap_Clone_Refused,
		"structWithMap":   struct{ Values map[string]any }{Values: inner},
	}

	for name, value := range refused {

		t.Run(name, func(t *testing.T) {

			clone, err := Map{"value": value}.Clone()

			require.Error(t, err)
			assert.True(t, derp.IsInternal(err), "a value of the wrong type is the program's mistake")
			assert.Equal(t, Nil{}, clone)
		})
	}
}

// TestMap_Clone_Cycles confirms a map that contains itself ends in an error, and never a
// stack overflow, whether or not the cycle passes through a pointer.
func TestMap_Clone_Cycles(t *testing.T) {

	t.Run("ThroughPointer", func(t *testing.T) {
		original := Map{}
		original["self"] = &original

		clone, err := original.Clone()
		require.Error(t, err)
		assert.Equal(t, Nil{}, clone)
	})

	t.Run("WithoutPointer", func(t *testing.T) {
		original := Map{}
		original["self"] = map[string]any(original)

		clone, err := original.Clone()
		require.Error(t, err)
		assert.Equal(t, Nil{}, clone)
	})

	t.Run("ThroughSlice", func(t *testing.T) {
		list := []any{nil}
		original := Map{"list": list}
		list[0] = original

		clone, err := original.Clone()
		require.Error(t, err)
		assert.Equal(t, Nil{}, clone)
	})
}

// TestMap_Clone_EmptyAndNil confirms an empty map copies to an empty map, and a nil map, at
// any level, stays nil.
func TestMap_Clone_EmptyAndNil(t *testing.T) {

	assert.Equal(t, Map{}, requireClone(t, Map{}))
	assert.Equal(t, Map(nil), requireClone(t, Map(nil)))

	original := Map{
		"nilMap":   map[string]any(nil),
		"nilSlice": []any(nil),
	}

	clone := requireClone(t, original).(Map)
	assert.Equal(t, map[string]any(nil), clone["nilMap"])
	assert.Equal(t, []any(nil), clone["nilSlice"])
}

// TestMap_Clone_DeeplyNested confirms the copy reaches a depth well past anything a real
// document carries.
func TestMap_Clone_DeeplyNested(t *testing.T) {

	const depth = 2_000

	original := map[string]any{"leaf": "original"}
	for range depth {
		original = map[string]any{"child": original}
	}

	clone := requireClone(t, Map(original)).(Map)

	// Walk to the bottom of the clone and change the leaf
	cursor := map[string]any(clone)
	for range depth {
		cursor = cursor["child"].(map[string]any)
	}
	cursor["leaf"] = "MUTATED"

	// The original's leaf must be untouched
	cursor = original
	for range depth {
		cursor = cursor["child"].(map[string]any)
	}
	assert.Equal(t, "original", cursor["leaf"])
}

// TestMap_Clone_RepeatedReferenceIsSplit confirms that a container appearing twice in one
// document clones to two independent copies.
func TestMap_Clone_RepeatedReferenceIsSplit(t *testing.T) {

	shared := map[string]any{"nested": "original"}
	original := Map{"first": shared, "second": shared}

	clone := requireClone(t, original).(Map)
	clone["first"].(map[string]any)["nested"] = "MUTATED"

	assert.Equal(t, "MUTATED", clone["first"].(map[string]any)["nested"])
	assert.Equal(t, "original", clone["second"].(map[string]any)["nested"], "copies are independent of each other")
	assert.Equal(t, "original", shared["nested"], "and of the source")
}

/******************************************
 * Map.DeepClone, as deep.Clone calls it
 ******************************************/

// TestMap_DeepClone confirms deep.Clone calls Map.DeepClone wherever a Map is held, and that each
// copy keeps the Map type and shares nothing with the original.
func TestMap_DeepClone(t *testing.T) {

	t.Run("TopLevel", func(t *testing.T) {
		original := Map{"nested": map[string]any{"value": "original"}}

		clone, err := deep.Clone(original)
		require.NoError(t, err)

		clone["nested"].(map[string]any)["value"] = "MUTATED"
		assert.Equal(t, "original", original["nested"].(map[string]any)["value"])
	})

	t.Run("InAnySlice", func(t *testing.T) {
		inner := Map{"value": "original"}

		clone, err := deep.Clone([]any{inner})
		require.NoError(t, err)

		copied, isMap := clone[0].(Map)
		require.True(t, isMap, "a Map in a []any must copy to a Map, not %T", clone[0])

		copied["value"] = "MUTATED"
		assert.Equal(t, "original", inner["value"])
	})

	t.Run("InAnyMap", func(t *testing.T) {
		inner := Map{"value": "original"}

		clone, err := deep.Clone(map[string]any{"inner": inner})
		require.NoError(t, err)

		copied, isMap := clone["inner"].(Map)
		require.True(t, isMap, "a Map in a map[string]any must copy to a Map, not %T", clone["inner"])

		copied["value"] = "MUTATED"
		assert.Equal(t, "original", inner["value"])
	})

	t.Run("InTypedSlice", func(t *testing.T) {
		inner := Map{"value": "original"}

		clone, err := deep.Clone([]Map{inner})
		require.NoError(t, err)

		clone[0]["value"] = "MUTATED"
		assert.Equal(t, "original", inner["value"])
	})

	t.Run("ThroughPointer", func(t *testing.T) {
		inner := Map{"value": "original"}

		// A *Map has Map's methods, so deep clones the Map it points to, and returns a Map
		clone, err := deep.Clone([]any{&inner})
		require.NoError(t, err)

		copied, isMap := clone[0].(Map)
		require.True(t, isMap, "a *Map copies to a Map, not %T", clone[0])

		copied["value"] = "MUTATED"
		assert.Equal(t, "original", inner["value"])
	})

	t.Run("NilPointer", func(t *testing.T) {
		clone, err := deep.Clone([]any{(*Map)(nil)})
		require.NoError(t, err)
		assert.Equal(t, (*Map)(nil), clone[0])
	})
}

/******************************************
 * Benchmarks
 ******************************************/

// benchmarkSink keeps each benchmark's result alive, so the compiler cannot remove the work.
var benchmarkSink Value

// BenchmarkMap_Clone copies a typical Create activity, as decoded from JSON.
func BenchmarkMap_Clone(b *testing.B) {

	var document map[string]any

	err := json.Unmarshal([]byte(`{"@context":["https://www.w3.org/ns/activitystreams",{"toot":"http://joinmastodon.org/ns#"}],
	"id":"https://a.social/1","type":"Create","actor":"https://a.social/u/x","published":"2026-12-10T00:00:00Z",
	"to":["https://www.w3.org/ns/activitystreams#Public"],"cc":["https://a.social/u/x/followers"],
	"object":{"id":"https://a.social/n/1","type":"Note","content":"<p>hello</p>","sensitive":false,
	"tag":[{"type":"Mention","href":"https://b.social/u/y","name":"@y"},{"type":"Hashtag","href":"https://a.social/t/z","name":"#z"}],
	"attachment":[{"type":"Document","mediaType":"image/png","url":"https://a.social/m/1.png","width":640,"height":480}],
	"replies":{"type":"Collection","first":{"type":"CollectionPage","items":[]}}}}`), &document)

	require.NoError(b, err)

	b.ReportAllocs()

	for original := Map(document); b.Loop(); {
		benchmarkSink, err = original.Clone()
	}

	require.NoError(b, err)
}
