package collections

import (
	"strconv"
	"strings"
	"testing"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/stretchr/testify/assert"
)

// mapClient is an in-memory streams.Client that resolves URLs from a fixed map,
// so paging tests can follow "next" links without touching the network.
type mapClient struct {
	documents map[string]map[string]any
	loads     *int
}

// SetRootClient is a NOOP for this stub
func (client mapClient) SetRootClient(streams.Client) {}

// Load returns the document stored under this URI, or an error when there is none
func (client mapClient) Load(uri string, _ ...any) (streams.Document, error) {
	if client.loads != nil {
		*client.loads++
	}
	if value, ok := client.documents[uri]; ok {
		return streams.NewDocument(value, streams.WithClient(client)), nil
	}
	return streams.NilDocument(), derp.Internal("collections.mapClient.Load", "Unknown URI", uri)
}

// Save is a NOOP for this stub
func (client mapClient) Save(streams.Document) error { return nil }

// Delete is a NOOP for this stub
func (client mapClient) Delete(_ string) error { return nil }

// TestRangePages_SinglePage confirms a single inline collection yields exactly
// one page (itself), with no infinite looping.
func TestRangePages_SinglePage(t *testing.T) {

	collection := inlineCollection("https://example.com/1", "https://example.com/2")

	pages := 0
	for page := range RangePages(collection) {
		pages++
		assert.Equal(t, 2, page.Items().Len())
	}

	assert.Equal(t, 1, pages)
}

// TestRangePages_InlineFirstPage reproduces the Mastodon "replies" shape: a
// Collection header whose "first" is an INLINE CollectionPage with no "id" and
// empty items, pointing via "next" to the real page that holds the items. The
// inline first page must be used as-is (not Load()ed away to Nil), so traversal
// follows "next" and reaches the items instead of stopping early.
func TestRangePages_InlineFirstPage(t *testing.T) {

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
			vocab.PropertyItems: []any{}, // empty inline first page
		},
	}, streams.WithClient(client))

	got := collectIDs(RangeDocuments(collection))
	assert.Equal(t, []string{
		"https://example.com/reply/1",
		"https://example.com/reply/2",
	}, got)
}

// TestRangePages_Empty confirms a Nil collection yields no pages.
func TestRangePages_Empty(t *testing.T) {

	pages := 0
	for range RangePages(streams.NilDocument()) {
		pages++
	}

	assert.Equal(t, 0, pages)
}

// TestRangePages_EarlyStop confirms RangePages honors an early break from the
// consumer.
func TestRangePages_EarlyStop(t *testing.T) {

	collection := inlineCollection("https://example.com/1")

	pages := 0
	for range RangePages(collection) {
		pages++
		break
	}

	assert.Equal(t, 1, pages)
}

// TestRangeDocuments_SinglePage confirms RangeDocuments yields each item in the
// page, in order.
func TestRangeDocuments_SinglePage(t *testing.T) {

	collection := inlineCollection(
		"https://example.com/1",
		"https://example.com/2",
		"https://example.com/3",
	)

	got := collectIDs(RangeDocuments(collection))
	assert.Equal(t, []string{
		"https://example.com/1",
		"https://example.com/2",
		"https://example.com/3",
	}, got)
}

// TestRangeDocuments_Empty confirms an empty collection yields no documents.
func TestRangeDocuments_Empty(t *testing.T) {
	assert.Empty(t, collectIDs(RangeDocuments(streams.NilDocument())))
}

// TestRangeDocuments_EarlyStop confirms RangeDocuments honors an early break.
func TestRangeDocuments_EarlyStop(t *testing.T) {

	collection := inlineCollection(
		"https://example.com/1",
		"https://example.com/2",
		"https://example.com/3",
	)

	var got []string
	for document := range RangeDocuments(collection) {
		got = append(got, document.ID())
		if document.ID() == "https://example.com/2" {
			break
		}
	}

	assert.Equal(t, []string{"https://example.com/1", "https://example.com/2"}, got)
}

// TestRangePages_NextCycle confirms a "next" chain that returns to an earlier page
// yields each page once, and does not load the repeated page again.
func TestRangePages_NextCycle(t *testing.T) {

	loads := 0
	pages := collectIDs(RangePages(cyclicCollectionCounted(&loads)))

	assert.Equal(t, []string{"https://example.com/replies?page=a", "https://example.com/replies?page=b"}, pages)
	assert.Equal(t, 2, loads)
}

// TestRangePages_SelfLoop confirms a page whose "next" names itself is yielded once
func TestRangePages_SelfLoop(t *testing.T) {

	const page = "https://example.com/outbox?page=1"

	loads := 0
	client := mapClient{loads: &loads, documents: map[string]map[string]any{
		page: {
			vocab.PropertyID:    page,
			vocab.PropertyType:  vocab.CoreTypeOrderedCollectionPage,
			vocab.PropertyNext:  page,
			vocab.PropertyItems: []any{map[string]any{vocab.PropertyID: "https://example.com/1"}},
		},
	}}

	collection := streams.NewDocument(map[string]any{
		vocab.PropertyID:    "https://example.com/outbox",
		vocab.PropertyType:  vocab.CoreTypeOrderedCollection,
		vocab.PropertyFirst: page,
	}, streams.WithClient(client))

	assert.Equal(t, []string{page}, collectIDs(RangePages(collection)))
	assert.Equal(t, 1, loads)
}

// TestRangePages_NextAlias verifies that a "next" link with an unfamiliar URL ends the walk when
// the page it loads has the id of a page already yielded
func TestRangePages_NextAlias(t *testing.T) {

	const pageURL = "https://example.com/outbox?page=1"
	const aliasURL = "https://example.com/outbox?page=1&again=true"

	page := map[string]any{
		vocab.PropertyID:    pageURL,
		vocab.PropertyType:  vocab.CoreTypeCollectionPage,
		vocab.PropertyItems: []any{map[string]any{vocab.PropertyID: "https://example.com/1"}},
		vocab.PropertyNext:  aliasURL,
	}

	loads := 0
	client := mapClient{documents: map[string]map[string]any{aliasURL: page}, loads: &loads}

	assert.Equal(t, []string{pageURL}, collectIDs(RangePages(streams.NewDocument(page, streams.WithClient(client)))))
	assert.Equal(t, 1, loads, "the alias is loaded once, and never yielded")
}

// TestRangePages_DefaultMaxPages confirms the default page cap ends an endless chain
// of distinct pages, without loading the page past the cap.
func TestRangePages_DefaultMaxPages(t *testing.T) {

	loads := 0
	pages := 0
	for range RangePages(endlessCollection(&loads)) {
		pages++
	}

	assert.Equal(t, defaultMaxPages, pages)
	assert.Equal(t, defaultMaxPages, loads)
}

// TestRangePages_WithMaxPages confirms WithMaxPages overrides the default page cap.
func TestRangePages_WithMaxPages(t *testing.T) {

	loads := 0
	pages := 0
	for range RangePages(endlessCollection(&loads), WithMaxPages(7)) {
		pages++
	}

	assert.Equal(t, 7, pages)
	assert.Equal(t, 7, loads)
}

// TestRangePages_WithMaxPages_One confirms a cap of one loads only the first page
func TestRangePages_WithMaxPages_One(t *testing.T) {

	loads := 0
	pages := collectIDs(RangePages(endlessCollection(&loads), WithMaxPages(1)))

	assert.Equal(t, []string{chainPrefix + "1"}, pages)
	assert.Equal(t, 1, loads)
}

// TestRangePages_WithMaxPages_LessThanOne pins the documented edge: a cap below
// one yields no pages at all, and loads none.
func TestRangePages_WithMaxPages_LessThanOne(t *testing.T) {

	loads := 0
	pages := 0
	for range RangePages(endlessCollection(&loads), WithMaxPages(0)) {
		pages++
	}

	assert.Equal(t, 0, pages)
	assert.Equal(t, 0, loads)
}

// TestRangePages_EmptyPagesApart confirms that two empty pages with a full page
// between them do not end the walk
func TestRangePages_EmptyPagesApart(t *testing.T) {

	collection := chainOf(
		[]any{map[string]any{vocab.PropertyID: "https://example.com/a"}},
		[]any{},
		[]any{map[string]any{vocab.PropertyID: "https://example.com/c"}},
		[]any{},
		[]any{map[string]any{vocab.PropertyID: "https://example.com/e"}},
	)

	assert.Equal(t, []string{
		"https://example.com/a",
		"https://example.com/c",
		"https://example.com/e",
	}, collectIDs(RangeDocuments(collection)))
}

// TestRangePages_EmptyPagesInARow confirms that the second of two empty pages in a
// row ends the walk
func TestRangePages_EmptyPagesInARow(t *testing.T) {

	collection := chainOf(
		[]any{map[string]any{vocab.PropertyID: "https://example.com/a"}},
		[]any{},
		[]any{},
		[]any{map[string]any{vocab.PropertyID: "https://example.com/d"}},
	)

	assert.Equal(t, []string{"https://example.com/a"}, collectIDs(RangeDocuments(collection)))
	assert.Equal(t, []string{chainOfPage(1), chainOfPage(2)}, collectIDs(RangePages(collection)))
}

// TestRangeDocuments_WithMaxPages confirms RangeDocuments forwards traversal
// options through to RangePages (one item per page in the endless fixture).
func TestRangeDocuments_WithMaxPages(t *testing.T) {

	loads := 0
	documents := 0
	for range RangeDocuments(endlessCollection(&loads), WithMaxPages(5)) {
		documents++
	}

	assert.Equal(t, 5, documents)
	assert.Equal(t, 5, loads)
}

// TestRangeDocuments_NextCycle confirms a "next" chain that returns to an earlier
// page yields each document once
func TestRangeDocuments_NextCycle(t *testing.T) {

	assert.Equal(t, []string{
		"https://example.com/reply/1",
		"https://example.com/reply/2",
	}, collectIDs(RangeDocuments(cyclicCollection())))
}

// TestRangeDocuments_WithMaxDocuments_LoadsNoFurther confirms that reaching the
// document cap does not load the page after it
func TestRangeDocuments_WithMaxDocuments_LoadsNoFurther(t *testing.T) {

	loads := 0
	got := collectIDs(RangeDocuments(endlessCollection(&loads), WithMaxDocuments(2)))

	assert.Equal(t, []string{chainItemPrefix + "1", chainItemPrefix + "2"}, got)
	assert.Equal(t, 2, loads)

	loads = 0
	assert.Empty(t, collectIDs(RangeDocuments(endlessCollection(&loads), WithMaxDocuments(0))))
	assert.Equal(t, 0, loads)
}

// TestRangeDocuments_WithMaxDocuments confirms the document cap truncates
// mid-page: a single page of three items yields only two.
func TestRangeDocuments_WithMaxDocuments(t *testing.T) {

	collection := inlineCollection(
		"https://example.com/1",
		"https://example.com/2",
		"https://example.com/3",
	)

	got := collectIDs(RangeDocuments(collection, WithMaxDocuments(2)))
	assert.Equal(t, []string{"https://example.com/1", "https://example.com/2"}, got)
}

// TestRangeDocuments_WithMaxDocuments_One confirms that the smallest useful cap yields one document
func TestRangeDocuments_WithMaxDocuments_One(t *testing.T) {

	collection := inlineCollection("https://example.com/1", "https://example.com/2")

	got := collectIDs(RangeDocuments(collection, WithMaxDocuments(1)))
	assert.Equal(t, []string{"https://example.com/1"}, got)
}

// TestRangeDocuments_WithMaxDocuments_LessThanOne pins the documented edge: a cap
// below one yields no documents at all.
func TestRangeDocuments_WithMaxDocuments_LessThanOne(t *testing.T) {
	assert.Empty(t, collectIDs(RangeDocuments(inlineCollection("https://example.com/1"), WithMaxDocuments(0))))
}

// TestRangeDocuments_DefaultMaxDocuments confirms the default document cap binds
// when the page cap is raised out of the way (one item per page in the endless
// fixture, so documents and pages count together).
func TestRangeDocuments_DefaultMaxDocuments(t *testing.T) {

	loads := 0
	documents := 0
	for range RangeDocuments(endlessCollection(&loads), WithMaxPages(defaultMaxDocuments*2)) {
		documents++
	}

	assert.Equal(t, defaultMaxDocuments, documents)
	assert.Equal(t, defaultMaxDocuments, loads)
}

// TestRangePages_NilOption confirms that a nil Option is skipped, and the options around it apply
func TestRangePages_NilOption(t *testing.T) {

	loads := 0
	pages := 0

	for range RangePages(endlessCollection(&loads), nil, WithMaxPages(3), nil) {
		pages++
	}

	assert.Equal(t, 3, pages)
}

// TestRangeDocuments_NilOption confirms that a nil Option is skipped, and the options around it apply
func TestRangeDocuments_NilOption(t *testing.T) {

	loads := 0
	got := collectIDs(RangeDocuments(endlessCollection(&loads), nil, WithMaxDocuments(3), nil))

	assert.Equal(t, []string{
		chainItemPrefix + "1",
		chainItemPrefix + "2",
		chainItemPrefix + "3",
	}, got)
}

// inlineCollection builds a single-page OrderedCollection with the given item IDs
// inline (no remote paging required).
func inlineCollection(itemIDs ...string) streams.Document {
	items := make([]any, 0, len(itemIDs))
	for _, id := range itemIDs {
		items = append(items, map[string]any{vocab.PropertyID: id})
	}
	return streams.NewDocument(map[string]any{
		vocab.PropertyType:  vocab.CoreTypeOrderedCollection,
		vocab.PropertyItems: items,
	})
}

// cyclicCollection builds a collection whose "next" chain is a cycle of two
// NON-empty pages -- the shape the empty-page check cannot catch.
func cyclicCollection() streams.Document {
	return cyclicCollectionCounted(nil)
}

// cyclicCollectionCounted builds the cyclic collection, counting its loads into
// loads when it is not nil.
func cyclicCollectionCounted(loads *int) streams.Document {

	const pageA = "https://example.com/replies?page=a"
	const pageB = "https://example.com/replies?page=b"

	// Two non-empty pages that point at each other forever
	client := mapClient{loads: loads, documents: map[string]map[string]any{
		pageA: {
			vocab.PropertyID:    pageA,
			vocab.PropertyType:  vocab.CoreTypeCollectionPage,
			vocab.PropertyNext:  pageB,
			vocab.PropertyItems: []any{map[string]any{vocab.PropertyID: "https://example.com/reply/1"}},
		},
		pageB: {
			vocab.PropertyID:    pageB,
			vocab.PropertyType:  vocab.CoreTypeCollectionPage,
			vocab.PropertyNext:  pageA,
			vocab.PropertyItems: []any{map[string]any{vocab.PropertyID: "https://example.com/reply/2"}},
		},
	}}

	return streams.NewDocument(map[string]any{
		vocab.PropertyID:    "https://example.com/replies",
		vocab.PropertyType:  vocab.CoreTypeCollection,
		vocab.PropertyFirst: pageA,
	}, streams.WithClient(client))
}

// chainPrefix is the address of each page in the endless chain, before its number
const chainPrefix = "https://example.com/chain?page="

// chainItemPrefix is the id of the one item on each page of the endless chain, before its number
const chainItemPrefix = "https://example.com/chain/item/"

// chainClient is a streams.Client that serves an endless chain of distinct
// one-item pages, counting its loads.
type chainClient struct {
	loads *int
}

// SetRootClient is a NOOP for this stub
func (client chainClient) SetRootClient(streams.Client) {}

// Load returns the numbered page of the chain, which links to the page after it
func (client chainClient) Load(uri string, _ ...any) (streams.Document, error) {

	*client.loads++

	number, err := strconv.Atoi(strings.TrimPrefix(uri, chainPrefix))

	if err != nil {
		return streams.NilDocument(), derp.Internal("collections.chainClient.Load", "Unknown URI", uri)
	}

	return streams.NewDocument(map[string]any{
		vocab.PropertyID:    uri,
		vocab.PropertyType:  vocab.CoreTypeOrderedCollectionPage,
		vocab.PropertyNext:  chainPrefix + strconv.Itoa(number+1),
		vocab.PropertyItems: []any{map[string]any{vocab.PropertyID: chainItemPrefix + strconv.Itoa(number)}},
	}, streams.WithClient(client)), nil
}

// Save is a NOOP for this stub
func (client chainClient) Save(streams.Document) error { return nil }

// Delete is a NOOP for this stub
func (client chainClient) Delete(_ string) error { return nil }

// endlessCollection builds a collection whose "next" chain of distinct pages does
// not end, counting each page load into loads.
func endlessCollection(loads *int) streams.Document {
	return streams.NewDocument(map[string]any{
		vocab.PropertyID:    "https://example.com/chain",
		vocab.PropertyType:  vocab.CoreTypeOrderedCollection,
		vocab.PropertyFirst: chainPrefix + "1",
	}, streams.WithClient(chainClient{loads: loads}))
}

// chainOfPage returns the address of a numbered page in a chainOf collection
func chainOfPage(number int) string {
	return "https://example.com/pages?page=" + strconv.Itoa(number)
}

// chainOf builds a collection of linked pages, one for each list of items, in order.
func chainOf(pages ...[]any) streams.Document {

	documents := make(map[string]map[string]any, len(pages))

	for index, items := range pages {

		page := map[string]any{
			vocab.PropertyID:           chainOfPage(index + 1),
			vocab.PropertyType:         vocab.CoreTypeOrderedCollectionPage,
			vocab.PropertyOrderedItems: items,
		}

		if index+1 < len(pages) {
			page[vocab.PropertyNext] = chainOfPage(index + 2)
		}

		documents[chainOfPage(index+1)] = page
	}

	return streams.NewDocument(map[string]any{
		vocab.PropertyID:    "https://example.com/pages",
		vocab.PropertyType:  vocab.CoreTypeOrderedCollection,
		vocab.PropertyFirst: chainOfPage(1),
	}, streams.WithClient(mapClient{documents: documents}))
}
