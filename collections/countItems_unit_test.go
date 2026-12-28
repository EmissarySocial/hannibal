package collections

import (
	"testing"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCountItems_TotalItems confirms the fast path: when the collection reports
// a positive TotalItems, that value is returned without paging.
func TestCountItems_TotalItems(t *testing.T) {

	collection := streams.NewDocument(map[string]any{
		vocab.PropertyType:       vocab.CoreTypeOrderedCollection,
		vocab.PropertyTotalItems: 42,
	})

	count, err := CountItems(collection)
	require.NoError(t, err)
	assert.Equal(t, 42, count)
}

// TestCountItems_Nil confirms a Nil collection counts as zero items.
func TestCountItems_Nil(t *testing.T) {

	count, err := CountItems(streams.NilDocument())
	require.NoError(t, err)
	assert.Equal(t, 0, count)
}

// TestCountItems_ByPaging confirms that when no TotalItems is reported, the items
// are counted by walking the (single, inline) page.
func TestCountItems_ByPaging(t *testing.T) {

	collection := inlineCollection(
		"https://example.com/1",
		"https://example.com/2",
		"https://example.com/3",
	)

	count, err := CountItems(collection)
	require.NoError(t, err)
	assert.Equal(t, 3, count)
}

// TestCountItems_EmptyPage confirms a collection with no items and no TotalItems
// counts as zero.
func TestCountItems_EmptyPage(t *testing.T) {

	collection := streams.NewDocument(map[string]any{
		vocab.PropertyType:  vocab.CoreTypeOrderedCollection,
		vocab.PropertyItems: []any{},
	})

	count, err := CountItems(collection)
	require.NoError(t, err)
	assert.Equal(t, 0, count)
}

// TestCountItems_Options confirms the caller's caps bound how much of a collection is counted
func TestCountItems_Options(t *testing.T) {

	// An endless chain of distinct pages, one item each
	loads := 0
	count, err := CountItems(endlessCollection(&loads), WithMaxPages(5))
	require.NoError(t, err)
	assert.Equal(t, 5, count)

	count, err = CountItems(endlessCollection(&loads), WithMaxPages(2))
	require.NoError(t, err)
	assert.Equal(t, 2, count)
}

// TestCountItems_NextCycle confirms that pages linked in a cycle are each counted once
func TestCountItems_NextCycle(t *testing.T) {

	// The two pages point at each other forever, one item each
	count, err := CountItems(cyclicCollection())
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	count, err = CountItems(cyclicCollection(), WithMaxPages(5))
	require.NoError(t, err)
	assert.Equal(t, 2, count)
}

// TestCountItems_NilOption confirms that a nil Option is skipped, and is not reported as an error
func TestCountItems_NilOption(t *testing.T) {

	loads := 0
	count, err := CountItems(endlessCollection(&loads), nil, WithMaxPages(4))
	require.NoError(t, err)
	assert.Equal(t, 4, count)
}

// TestCountItems_InlineEmptyFirstPage confirms the Mastodon "replies" shape is counted: an
// inline first page with no items, whose "next" page includes them
func TestCountItems_InlineEmptyFirstPage(t *testing.T) {

	const nextURL = "https://example.com/replies?page=true"

	client := mapClient{documents: map[string]map[string]any{
		nextURL: {
			vocab.PropertyID:   nextURL,
			vocab.PropertyType: vocab.CoreTypeCollectionPage,
			vocab.PropertyItems: []any{
				map[string]any{vocab.PropertyID: "https://example.com/reply/1"},
				map[string]any{vocab.PropertyID: "https://example.com/reply/2"},
			},
		},
	}}

	collection := streams.NewDocument(map[string]any{
		vocab.PropertyID:   "https://example.com/replies",
		vocab.PropertyType: vocab.CoreTypeCollection,
		vocab.PropertyFirst: map[string]any{
			vocab.PropertyType:  vocab.CoreTypeCollectionPage,
			vocab.PropertyNext:  nextURL,
			vocab.PropertyItems: []any{},
		},
	}, streams.WithClient(client))

	count, err := CountItems(collection)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
}

// TestCountItems_CollectionLoadFailure confirms a collection that cannot be loaded is an
// error, and not an empty collection
func TestCountItems_CollectionLoadFailure(t *testing.T) {

	client := mapClient{documents: map[string]map[string]any{}}
	collection := streams.NewDocument("https://example.com/followers", streams.WithClient(client))

	count, err := CountItems(collection)
	require.Error(t, err)
	assert.Zero(t, count)
}

// TestCountItems_FirstPageLoadFailure confirms a first page that cannot be loaded is an
// error, and not an empty collection
func TestCountItems_FirstPageLoadFailure(t *testing.T) {

	client := mapClient{documents: map[string]map[string]any{}}
	collection := streams.NewDocument(map[string]any{
		vocab.PropertyID:    "https://example.com/followers",
		vocab.PropertyType:  vocab.CoreTypeOrderedCollection,
		vocab.PropertyFirst: "https://example.com/followers?page=1",
	}, streams.WithClient(client))

	count, err := CountItems(collection)
	require.Error(t, err)
	assert.Zero(t, count)
}

// TestCountItems_NextPageLoadFailure confirms a later page that cannot be loaded is an
// error, and not a partial count
func TestCountItems_NextPageLoadFailure(t *testing.T) {

	const page1 = "https://example.com/followers?page=1"

	client := mapClient{documents: map[string]map[string]any{
		page1: {
			vocab.PropertyID:           page1,
			vocab.PropertyType:         vocab.CoreTypeOrderedCollectionPage,
			vocab.PropertyNext:         "https://example.com/followers?page=2",
			vocab.PropertyOrderedItems: []any{"https://example.com/alice"},
		},
	}}

	collection := streams.NewDocument(map[string]any{
		vocab.PropertyID:    "https://example.com/followers",
		vocab.PropertyType:  vocab.CoreTypeOrderedCollection,
		vocab.PropertyFirst: page1,
	}, streams.WithClient(client))

	count, err := CountItems(collection)
	require.Error(t, err)
	assert.Zero(t, count)

	// The iterators stop quietly at the same failure
	assert.Equal(t, []string{"https://example.com/alice"}, collectIDs(RangeDocuments(collection)))
}

// panicClient is a streams.Client that panics whenever it is asked to load anything
type panicClient struct{}

// SetRootClient is a NOOP for this stub
func (panicClient) SetRootClient(streams.Client) {}

// Load always panics
func (panicClient) Load(string, ...any) (streams.Document, error) {
	panic("the client failed")
}

// Save is a NOOP for this stub
func (panicClient) Save(streams.Document) error { return nil }

// Delete is a NOOP for this stub
func (panicClient) Delete(string) error { return nil }

// TestCountItems_PanicIsAnError confirms a panic is reported as an error, and never as an
// empty collection
func TestCountItems_PanicIsAnError(t *testing.T) {

	collection := streams.NewDocument(map[string]any{
		vocab.PropertyID:    "https://example.com/replies",
		vocab.PropertyType:  vocab.CoreTypeCollection,
		vocab.PropertyFirst: "https://example.com/replies?page=1",
	}, streams.WithClient(panicClient{}))

	count, err := CountItems(collection)
	require.Error(t, err)
	assert.Zero(t, count)
}
