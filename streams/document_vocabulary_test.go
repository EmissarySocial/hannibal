package streams

import (
	"testing"

	"github.com/benpate/hannibal/corpus"
	"github.com/benpate/hannibal/vocab"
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
