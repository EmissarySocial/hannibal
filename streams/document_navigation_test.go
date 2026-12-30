package streams

import (
	"sort"
	"testing"

	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/rosetta/convert"
	"github.com/benpate/rosetta/sliceof"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDocument_Get confirms Get descends into map properties and returns a Nil
// document for absent keys.
func TestDocument_Get(t *testing.T) {

	doc := NewDocument(map[string]any{
		vocab.PropertyID:   "https://example.com/1",
		vocab.PropertyName: "Alice",
	})

	assert.Equal(t, "Alice", doc.Get(vocab.PropertyName).String())
	assert.Equal(t, "https://example.com/1", doc.Get(vocab.PropertyID).String())

	// An absent key yields a Nil document, not a panic.
	assert.True(t, doc.Get(vocab.PropertySummary).IsNil())
}

// TestDocument_Get_StringID confirms that asking a bare-string document for its
// id returns the string itself, without trying to load anything remotely.
func TestDocument_Get_StringID(t *testing.T) {

	client := newRecordingClient()
	doc := NewDocument("https://example.com/actor", WithClient(client))
	assert.Equal(t, "https://example.com/actor", doc.Get(vocab.PropertyID).String())

	client.mutex.Lock()
	_, loaded := client.options["https://example.com/actor"]
	client.mutex.Unlock()
	assert.False(t, loaded, "the id is never loaded")
}

// TestDocument_HeadTail confirms Head/Tail/Len semantics across a slice.
func TestDocument_HeadTail(t *testing.T) {

	doc := NewDocument([]any{"first", "second", "third"})

	assert.Equal(t, 3, doc.Len())
	assert.Equal(t, "first", doc.Head().String())

	tail := doc.Tail()
	assert.Equal(t, 2, tail.Len())
	assert.Equal(t, "second", tail.Head().String())

	// IsEmptyTail is true once fewer than two items remain.
	assert.False(t, doc.IsEmptyTail())
	assert.False(t, tail.IsEmptyTail(), "two items remain")
	assert.True(t, tail.Tail().IsEmptyTail(), "one item remains")
	assert.True(t, doc.Head().IsEmptyTail())
}

// TestDocument_HeadTail_Scalar confirms a scalar behaves like a single-element
// list: Head is itself, Tail is empty, Len is 1.
func TestDocument_HeadTail_Scalar(t *testing.T) {

	doc := NewDocument("only")

	assert.Equal(t, 1, doc.Len())
	assert.Equal(t, "only", doc.Head().String())
	assert.True(t, doc.Tail().IsNil())
	assert.True(t, doc.IsEmptyTail())
}

// TestDocument_Slice confirms Slice returns the raw slice and SliceOfDocuments /
// SliceOfString project it into the respective forms.
func TestDocument_Slice(t *testing.T) {

	doc := NewDocument([]any{
		map[string]any{vocab.PropertyID: "https://example.com/1"},
		map[string]any{vocab.PropertyID: "https://example.com/2"},
	})

	assert.Equal(t, sliceof.Any{
		map[string]any{vocab.PropertyID: "https://example.com/1"},
		map[string]any{vocab.PropertyID: "https://example.com/2"},
	}, doc.Slice())

	docs := doc.SliceOfDocuments()
	assert.Len(t, docs, 2)
	assert.Equal(t, "https://example.com/1", docs[0].ID())
	assert.Equal(t, "https://example.com/2", docs[1].ID())

	ids := doc.SliceOfString()
	assert.Equal(t, []string{"https://example.com/1", "https://example.com/2"}, []string(ids))
}

// TestDocument_Map confirms Map renders a document to a map that holds every property
func TestDocument_Map(t *testing.T) {

	doc := NewDocument(map[string]any{
		vocab.AtContext:    "https://www.w3.org/ns/activitystreams",
		vocab.PropertyID:   "https://example.com/1",
		vocab.PropertyTo:   "https://example.com/followers",
		vocab.PropertyName: "Alice",
	})

	full := doc.Map()
	assert.Equal(t, "Alice", full[vocab.PropertyName])
	assert.Contains(t, full, vocab.AtContext)
	assert.Contains(t, full, vocab.PropertyTo)
}

// TestDocument_Map_IsLive confirms that Map returns the Document's own map, so a change to the
// result is a change to the Document
func TestDocument_Map_IsLive(t *testing.T) {

	doc := NewDocument(map[string]any{vocab.PropertyName: "original"})

	doc.Map()[vocab.PropertyName] = "CHANGED"

	require.Equal(t, "CHANGED", doc.Name())
}

// TestDocument_Map_List confirms that a list maps to its first item
func TestDocument_Map_List(t *testing.T) {

	doc := NewDocument([]any{
		map[string]any{vocab.PropertyName: "first"},
		map[string]any{vocab.PropertyName: "second"},
	})

	require.Equal(t, "first", doc.Map()[vocab.PropertyName])
}

// TestDocument_Map_Empty confirms that a document with no value maps to an empty map that
// can be written to
func TestDocument_Map_Empty(t *testing.T) {

	for _, doc := range []Document{NilDocument(), NewDocument(nil), NewDocument(42), {}} {
		result := doc.Map()
		require.NotNil(t, result)
		require.Empty(t, result)
		result["key"] = "value"
	}
}

// TestDocument_Map_String confirms a bare-string document maps to a single id key.
func TestDocument_Map_String(t *testing.T) {

	doc := NewDocument("https://example.com/actor")
	result := doc.Map()
	// A bare string maps to its id; the stored value is a property.String, so
	// compare via convert.String rather than asserting the concrete wrapper type.
	assert.Equal(t, "https://example.com/actor", convert.String(result[vocab.PropertyID]))
}

// TestDocument_MapKeys confirms MapKeys returns all keys of a map document (order-independent).
func TestDocument_MapKeys(t *testing.T) {

	doc := NewDocument(map[string]any{"a": 1, "b": 2, "c": 3})
	keys := doc.MapKeys()

	sort.Strings(keys)
	assert.Equal(t, []string{"a", "b", "c"}, []string(keys))

	// A non-map document has no keys.
	assert.Empty(t, NewDocument("string").MapKeys())
}

// TestDocument_SliceOfString_EmptyElement confirms a slice document containing
// an empty-string element is projected safely, without recursing.
//
// Regression guard: a non-URL string element (here, "") must NOT enter the
// remote Load() path in Get, which previously caused Get -> Load -> ID -> Get to
// recurse infinitely (a fatal stack overflow). An empty/non-URL string has no
// id to load, so SliceOfString simply yields an empty id for that element.
func TestDocument_SliceOfString_EmptyElement(t *testing.T) {

	doc := NewDocument([]any{"", "https://example.com/1"})

	// Must complete without overflowing the stack.
	result := doc.SliceOfString()

	assert.Equal(t, []string{"", "https://example.com/1"}, []string(result))
}

// TestDocument_Get_NonURLString confirms Get on a bare non-URL string never
// attempts a remote Load and never recurses; it returns Nil for any non-id key.
func TestDocument_Get_NonURLString(t *testing.T) {

	doc := NewDocument("not-a-url")

	// The id of a bare string is the string itself.
	assert.Equal(t, "not-a-url", doc.Get(vocab.PropertyID).String())

	// Any other property is absent (and must not trigger a Load / recursion).
	assert.True(t, doc.Get(vocab.PropertyName).IsNil())
}

// TestDocument_Clone confirms a cloned document carries an independent value:
// mutating the clone must not change the original.
func TestDocument_Clone(t *testing.T) {

	original := NewDocument(map[string]any{vocab.PropertyName: "original"})
	clone, err := original.Clone()
	require.NoError(t, err)

	clone.SetProperty(vocab.PropertyName, "MUTATED")

	assert.Equal(t, "original", original.Get(vocab.PropertyName).String())
}

// TestDocument_CloneRefused confirms that a document holding a value deep cannot copy is an
// error, and the copy is a nil Document.
func TestDocument_CloneRefused(t *testing.T) {

	original := NewDocument(map[string]any{"channel": make(chan int)})
	clone, err := original.Clone()

	require.Error(t, err)
	assert.True(t, clone.IsNil())
}
