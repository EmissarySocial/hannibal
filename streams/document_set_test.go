package streams

import (
	"encoding/json"
	"testing"

	"github.com/benpate/rosetta/mapof"
	"github.com/benpate/rosetta/sliceof"
	"github.com/stretchr/testify/require"
)

// TestSetProperty confirms that SetProperty writes a value into a map-backed document.
func TestSetProperty(t *testing.T) {
	document := NewDocument(mapof.NewAny())
	document.SetProperty("test-property", "test-value")
	require.Equal(t, "test-value", document.Get("test-property").Value())
}

// TestSetID confirms that SetID reports success and that ID reads the new value back.
func TestSetID(t *testing.T) {
	document := NewDocument(mapof.NewAny())
	success := document.SetID("test-id")
	require.True(t, success)
	require.Equal(t, "test-id", document.ID())
}

// TestSetID_Nested confirms that SetID on a document and on its embedded object each write through
// to the shared value.
func TestSetID_Nested(t *testing.T) {

	value := mapof.Any{
		"id": "original-id",
		"object": mapof.Any{
			"id": "original-id",
		},
	}
	document := NewDocument(value)
	success := document.SetID("new-id")

	// The setters need a variable to write to, because a string becomes an object when it is set
	object := document.Object()
	object.SetID("new-id")
	require.True(t, success)
	require.Equal(t, "new-id", document.ID())
	require.Equal(t, "new-id", document.Object().ID())
}

// TestSetProperty_Document confirms that a Document given as a value is stored as the value
// inside it, and reads back as the same object
func TestSetProperty_Document(t *testing.T) {

	inner := NewDocument(map[string]any{"id": "https://example.com/1", "type": "Note"})
	outer := NewDocument(map[string]any{"type": "Create"})

	outer.SetProperty("object", inner)

	require.True(t, outer.Object().IsMap())
	require.False(t, outer.Object().IsBool())
	require.Equal(t, "https://example.com/1", outer.Object().ID())
	require.Equal(t, "Note", outer.Object().Type())

	result, err := json.Marshal(outer)

	require.NoError(t, err)
	require.JSONEq(t, `{"type":"Create","object":{"id":"https://example.com/1","type":"Note"}}`, string(result))
}

// TestSetProperty_Image confirms that an Image given as a value is stored as the value inside it
func TestSetProperty_Image(t *testing.T) {

	document := NewDocument(mapof.NewAny())
	document.SetProperty("icon", NewImage(map[string]any{"url": "https://example.com/icon.png"}))

	require.Equal(t, "https://example.com/icon.png", document.Icon().Href())

	result, err := json.Marshal(document)

	require.NoError(t, err)
	require.JSONEq(t, `{"icon":{"url":"https://example.com/icon.png"}}`, string(result))
}

// TestSetProperty_InteractionPolicy confirms that an InteractionPolicy given as a value is
// stored as the map inside it
func TestSetProperty_InteractionPolicy(t *testing.T) {

	policy := NewInteractionPolicy(map[string]any{"id": "https://example.com/policy"})

	document := NewDocument(mapof.NewAny())
	document.SetProperty("interactionPolicy", policy)

	require.True(t, document.Get("interactionPolicy").IsMap())
	require.Equal(t, "https://example.com/policy", document.Get("interactionPolicy").ID())
}

// TestAppend_Document confirms that a Document appended to a property is stored as the value inside it
func TestAppend_Document(t *testing.T) {

	document := NewDocument(map[string]any{"tag": []any{map[string]any{"id": "https://example.com/1"}}})

	require.True(t, document.Append("tag", NewDocument(map[string]any{"id": "https://example.com/2"})))
	require.True(t, document.Append("tag", NewDocument("https://example.com/3")))

	expected := sliceof.String{"https://example.com/1", "https://example.com/2", "https://example.com/3"}
	require.Equal(t, expected, document.Get("tag").IDs())
}

// TestSetString_NoValues confirms that setting a property to no values removes it, and never
// writes a null
func TestSetString_NoValues(t *testing.T) {

	// A property that has a value is removed
	document := NewDocument(map[string]any{"id": "https://example.com/1", "to": "https://example.com/a"})

	require.False(t, document.SetTo())
	require.True(t, document.To().IsNil())

	result, err := json.Marshal(document)

	require.NoError(t, err)
	require.JSONEq(t, `{"id":"https://example.com/1"}`, string(result))

	// A property that is missing stays missing
	require.False(t, document.SetString("cc"))
	require.Equal(t, sliceof.String{"id"}, document.MapKeys())

	// A document that is a bare URL stays one
	document = NewDocument("https://example.com/1")

	require.False(t, document.SetBCC())
	require.True(t, document.IsString())

	// One value is a string, and several are a list
	require.True(t, document.SetTo("https://example.com/a"))
	require.True(t, document.To().IsString())
	require.True(t, document.SetTo("https://example.com/a", "https://example.com/b"))
	require.Equal(t, sliceof.String{"https://example.com/a", "https://example.com/b"}, document.To().IDs())
}

// TestDocument_Setters_NilPointer confirms that every setter on a nil Document writes nothing,
// and reports that it wrote nothing
func TestDocument_Setters_NilPointer(t *testing.T) {

	var document *Document

	require.NotPanics(t, func() { document.SetProperty("name", "Alice") })
	require.NotPanics(t, func() { document.RemoveProperty("name") })
	require.False(t, document.SetString("name", "Alice"))
	require.False(t, document.SetString("name"))
	require.False(t, document.Append("to", "https://example.com"))
	require.False(t, document.AppendString("to", "https://example.com"))
	require.False(t, document.SetID("https://example.com"))
	require.False(t, document.SetTo("https://example.com"))
	require.False(t, document.AppendCC("https://example.com"))
}
