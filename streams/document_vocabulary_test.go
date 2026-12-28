package streams

import (
	"testing"

	"github.com/EmissarySocial/hannibal/corpus"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/rosetta/mapof"
	"github.com/benpate/rosetta/sliceof"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDocument_ID confirms ID prefers "id", falls back to "@id", and returns an
// empty string when neither is present.
func TestDocument_ID(t *testing.T) {

	assert.Equal(t, "https://example.com/1",
		NewDocument(map[string]any{vocab.PropertyID: "https://example.com/1"}).ID())

	// A bare string is treated as its own id.
	assert.Equal(t, "https://example.com/2", NewDocument("https://example.com/2").ID())

	// A document with no id returns the empty string.
	assert.Equal(t, "", NewDocument(map[string]any{vocab.PropertyName: "x"}).ID())

	// Falls back to the JSON-LD "@id" alternate, which "id" wins over.
	assert.Equal(t, "https://example.com/3",
		NewDocument(map[string]any{vocab.PropertyID_Alternate: "https://example.com/3"}).ID())
	assert.Equal(t, "https://example.com/4",
		NewDocument(map[string]any{vocab.PropertyID: "https://example.com/4", vocab.PropertyID_Alternate: "https://example.com/5"}).ID())
}

// TestDocument_Type confirms Type prefers "type", falls back to "@type", and
// returns Unknown when neither is present.
func TestDocument_Type(t *testing.T) {

	assert.Equal(t, vocab.ActivityTypeCreate,
		NewDocument(map[string]any{vocab.PropertyType: vocab.ActivityTypeCreate}).Type())

	// Falls back to the JSON-LD "@type" alternate.
	assert.Equal(t, vocab.ActorTypePerson,
		NewDocument(map[string]any{vocab.PropertyType_Alternate: vocab.ActorTypePerson}).Type())

	// Neither present -> Unknown.
	assert.Equal(t, vocab.Unknown, NewDocument(map[string]any{}).Type())
}

// TestDocument_Types confirms Types returns every declared type, handling both
// single-value and slice forms, and Unknown when absent.
func TestDocument_Types(t *testing.T) {

	// Single value.
	assert.Equal(t, sliceof.String{vocab.ObjectTypeNote},
		NewDocument(map[string]any{vocab.PropertyType: vocab.ObjectTypeNote}).Types())

	// Multiple values.
	assert.Equal(t, sliceof.String{vocab.ObjectTypeNote, "Hashtag"},
		NewDocument(map[string]any{
			vocab.PropertyType: []any{vocab.ObjectTypeNote, "Hashtag"},
		}).Types())

	// Absent -> [Unknown].
	assert.Equal(t, sliceof.String{vocab.Unknown}, NewDocument(map[string]any{}).Types())
}

// TestDocument_ScalarAccessors sweeps the simple property accessors against one
// fully-populated document, confirming each reads its mapped property.
func TestDocument_ScalarAccessors(t *testing.T) {

	doc := NewDocument(map[string]any{
		vocab.PropertyName:      "Alice",
		vocab.PropertyContent:   "Hello world",
		vocab.PropertySummary:   "A summary",
		vocab.PropertyMediaType: "text/html",
		vocab.PropertyHref:      "https://example.com/href",
		vocab.PropertyURL:       "https://example.com/url",
		vocab.PropertyHeight:    100,
		vocab.PropertyWidth:     200,
		vocab.PropertyLatitude:  45.5,
		vocab.PropertyLongitude: -122.6,
	})

	assert.Equal(t, "Alice", doc.Name())
	assert.Equal(t, "Hello world", doc.Content())
	assert.Equal(t, "A summary", doc.Summary())
	assert.Equal(t, "text/html", doc.MediaType())
	assert.Equal(t, "https://example.com/href", doc.Href())
	assert.Equal(t, "https://example.com/url", doc.URL())
	assert.Equal(t, 100, doc.Height())
	assert.Equal(t, 200, doc.Width())
	assert.Equal(t, 45.5, doc.Latitude())
	assert.Equal(t, -122.6, doc.Longitude())
}

// TestDocument_URLOrID confirms URLOrID prefers the url, then falls back to id.
func TestDocument_URLOrID(t *testing.T) {

	withURL := NewDocument(map[string]any{
		vocab.PropertyID:  "https://example.com/id",
		vocab.PropertyURL: "https://example.com/url",
	})
	assert.Equal(t, "https://example.com/url", withURL.URLOrID())

	// No url -> falls back to id.
	idOnly := NewDocument(map[string]any{vocab.PropertyID: "https://example.com/id"})
	assert.Equal(t, "https://example.com/id", idOnly.URLOrID())
}

// TestDocument_DocumentAccessors confirms the Document-returning accessors
// descend into the matching sub-property.
func TestDocument_DocumentAccessors(t *testing.T) {

	doc := NewDocument(map[string]any{
		vocab.PropertyObject: map[string]any{vocab.PropertyID: "https://example.com/object"},
		vocab.PropertyTag:    map[string]any{vocab.PropertyName: "#tag"},
	})

	assert.Equal(t, "https://example.com/object", doc.Object().ID())
	assert.Equal(t, "#tag", doc.Tag().Name())

	// An absent sub-property returns a Nil document.
	assert.True(t, doc.Result().IsNil())
}

// TestDocument_URL_Links covers each shape a url can take: a string, a Link, and a list of
// either, where the text/html Link is the profile page
func TestDocument_URL_Links(t *testing.T) {

	html := map[string]any{vocab.PropertyType: "Link", vocab.PropertyMediaType: "text/html", vocab.PropertyHref: "https://example.com/@alice"}
	rss := map[string]any{vocab.PropertyType: "Link", vocab.PropertyMediaType: "application/rss+xml", vocab.PropertyHref: "https://example.com/@alice/feed"}
	audio := map[string]any{vocab.PropertyType: "Link", vocab.PropertyMediaType: "audio/mpeg", vocab.PropertyHref: "https://example.com/song.mp3"}

	url := func(value any) string {
		return NewDocument(map[string]any{vocab.PropertyURL: value}).URL()
	}

	// FUNKWHALE task 1.2: a Person that lists an RSS Link, the way PeerTube and Funkwhale
	// channels do, used to read as ""
	assert.Equal(t, "https://example.com/@alice", url([]any{rss, html}), "the text/html Link wins")
	assert.Equal(t, "https://example.com/@alice", url([]any{html, rss}))
	assert.Equal(t, "https://example.com/song.mp3", url(audio), "a single Link")
	assert.Equal(t, "https://example.com/song.mp3", url([]any{audio, rss}), "with no text/html Link, the first Link")
	assert.Equal(t, "https://example.com/@alice", url([]any{"https://example.com/a", html}), "the text/html Link wins over a string")
	assert.Equal(t, "https://example.com/a", url([]any{"https://example.com/a", "https://example.com/b"}))
	assert.Equal(t, "https://example.com/a", url("https://example.com/a"))
	assert.Empty(t, url([]any{}))
	assert.Empty(t, NewDocument(map[string]any{}).URL())
}

// TestDocument_Types_Sanitized confirms that Types removes HTML from each type, as Type does
func TestDocument_Types_Sanitized(t *testing.T) {

	doc := NewDocument(map[string]any{
		vocab.PropertyType: []any{"<script>alert(1)</script>Note", "Article", "<b>Page</b>"},
	})

	assert.Equal(t, "Note", doc.Type())
	assert.Equal(t, sliceof.String{"Note", "Article", "Page"}, doc.Types())

	// The JSON-LD spelling is read the same way
	doc = NewDocument(map[string]any{vocab.PropertyType_Alternate: "<i>Note</i>"})

	assert.Equal(t, "Note", doc.Type())
	assert.Equal(t, sliceof.String{"Note"}, doc.Types())

	// A document with no type keeps its answer
	assert.Equal(t, sliceof.String{vocab.Unknown}, NewDocument(map[string]any{}).Types())
}

// TestPropertyBlurHash_Corpus confirms that vocab.PropertyBlurHash is the name Mastodon writes,
// by reading an attachment from the corpus
func TestPropertyBlurHash_Corpus(t *testing.T) {

	examples, err := corpus.Fediverse(corpus.World{Actor: "https://example.com/users/alice", Followers: "https://example.com/users/alice/followers"})
	require.NoError(t, err)

	for _, example := range examples {

		if example.Name != "mastodon-create-note-media" {
			continue
		}

		value, err := example.Document()
		require.NoError(t, err)

		attachment := NewDocument(value).Object().Attachment().Head()

		require.Equal(t, "image/jpeg", attachment.MediaType())
		require.Equal(t, "UBL_:rOpGG-oBUNG,qRj2so|=eE1w^n4S5NH", attachment.Get(vocab.PropertyBlurHash).UnsafeString())
		return
	}

	require.Fail(t, "The corpus has no mastodon-create-note-media example")
}

// TestDocument_IsType confirms that IsType finds a type anywhere in the list, under either
// spelling of the property, and that NotType is its opposite
func TestDocument_IsType(t *testing.T) {

	tests := []struct {
		name     string
		value    any
		typeName string
		expected bool
	}{
		{name: "single type", value: map[string]any{"type": "Collection"}, typeName: "Collection", expected: true},
		{name: "another type", value: map[string]any{"type": "Collection"}, typeName: "Note", expected: false},
		{name: "first of a list", value: map[string]any{"type": []any{"Collection", "Note"}}, typeName: "Collection", expected: true},
		{name: "last of a list", value: map[string]any{"type": []any{"Note", "Collection"}}, typeName: "Collection", expected: true},
		{name: "absent from a list", value: map[string]any{"type": []any{"Note", "Article"}}, typeName: "Collection", expected: false},
		{name: "JSON-LD spelling", value: map[string]any{"@type": "Collection"}, typeName: "Collection", expected: true},
		{name: "case is significant", value: map[string]any{"type": "collection"}, typeName: "Collection", expected: false},
		{name: "part of a name", value: map[string]any{"type": "CollectionPage"}, typeName: "Collection", expected: false},
		{name: "HTML is removed first", value: map[string]any{"type": "<b>Collection</b>"}, typeName: "Collection", expected: true},
		{name: "no type", value: map[string]any{"id": "https://example.com/1"}, typeName: "Collection", expected: false},
		{name: "no type is Unknown", value: map[string]any{"id": "https://example.com/1"}, typeName: vocab.Unknown, expected: true},
		{name: "empty list", value: map[string]any{"type": []any{}}, typeName: "Collection", expected: false},
		{name: "nil document", value: nil, typeName: "Collection", expected: false},
		{name: "bare URL with no client", value: "https://example.com/1", typeName: "Collection", expected: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			document := NewDocument(test.value)
			require.Equal(t, test.expected, document.IsType(test.typeName))
			require.Equal(t, !test.expected, document.NotType(test.typeName))
		})
	}
}

// TestCollection_UnmarshalMap_Type confirms which types a Collection accepts
func TestCollection_UnmarshalMap_Type(t *testing.T) {

	accepted := []any{"Collection", []any{"Collection"}, []any{"Note", "Collection"}}

	for _, value := range accepted {
		var collection Collection
		require.NoError(t, collection.UnmarshalMap(mapof.Any{"type": value, "id": "https://example.com/c"}), value)
		require.Equal(t, vocab.CoreTypeCollection, collection.Type)
		require.Equal(t, "https://example.com/c", collection.ID)
	}

	refused := []any{"OrderedCollection", "CollectionPage", "", nil, []any{}, []any{"Note"}}

	for _, value := range refused {
		var collection Collection
		require.Error(t, collection.UnmarshalMap(mapof.Any{"type": value}), value)
	}

	// The JSON-LD spelling is read too, and a missing type is refused
	var collection Collection
	require.NoError(t, collection.UnmarshalMap(mapof.Any{"@type": "Collection"}))
	require.Error(t, collection.UnmarshalMap(mapof.Any{"id": "https://example.com/c"}))
}

// TestCollections_UnmarshalMap_Type confirms that each collection type accepts its own type
// anywhere in the list, under either spelling, and refuses every other type
func TestCollections_UnmarshalMap_Type(t *testing.T) {

	tests := []struct {
		typeName  string
		unmarshal func(mapof.Any) error
	}{
		{vocab.CoreTypeCollection, func(data mapof.Any) error { return new(Collection).UnmarshalMap(data) }},
		{vocab.CoreTypeCollectionPage, func(data mapof.Any) error { return new(CollectionPage).UnmarshalMap(data) }},
		{vocab.CoreTypeOrderedCollection, func(data mapof.Any) error { return new(OrderedCollection).UnmarshalMap(data) }},
		{vocab.CoreTypeOrderedCollectionPage, func(data mapof.Any) error { return new(OrderedCollectionPage).UnmarshalMap(data) }},
	}

	for _, test := range tests {
		t.Run(test.typeName, func(t *testing.T) {

			// Accepted: the type alone, in a list, after another type, and as "@type"
			require.NoError(t, test.unmarshal(mapof.Any{"type": test.typeName}))
			require.NoError(t, test.unmarshal(mapof.Any{"type": []any{test.typeName}}))
			require.NoError(t, test.unmarshal(mapof.Any{"type": []any{"Note", test.typeName}}))
			require.NoError(t, test.unmarshal(mapof.Any{"@type": test.typeName}))

			// Refused: another type, no type, and an empty list
			require.Error(t, test.unmarshal(mapof.Any{"type": "Note"}))
			require.Error(t, test.unmarshal(mapof.Any{"type": test.typeName + "X"}))
			require.Error(t, test.unmarshal(mapof.Any{"type": []any{}}))
			require.Error(t, test.unmarshal(mapof.Any{"id": "https://example.com/c"}))

			// Each of the other three collection types is refused
			for _, other := range tests {
				if other.typeName != test.typeName {
					require.Error(t, test.unmarshal(mapof.Any{"type": other.typeName}), other.typeName)
				}
			}
		})
	}
}

// TestDocument_Context confirms that a context is read as an address: by its id when it is an
// object, and as it was written, without decoding an entity
func TestDocument_Context(t *testing.T) {

	const contextURL = "https://example.com/contexts/1"

	test := func(name string, value any, expected string) {
		t.Run(name, func(t *testing.T) {
			client := &countingClient{}
			document := NewDocument(map[string]any{vocab.PropertyContext: value}, WithClient(client))

			require.Equal(t, expected, document.Context())
			require.Zero(t, client.loads)
		})
	}

	test("a URL", contextURL, contextURL)
	test("a list of one URL", []any{contextURL}, contextURL)
	test("an object", map[string]any{vocab.PropertyID: contextURL, vocab.PropertyType: "Collection"}, contextURL)
	test("an object's @id", map[string]any{"@id": contextURL}, contextURL)
	test("an entity is not decoded", "https://example.com/contexts?a=1&amp;b=2", "https://example.com/contexts?a=1&amp;b=2")
	test("markup is not removed", "<b>tag:example.com,2026:1</b>", "<b>tag:example.com,2026:1</b>")
	test("an object with no id", map[string]any{vocab.PropertyType: "Collection"}, "")
	test("missing", nil, "")
}
