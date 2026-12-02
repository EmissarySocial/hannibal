package streams

import (
	"encoding/json"
	"testing"

	"github.com/benpate/rosetta/mapof"
	"github.com/benpate/rosetta/sliceof"
	"github.com/stretchr/testify/require"
)

// namedList stands in for a named slice type that a database driver returns, such as primitive.A
type namedList []any

// TestUnmarshalItems confirms each shape that an items value can take
func TestUnmarshalItems(t *testing.T) {

	check := func(name string, input any, expected []any) {
		t.Run(name, func(t *testing.T) {
			result, ok := UnmarshalItems(input)
			require.True(t, ok)
			require.Equal(t, expected, result)
		})
	}

	object := map[string]any{"id": "https://example.com/1"}

	check("list", []any{"https://example.com/1", object}, []any{"https://example.com/1", object})
	check("empty list", []any{}, []any{})
	check("sliceof.Any", sliceof.Any{"https://example.com/1"}, []any{"https://example.com/1"})
	check("named list", namedList{"https://example.com/1", object}, []any{"https://example.com/1", object})
	check("list of strings", []string{"https://example.com/1"}, []any{"https://example.com/1"})
	check("one URL", "https://example.com/1", []any{"https://example.com/1"})
	check("one object", object, []any{object})
	check("one mapof.Any", mapof.Any{"id": "https://example.com/1"}, []any{mapof.Any{"id": "https://example.com/1"}})

	t.Run("nil", func(t *testing.T) {
		result, ok := UnmarshalItems(nil)
		require.False(t, ok)
		require.Nil(t, result)
	})
}

// TestCollections_SingleItem confirms that every collection type reads one item that is
// written without a list around it
func TestCollections_SingleItem(t *testing.T) {

	var collection Collection
	require.NoError(t, json.Unmarshal([]byte(`{"type":"Collection","items":{"id":"https://example.com/1"}}`), &collection))
	require.Equal(t, []any{map[string]any{"id": "https://example.com/1"}}, collection.Items)

	var page CollectionPage
	require.NoError(t, json.Unmarshal([]byte(`{"type":"CollectionPage","items":"https://example.com/1"}`), &page))
	require.Equal(t, []any{"https://example.com/1"}, page.Items)

	var ordered OrderedCollection
	require.NoError(t, json.Unmarshal([]byte(`{"type":"OrderedCollection","orderedItems":"https://example.com/1"}`), &ordered))
	require.Equal(t, []any{"https://example.com/1"}, ordered.OrderedItems)

	var orderedPage OrderedCollectionPage
	require.NoError(t, json.Unmarshal([]byte(`{"type":"OrderedCollectionPage","items":{"id":"https://example.com/1"}}`), &orderedPage))
	require.Equal(t, []any{map[string]any{"id": "https://example.com/1"}}, orderedPage.OrderedItems)

	// A collection read back from a database holds named map and slice types
	require.NoError(t, ordered.UnmarshalMap(mapof.Any{"type": "OrderedCollection", "orderedItems": namedList{"https://example.com/2"}}))
	require.Equal(t, []any{"https://example.com/2"}, ordered.OrderedItems)
}

// TestCollections_FirstAsObject confirms that every collection type reads a first page that
// is embedded as an object by its id, and still reads one written as a URL
func TestCollections_FirstAsObject(t *testing.T) {

	embedded := `"first":{"type":"CollectionPage","id":"https://example.com/page/1","items":[]}`
	bare := `"first":"https://example.com/page/1"`

	for _, first := range []string{embedded, bare} {

		var collection Collection
		require.NoError(t, json.Unmarshal([]byte(`{"type":"Collection",`+first+`}`), &collection))
		require.Equal(t, "https://example.com/page/1", collection.First, first)

		var page CollectionPage
		require.NoError(t, json.Unmarshal([]byte(`{"type":"CollectionPage",`+first+`}`), &page))
		require.Equal(t, "https://example.com/page/1", page.First, first)

		var ordered OrderedCollection
		require.NoError(t, json.Unmarshal([]byte(`{"type":"OrderedCollection",`+first+`}`), &ordered))
		require.Equal(t, "https://example.com/page/1", ordered.First, first)

		var orderedPage OrderedCollectionPage
		require.NoError(t, json.Unmarshal([]byte(`{"type":"OrderedCollectionPage",`+first+`}`), &orderedPage))
		require.Equal(t, "https://example.com/page/1", orderedPage.First, first)
	}

	// A collection with no first page reads as empty
	var collection Collection
	require.NoError(t, json.Unmarshal([]byte(`{"type":"Collection"}`), &collection))
	require.Empty(t, collection.First)
}

// TestCollections_LinksAsObjects confirms that every link in a collection is read by its id,
// whether the other server wrote a URL or embedded the page
func TestCollections_LinksAsObjects(t *testing.T) {

	link := func(name string) string {
		return `"` + name + `":{"type":"CollectionPage","id":"https://example.com/` + name + `"}`
	}

	// Links that every collection type carries
	shared := link("current") + "," + link("first") + "," + link("last")

	// Links that only a page carries
	paged := shared + "," + link("partOf") + "," + link("next") + "," + link("prev")

	var collection Collection
	require.NoError(t, json.Unmarshal([]byte(`{"type":"Collection","@id":"https://example.com/c","totalItems":7,`+shared+`}`), &collection))
	require.Equal(t, "https://example.com/c", collection.ID)
	require.Equal(t, 7, collection.TotalItems)
	require.Equal(t, "https://example.com/current", collection.Current)
	require.Equal(t, "https://example.com/first", collection.First)
	require.Equal(t, "https://example.com/last", collection.Last)

	var ordered OrderedCollection
	require.NoError(t, json.Unmarshal([]byte(`{"type":"OrderedCollection","@id":"https://example.com/c","totalItems":7,`+shared+`}`), &ordered))
	require.Equal(t, "https://example.com/c", ordered.ID)
	require.Equal(t, 7, ordered.TotalItems)
	require.Equal(t, "https://example.com/current", ordered.Current)
	require.Equal(t, "https://example.com/first", ordered.First)
	require.Equal(t, "https://example.com/last", ordered.Last)

	var page CollectionPage
	require.NoError(t, json.Unmarshal([]byte(`{"type":"CollectionPage","@id":"https://example.com/c","totalItems":7,`+paged+`}`), &page))
	require.Equal(t, "https://example.com/c", page.ID)
	require.Equal(t, 7, page.TotalItems)
	require.Equal(t, "https://example.com/current", page.Current)
	require.Equal(t, "https://example.com/last", page.Last)
	require.Equal(t, "https://example.com/partOf", page.PartOf)
	require.Equal(t, "https://example.com/next", page.Next)
	require.Equal(t, "https://example.com/prev", page.Prev)

	var orderedPage OrderedCollectionPage
	require.NoError(t, json.Unmarshal([]byte(`{"type":"OrderedCollectionPage","@id":"https://example.com/c","totalItems":7,"startIndex":20,`+paged+`}`), &orderedPage))
	require.Equal(t, "https://example.com/c", orderedPage.ID)
	require.Equal(t, 7, orderedPage.TotalItems)
	require.Equal(t, 20, orderedPage.StartIndex)
	require.Equal(t, "https://example.com/current", orderedPage.Current)
	require.Equal(t, "https://example.com/last", orderedPage.Last)
	require.Equal(t, "https://example.com/partOf", orderedPage.PartOf)
	require.Equal(t, "https://example.com/next", orderedPage.Next)
	require.Equal(t, "https://example.com/prev", orderedPage.Prev)
}
