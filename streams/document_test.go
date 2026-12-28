package streams

import (
	"testing"

	"time"

	"github.com/EmissarySocial/hannibal/property"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/rosetta/mapof"
	"github.com/stretchr/testify/require"
)

// TestDocument confirms that ID reads the "id" of a document built from a map[string]any.
func TestDocument(t *testing.T) {

	d := NewDocument(map[string]any{
		"id": "https://example.com",
	})

	require.Equal(t, "https://example.com", d.ID())
}

// TestDocumentMapOfAny confirms that a document built from a mapof.Any is a map, and that ID reads its "id".
func TestDocumentMapOfAny(t *testing.T) {

	d := NewDocument(mapof.Any{
		"id": "https://example.com",
	})

	require.True(t, d.IsMap())
	require.Equal(t, "https://example.com", d.ID())
}

// TestDocument_IsSameOrigin confirms that a document's id matches a URL only on the same scheme, host,
// and port, and that an id with no origin matches nothing.
func TestDocument_IsSameOrigin(t *testing.T) {

	const actor = "https://example.com/users/alice"

	test := func(id any, url string, expected bool) {
		document := NewDocument(map[string]any{vocab.PropertyID: id})
		require.Equal(t, expected, document.IsSameOrigin(url), "id %v, url %q", id, url)
	}

	test("https://example.com/notes/1", actor, true)
	test("https://EXAMPLE.com:443/notes/1", actor, true)
	test("https://example.com/notes/1#fragment", actor, true)
	test("http://example.com/notes/1", actor, false)
	test("https://example.com:8443/notes/1", actor, false)
	test("https://sub.example.com/notes/1", actor, false)
	test("https://example.com.evil.com/notes/1", actor, false)
	test("https://evil.com/notes/1", actor, false)
	test("urn:uuid:550e8400-e29b-41d4-a716-446655440000", actor, false)
	test("550e8400-e29b-41d4-a716-446655440000", actor, false)
	test("", actor, false)
	test(nil, actor, false)
	test("https://example.com/notes/1", "", false)
	test("", "", false)
}

// TestDocument_IsSameOrigin_BareLink confirms that a document holding only a URL compares that URL.
func TestDocument_IsSameOrigin_BareLink(t *testing.T) {
	require.True(t, NewDocument("https://example.com/notes/1").IsSameOrigin("https://example.com/users/alice"))
	require.False(t, NewDocument("https://evil.com/notes/1").IsSameOrigin("https://example.com/users/alice"))
}

// TestDocument_IsSameOrigin_IgnoresOriginProperty confirms that the ActivityStreams "origin" property
// plays no part in the comparison.
func TestDocument_IsSameOrigin_IgnoresOriginProperty(t *testing.T) {

	document := NewDocument(map[string]any{
		vocab.PropertyID:     "https://evil.com/activities/1",
		vocab.PropertyOrigin: "https://example.com/collections/1",
	})

	require.False(t, document.IsSameOrigin("https://example.com/users/alice"))
}

// TestDocument_Get_ListOfOneURL confirms that a list that begins with a URL is loaded as the
// bare URL is, once
func TestDocument_Get_ListOfOneURL(t *testing.T) {

	// As a bare string
	client := &countingClient{}
	document := NewDocument(map[string]any{vocab.PropertyAttributedTo: "https://example.com/users/alice"}, WithClient(client))

	require.Equal(t, vocab.ObjectTypeNote, document.AttributedTo().Type())
	require.Equal(t, 1, client.loads)

	// As a list of one
	client = &countingClient{}
	document = NewDocument(map[string]any{vocab.PropertyAttributedTo: []any{"https://example.com/users/alice"}}, WithClient(client))

	require.Equal(t, vocab.ObjectTypeNote, document.AttributedTo().Type())
	require.Equal(t, 1, client.loads)

	// As a list of several, where a getter reads the first item
	client = &countingClient{}
	document = NewDocument(map[string]any{vocab.PropertyAttributedTo: bareURLs(3)}, WithClient(client))

	require.Equal(t, "https://example.com/item/0", document.AttributedTo().Get(vocab.PropertyID).ID())
	require.Zero(t, client.loads)
	require.Equal(t, vocab.ObjectTypeNote, document.AttributedTo().Type())
	require.Equal(t, 1, client.loads)
}

// TestDocument_Get_ListWithoutClient confirms that a list of URLs reads as empty when nothing can load it
func TestDocument_Get_ListWithoutClient(t *testing.T) {

	document := NewDocument(map[string]any{vocab.PropertyAttributedTo: []any{"https://example.com/users/alice"}})

	require.Equal(t, vocab.Unknown, document.AttributedTo().Type())
	require.Equal(t, "https://example.com/users/alice", document.AttributedTo().ID())
	require.True(t, document.AttributedTo().Get(vocab.PropertyName).IsNil())
}

// TestDocument_LoadLink_List confirms that LoadLink loads a list that begins with a URL, and
// returns a list that begins with an object as it is
func TestDocument_LoadLink_List(t *testing.T) {

	client := &countingClient{}
	document := NewDocument(map[string]any{vocab.PropertyActor: []any{"https://example.com/users/alice"}}, WithClient(client))

	actor := document.Actor()

	require.True(t, actor.IsMap())
	require.Equal(t, vocab.ObjectTypeNote, actor.Type())
	require.Equal(t, "https://example.com/users/alice", actor.ID())
	require.Equal(t, 1, client.loads)

	// A list of objects has nothing to load
	client = &countingClient{}
	document = NewDocument(map[string]any{
		vocab.PropertyActor: []any{map[string]any{vocab.PropertyID: "https://example.com/users/bob", vocab.PropertyType: vocab.ActorTypePerson}},
	}, WithClient(client))

	require.Equal(t, vocab.ActorTypePerson, document.Actor().Type())
	require.Zero(t, client.loads)
}

// TestNewDocument_Document confirms that a Document, an Image, or an InteractionPolicy given
// as a value is read as the value inside it
func TestNewDocument_Document(t *testing.T) {

	inner := NewDocument(map[string]any{vocab.PropertyID: "https://example.com/1", vocab.PropertyType: vocab.ObjectTypeNote})
	outer := NewDocument(inner)

	require.False(t, outer.IsBool())
	require.True(t, outer.IsMap())
	require.Equal(t, "https://example.com/1", outer.ID())

	// A string Document stays a string
	require.True(t, NewDocument(NewDocument("https://example.com/2")).IsString())

	// A nil Document stays nil
	require.True(t, NewDocument(NilDocument()).IsNil())
	require.True(t, NewDocument(Document{}).IsNil())

	image := NewImage(map[string]any{vocab.PropertyURL: "https://example.com/image.png"})
	require.Equal(t, "https://example.com/image.png", NewImage(NewDocument(image)).Href())

	policy := NewInteractionPolicy(map[string]any{vocab.PropertyID: "https://example.com/policy"})
	require.Equal(t, "https://example.com/policy", NewDocument(policy).ID())
}

// rogueValue is a property.Value that breaks the interface's unwritten rules: Get, Set, Head,
// and Tail return nil, and Raw returns the value itself
type rogueValue struct {
	property.Nil
}

// Get returns nil, which no property.Value should
func (rogueValue) Get(string) property.Value {
	return nil
}

// Set returns nil, which no property.Value should
func (rogueValue) Set(string, any) property.Value {
	return nil
}

// Head returns nil, which no property.Value should
func (rogueValue) Head() property.Value {
	return nil
}

// Tail returns nil, which no property.Value should
func (rogueValue) Tail() property.Value {
	return nil
}

// Raw returns the value itself, so a caller that unwraps it never reaches a plain Go value
func (value rogueValue) Raw() any {
	return value
}

// pointerValue is a property.Value whose methods are reached through its pointer, so each one panics on nil
type pointerValue struct {
	property.Nil
}

// TestDocument_Client_ZeroValue confirms that a Document made without NewDocument has a Client
// that loads nothing, and never a nil one
func TestDocument_Client_ZeroValue(t *testing.T) {

	var document Document

	client := document.Client()
	require.NotNil(t, client)

	_, err := client.Load("https://example.com/1")
	require.Error(t, err)
}

// TestDocument_NilPointer confirms that the pointer methods of a nil Document do nothing
func TestDocument_NilPointer(t *testing.T) {

	var document *Document

	require.NotPanics(t, func() { document.SetValue(property.String("x")) })
	require.NotPanics(t, func() { document.WithOptions(WithNoStore()) })
	require.NotNil(t, document.Client())
}

// TestDocument_WithOptions_NilOption confirms that a nil option is skipped
func TestDocument_WithOptions_NilOption(t *testing.T) {

	var document Document

	require.NotPanics(t, func() { document.WithOptions(nil, WithNoStore()) })
	require.True(t, document.Metadata.NoStore)

	result := NilDocument().AddOptions(nil, WithNoStore())
	require.True(t, result.Metadata.NoStore)

	require.NotPanics(t, func() { NewDocument("x", nil) })
}

// TestDocument_RogueValue confirms that a property.Value whose methods return nil reads as empty
func TestDocument_RogueValue(t *testing.T) {

	document := NewDocument(rogueValue{})

	require.True(t, document.Get(vocab.PropertyID).IsNil())
	require.Equal(t, "", document.ID())
	require.False(t, document.Bool())
	require.Equal(t, 0, document.Int())
	require.Equal(t, float64(0), document.Float())
	require.Equal(t, "", document.UnsafeString())
	require.Equal(t, time.Time{}, document.Time())
	require.True(t, document.Head().IsNil())
	require.True(t, document.Tail().IsNil())
	require.NotNil(t, document.Map())
}

// TestDocument_TypedNilValue confirms that a nil pointer to a type that implements
// property.Value reads as an empty Document, and none of its methods is called
func TestDocument_TypedNilValue(t *testing.T) {

	var value *pointerValue

	document := NewDocument(value)
	require.True(t, document.IsNil())
	require.Equal(t, "", document.ID())

	document = NilDocument()
	document.SetValue(value)
	require.True(t, document.IsNil())
	require.Equal(t, "", document.ID())
}

// TestDocument_Get_SelfContainingList confirms that a list which holds itself reads as empty
func TestDocument_Get_SelfContainingList(t *testing.T) {

	list := make([]any, 1)
	list[0] = list

	document := NewDocument(list)
	require.Equal(t, "", document.ID())
	require.True(t, document.Get(vocab.PropertyName).IsNil())
}
