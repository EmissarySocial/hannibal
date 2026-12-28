package collection

import (
	"encoding/json"
	"iter"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/benpate/rosetta/mapof"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

/******************************************
 * serveOrderedCollection branches
 ******************************************/

// TestServe_Empty confirms an empty collection returns an OrderedCollection with
// totalItems 0 and no items / first page.
func TestServe_Empty(t *testing.T) {

	ctx, recorder := newContext("https://example.com/outbox")

	err := Serve(recorder, ctx, "https://example.com/outbox", counter(0), iterator(nil))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, recorder.Code)

	body := decodeBody(t, recorder)
	assert.Equal(t, vocab.CoreTypeOrderedCollection, body[vocab.PropertyType])
	assert.EqualValues(t, 0, body[vocab.PropertyTotalItems])
	assert.NotContains(t, body, vocab.PropertyOrderedItems)
	assert.NotContains(t, body, vocab.PropertyFirst)
}

// TestServe_SinglePage confirms a collection smaller than one page returns the
// items inline in orderedItems (no paging).
func TestServe_SinglePage(t *testing.T) {

	activities := makeActivities(3, false)
	ctx, recorder := newContext("https://example.com/outbox")

	err := Serve(recorder, ctx, "https://example.com/outbox", counter(3), iterator(activities))
	require.NoError(t, err)

	body := decodeBody(t, recorder)
	assert.Equal(t, vocab.CoreTypeOrderedCollection, body[vocab.PropertyType])
	assert.EqualValues(t, 3, body[vocab.PropertyTotalItems])

	items, ok := body[vocab.PropertyOrderedItems].([]any)
	require.True(t, ok, "orderedItems should be present and a slice")
	assert.Len(t, items, 3)

	// id-only activities render as plain string IDs.
	assert.Equal(t, "https://example.com/activity/0", items[0])

	// A single-page collection does not advertise a first page.
	assert.NotContains(t, body, vocab.PropertyFirst)
}

// TestServe_MultiPage confirms a collection at or above the page size returns a
// "first" page link instead of inline items.
func TestServe_MultiPage(t *testing.T) {

	ctx, recorder := newContext("https://example.com/outbox")

	// totalItems >= maxItemsPerPage triggers paging.
	err := Serve(recorder, ctx, "https://example.com/outbox", counter(maxItemsPerPage), iterator(nil))
	require.NoError(t, err)

	body := decodeBody(t, recorder)
	assert.Equal(t, vocab.CoreTypeOrderedCollection, body[vocab.PropertyType])
	assert.Equal(t, "https://example.com/outbox?after=FIRST", body[vocab.PropertyFirst])
	assert.NotContains(t, body, vocab.PropertyOrderedItems)
}

// TestServe_CountBelowTheItems confirms that a count under one page does not hide the items
// past the first page: a full page is served through a `first` link, so every item can be read.
func TestServe_CountBelowTheItems(t *testing.T) {

	activities := makeActivities(100, false)
	ctx, recorder := newContext("https://example.com/outbox")

	// The counter is stale: it reports one page, and the iterator has more
	err := Serve(recorder, ctx, "https://example.com/outbox", counter(maxItemsPerPage-1), iterator(activities))
	require.NoError(t, err)

	body := decodeBody(t, recorder)
	assert.Equal(t, "https://example.com/outbox?after=FIRST", body[vocab.PropertyFirst])
	assert.NotContains(t, body, vocab.PropertyOrderedItems)
}

// TestServe_CountBelowTheItems_OnePage confirms that a count one short of a page is still
// served inline when the iterator has no more than the count says
func TestServe_CountBelowTheItems_OnePage(t *testing.T) {

	activities := makeActivities(maxItemsPerPage-1, false)
	ctx, recorder := newContext("https://example.com/outbox")

	err := Serve(recorder, ctx, "https://example.com/outbox", counter(maxItemsPerPage-1), iterator(activities))
	require.NoError(t, err)

	body := decodeBody(t, recorder)
	assert.Len(t, body[vocab.PropertyOrderedItems], maxItemsPerPage-1)
	assert.NotContains(t, body, vocab.PropertyFirst)
}

// TestServe_CountError confirms a failure in the count function is surfaced.
func TestServe_CountError(t *testing.T) {

	ctx, recorder := newContext("https://example.com/outbox")

	failingCounter := func() (int64, error) {
		return 0, derp.Internal("test", "count failed")
	}

	err := Serve(recorder, ctx, "https://example.com/outbox", failingCounter, iterator(nil))
	require.Error(t, err)
}

// TestServe_SinglePage_IteratorError confirms an iterator failure on the inline
// path is surfaced.
func TestServe_SinglePage_IteratorError(t *testing.T) {

	ctx, recorder := newContext("https://example.com/outbox")

	failingIterator := func(_ string) (iter.Seq[mapof.Any], error) {
		return nil, derp.Internal("test", "iterator failed")
	}

	err := Serve(recorder, ctx, "https://example.com/outbox", counter(3), failingIterator)
	require.Error(t, err)
}

// TestServe_AppliesConfig confirms config options are written into the
// OrderedCollection response.
func TestServe_AppliesConfig(t *testing.T) {

	ctx, recorder := newContext("https://example.com/outbox")

	err := Serve(recorder, ctx, "https://example.com/outbox", counter(0), iterator(nil),
		WithAttributedTo("https://example.com/actor"),
		WithAudience("https://example.com/followers"),
		WithSSEEndpoint("https://example.com/sse"),
	)
	require.NoError(t, err)

	body := decodeBody(t, recorder)
	assert.Equal(t, "https://example.com/actor", body[vocab.PropertyAttributedTo])
	assert.Equal(t, "https://example.com/followers", body[vocab.PropertyAudience])
	assert.Equal(t, "https://example.com/sse", body[vocab.PropertyEventStream])
}

/******************************************
 * serveOrderedCollectionPage branches
 ******************************************/

// TestServe_Page_First confirms the "after=FIRST" magic value returns the first
// page of items as an OrderedCollectionPage.
func TestServe_Page_First(t *testing.T) {

	activities := makeActivities(3, false)
	ctx, recorder := newContext("https://example.com/outbox?after=FIRST")

	err := Serve(recorder, ctx, "https://example.com/outbox", counter(100), iterator(activities))
	require.NoError(t, err)

	body := decodeBody(t, recorder)
	assert.Equal(t, vocab.CoreTypeOrderedCollectionPage, body[vocab.PropertyType])
	assert.Equal(t, "https://example.com/outbox", body[vocab.PropertyPartOf])
	assert.Equal(t, "https://example.com/outbox?after=FIRST", body[vocab.PropertyID])

	items, ok := body[vocab.PropertyOrderedItems].([]any)
	require.True(t, ok)
	assert.Len(t, items, 3)

	// Fewer than a full page -> no "next" link.
	assert.NotContains(t, body, vocab.PropertyNext)
}

// TestServe_Page_Next confirms a full page advertises a "next" link pointing at
// the last item's ID.
func TestServe_Page_Next(t *testing.T) {

	activities := makeActivities(maxItemsPerPage, false)
	ctx, recorder := newContext("https://example.com/outbox?after=SOMEID")

	err := Serve(recorder, ctx, "https://example.com/outbox", counter(1000), iterator(activities))
	require.NoError(t, err)

	body := decodeBody(t, recorder)
	assert.Equal(t, vocab.CoreTypeOrderedCollectionPage, body[vocab.PropertyType])

	items, ok := body[vocab.PropertyOrderedItems].([]any)
	require.True(t, ok)
	assert.Len(t, items, maxItemsPerPage)

	// A full page advertises the next page, keyed on the last item's ID.
	lastID := "https://example.com/activity/" + itoa(maxItemsPerPage-1)
	assert.Equal(t, "https://example.com/outbox?after="+url.QueryEscape(lastID), body[vocab.PropertyNext])
}

// TestServe_Page_CursorSurvivesTheRoundTrip confirms an item id that holds `&` and `#` comes
// back whole when the next page is requested
func TestServe_Page_CursorSurvivesTheRoundTrip(t *testing.T) {

	const lastID = "https://example.com/activity?a=1&b=2#c d"

	activities := makeActivities(maxItemsPerPage, false)
	activities[maxItemsPerPage-1] = mapof.Any{vocab.PropertyID: lastID}

	request, recorder := newContext("https://example.com/outbox?after=FIRST")
	require.NoError(t, Serve(recorder, request, "https://example.com/outbox", counter(1000), iterator(activities)))

	next, isString := decodeBody(t, recorder)[vocab.PropertyNext].(string)
	require.True(t, isString)

	// Ask for the page that the response named, and record the cursor the iterator is given
	var received string

	recording := func(after string) (iter.Seq[mapof.Any], error) {
		received = after
		return func(func(mapof.Any) bool) {}, nil
	}

	request, recorder = newContext(next)
	require.NoError(t, Serve(recorder, request, "https://example.com/outbox", counter(1000), recording))
	assert.Equal(t, lastID, received)
}

// TestServe_Page_ItemWithoutID confirms a full page whose last item has no id names no next
// page, because an empty cursor would start the collection over
func TestServe_Page_ItemWithoutID(t *testing.T) {

	activities := makeActivities(maxItemsPerPage, true)
	activities[maxItemsPerPage-1] = mapof.Any{vocab.PropertyType: vocab.ActivityTypeCreate}

	request, recorder := newContext("https://example.com/outbox?after=FIRST")
	require.NoError(t, Serve(recorder, request, "https://example.com/outbox", counter(1000), iterator(activities)))

	assert.NotContains(t, decodeBody(t, recorder), vocab.PropertyNext)
}

// TestServe_EveryResponseIsActivityPub confirms the collection and its pages are all labelled
// as ActivityPub, for another server and for a browser
func TestServe_EveryResponseIsActivityPub(t *testing.T) {

	for _, accept := range []string{vocab.ContentTypeActivityPub, "text/html", ""} {
		for _, target := range []string{"https://example.com/outbox", "https://example.com/outbox?after=FIRST", "https://example.com/outbox?after=SOMEID"} {

			request, recorder := newContextWithAccept(target, accept)
			require.NoError(t, Serve(recorder, request, "https://example.com/outbox", counter(1000), iterator(makeActivities(3, false))))

			assert.Equal(t, vocab.ContentTypeActivityPub, recorder.Header().Get("Content-Type"), target+" "+accept)
			assert.Equal(t, http.StatusOK, recorder.Code)
		}
	}
}

// TestServe_Page_LimitsToPageSize confirms getItems never returns more than the
// page size, even when the iterator yields more.
func TestServe_Page_LimitsToPageSize(t *testing.T) {

	// The iterator offers far more than one page.
	activities := makeActivities(maxItemsPerPage*2, false)
	ctx, recorder := newContext("https://example.com/outbox?after=FIRST")

	err := Serve(recorder, ctx, "https://example.com/outbox", counter(1000), iterator(activities))
	require.NoError(t, err)

	body := decodeBody(t, recorder)
	items, ok := body[vocab.PropertyOrderedItems].([]any)
	require.True(t, ok)
	assert.Len(t, items, maxItemsPerPage, "a page must be capped at maxItemsPerPage")
}

// TestServe_Page_IteratorError confirms an iterator failure on the page path is
// surfaced.
func TestServe_Page_IteratorError(t *testing.T) {

	ctx, recorder := newContext("https://example.com/outbox?after=FIRST")

	failingIterator := func(_ string) (iter.Seq[mapof.Any], error) {
		return nil, derp.Internal("test", "iterator failed")
	}

	err := Serve(recorder, ctx, "https://example.com/outbox", counter(100), failingIterator)
	require.Error(t, err)
}

/******************************************
 * Missing arguments
 ******************************************/

// TestServe_NilOption confirms that a nil Option is skipped, and the options around it apply
func TestServe_NilOption(t *testing.T) {

	ctx, recorder := newContext("https://example.com/outbox")

	err := Serve(recorder, ctx, "https://example.com/outbox", counter(0), iterator(nil), nil, WithAudience("https://example.com/everyone"), nil)
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/everyone", decodeBody(t, recorder)[vocab.PropertyAudience])
}

// TestServe_MissingRequest confirms that a nil request, or one with no URL, is an error
func TestServe_MissingRequest(t *testing.T) {

	recorder := httptest.NewRecorder()
	err := Serve(recorder, nil, "https://example.com/outbox", counter(1), iterator(nil))
	require.True(t, derp.IsInternal(err), "nil request")

	err = Serve(recorder, &http.Request{}, "https://example.com/outbox", counter(1), iterator(nil))
	require.True(t, derp.IsInternal(err), "request with no URL")

	require.Empty(t, recorder.Body.String(), "nothing is written for a refused request")
}

// TestServe_NilWriter confirms that a collection with nowhere to be written is an error
func TestServe_NilWriter(t *testing.T) {

	ctx, _ := newContext("https://example.com/outbox")
	err := Serve(nil, ctx, "https://example.com/outbox", counter(1), iterator(makeActivities(1, false)))
	require.True(t, derp.IsInternal(err), "collection")

	ctx, _ = newContext("https://example.com/outbox?after=FIRST")
	err = Serve(nil, ctx, "https://example.com/outbox", counter(1), iterator(makeActivities(1, false)))
	require.True(t, derp.IsInternal(err), "page")
}

// TestServe_NilFunctions confirms that a nil counter or iterator is an error wherever Serve
// needs it, and is never called where Serve does not
func TestServe_NilFunctions(t *testing.T) {

	serve := func(target string, countFunc CounterFunc, iteratorFunc IteratorFunc) error {
		ctx, recorder := newContext(target)
		return Serve(recorder, ctx, "https://example.com/outbox", countFunc, iteratorFunc)
	}

	// The collection needs its count
	require.True(t, derp.IsInternal(serve("https://example.com/outbox", nil, iterator(nil))), "nil counter")

	// A page is served without a count
	require.NoError(t, serve("https://example.com/outbox?after=FIRST", nil, iterator(nil)), "page with nil counter")

	// Items are read for a page, and for a collection that fits on one
	require.True(t, derp.IsInternal(serve("https://example.com/outbox", counter(5), nil)), "nil iterator, one page")
	require.True(t, derp.IsInternal(serve("https://example.com/outbox?after=FIRST", counter(5), nil)), "nil iterator, page")

	// No items are read for an empty collection, or for one that links to its first page
	require.NoError(t, serve("https://example.com/outbox", counter(0), nil), "nil iterator, empty")
	require.NoError(t, serve("https://example.com/outbox", counter(maxItemsPerPage), nil), "nil iterator, paged")
}

// TestServe_NilSequence confirms that an iterator returning a nil sequence serves no items
func TestServe_NilSequence(t *testing.T) {

	nilSequence := func(string) (iter.Seq[mapof.Any], error) {
		return nil, nil
	}

	ctx, recorder := newContext("https://example.com/outbox?after=FIRST")
	require.NoError(t, Serve(recorder, ctx, "https://example.com/outbox", counter(5), nilSequence))
	assert.Equal(t, []any{}, decodeBody(t, recorder)[vocab.PropertyOrderedItems])
}

/******************************************
 * activityValue
 ******************************************/

// TestActivityValue confirms an id-only activity collapses to its ID string,
// while a richer activity is returned whole.
func TestActivityValue(t *testing.T) {

	// id-only -> bare string.
	idOnly := mapof.Any{vocab.PropertyID: "https://example.com/1"}
	assert.Equal(t, "https://example.com/1", activityValue(idOnly))

	// id plus other fields -> the full map.
	full := mapof.Any{
		vocab.PropertyID:   "https://example.com/1",
		vocab.PropertyType: vocab.ActivityTypeCreate,
	}
	assert.Equal(t, full, activityValue(full))

	// No id at all -> the full map (cannot collapse).
	noID := mapof.Any{vocab.PropertyType: vocab.ActivityTypeCreate}
	assert.Equal(t, noID, activityValue(noID))
}

// TestServe_ContentTypeNegotiation confirms serveJSON returns compact JSON for
// an ActivityPub Accept header and pretty-printed JSON otherwise. Both must
// decode to the same data.
func TestServe_ContentTypeNegotiation(t *testing.T) {

	activities := makeActivities(2, false)

	t.Run("ActivityPub Accept -> compact", func(t *testing.T) {
		ctx, recorder := newContextWithAccept("https://example.com/outbox", vocab.ContentTypeActivityPub)

		err := Serve(recorder, ctx, "https://example.com/outbox", counter(2), iterator(activities))
		require.NoError(t, err)

		body := decodeBody(t, recorder)
		assert.EqualValues(t, 2, body[vocab.PropertyTotalItems])
		// Compact output has no indentation.
		assert.NotContains(t, recorder.Body.String(), "\n    ")
	})

	t.Run("browser Accept -> pretty", func(t *testing.T) {
		ctx, recorder := newContextWithAccept("https://example.com/outbox", "text/html")

		err := Serve(recorder, ctx, "https://example.com/outbox", counter(2), iterator(activities))
		require.NoError(t, err)

		body := decodeBody(t, recorder)
		assert.EqualValues(t, 2, body[vocab.PropertyTotalItems])
		// Pretty output is indented with four spaces.
		assert.Contains(t, recorder.Body.String(), "\n    ")
	})
}

// TestServe_FullObjectsRenderWhole confirms multi-field activities are rendered
// as objects (not collapsed to IDs) in the inline page.
func TestServe_FullObjectsRenderWhole(t *testing.T) {

	activities := makeActivities(2, true) // each has id + type
	ctx, recorder := newContext("https://example.com/outbox")

	err := Serve(recorder, ctx, "https://example.com/outbox", counter(2), iterator(activities))
	require.NoError(t, err)

	body := decodeBody(t, recorder)
	items, ok := body[vocab.PropertyOrderedItems].([]any)
	require.True(t, ok)
	require.Len(t, items, 2)

	// Each item is a JSON object, not a bare string.
	first, ok := items[0].(map[string]any)
	require.True(t, ok, "a multi-field activity should render as an object")
	assert.Equal(t, vocab.ActivityTypeCreate, first[vocab.PropertyType])
}

// TestServe_CollectionIDWithQuery confirms that a collection whose id already has a query keeps
// it in `first`, `next`, and the page's own `id`, and that each of those is a URL that parses
func TestServe_CollectionIDWithQuery(t *testing.T) {

	const collectionID = "https://example.com/outbox?type=Create"
	const lastID = "https://example.com/activity?a=1&b=2"

	activities := makeActivities(maxItemsPerPage, false)
	activities[maxItemsPerPage-1] = mapof.Any{vocab.PropertyID: lastID}

	// The collection names its first page
	request, recorder := newContext(collectionID)
	require.NoError(t, Serve(recorder, request, collectionID, counter(1000), iterator(activities)))

	first, isString := decodeBody(t, recorder)[vocab.PropertyFirst].(string)
	require.True(t, isString)
	requirePageURL(t, first, firstPage)

	// The first page names itself and the page after it
	request, recorder = newContext(first)
	require.NoError(t, Serve(recorder, request, collectionID, counter(1000), iterator(activities)))

	body := decodeBody(t, recorder)
	require.Equal(t, vocab.CoreTypeOrderedCollectionPage, body[vocab.PropertyType])
	require.Equal(t, first, body[vocab.PropertyID])
	require.Equal(t, collectionID, body[vocab.PropertyPartOf])

	next, isString := body[vocab.PropertyNext].(string)
	require.True(t, isString)
	requirePageURL(t, next, lastID)
}

// requirePageURL fails the test unless the address is the test's outbox with its `type` query
// intact and the given cursor
func requirePageURL(t *testing.T, address string, after string) {

	t.Helper()

	parsed, err := url.Parse(address)
	require.NoError(t, err)
	require.Equal(t, "example.com", parsed.Host)
	require.Equal(t, "/outbox", parsed.Path)
	require.Equal(t, url.Values{"type": {"Create"}, "after": {after}}, parsed.Query(), address)
}

// TestPageURL confirms the address of a page for each shape of collection id
func TestPageURL(t *testing.T) {

	// A plain id gains a query
	assert.Equal(t, "https://example.com/outbox?after=FIRST", pageURL("https://example.com/outbox", firstPage))

	// A query the id already has is kept, and the cursor is escaped
	assert.Equal(t, "https://example.com/outbox?after=a%26b%3Dc&type=Create", pageURL("https://example.com/outbox?type=Create", "a&b=c"))

	// An `after` the id already has is replaced, never repeated
	assert.Equal(t, "https://example.com/outbox?after=NEXT", pageURL("https://example.com/outbox?after=OLD", "NEXT"))

	// A fragment stays behind the query
	assert.Equal(t, "https://example.com/outbox?after=FIRST#top", pageURL("https://example.com/outbox#top", firstPage))

	// An id that does not parse is extended as text
	assert.Equal(t, "https://example.com/%zz?after=a%26b", pageURL("https://example.com/%zz", "a&b"))
	assert.Equal(t, "https://example.com/%zz?x=1&after=FIRST", pageURL("https://example.com/%zz?x=1", firstPage))
}

// TestServe_NegativeCount confirms that a count below zero is served as an empty collection,
// and never as a negative `totalItems`
func TestServe_NegativeCount(t *testing.T) {

	request, recorder := newContext("https://example.com/outbox")
	require.NoError(t, Serve(recorder, request, "https://example.com/outbox", counter(-5), iterator(makeActivities(3, false))))

	body := decodeBody(t, recorder)
	assert.EqualValues(t, 0, body[vocab.PropertyTotalItems])
	assert.NotContains(t, body, vocab.PropertyOrderedItems)
	assert.NotContains(t, body, vocab.PropertyFirst)
}

/******************************************
 * Test Helpers
 ******************************************/

// newContext builds a GET request plus its response recorder
// to the given target (which may include a query string).
func newContext(target string) (*http.Request, *httptest.ResponseRecorder) {
	return httptest.NewRequest(http.MethodGet, target, nil), httptest.NewRecorder()
}

// counter returns a CounterFunc that always reports the given total.
func counter(total int64) CounterFunc {
	return func() (int64, error) { return total, nil }
}

// iterator returns an IteratorFunc that yields the given activities, ignoring the
// startIndex (the storage layer is assumed to pre-filter).
func iterator(activities []mapof.Any) IteratorFunc {
	return func(_ string) (iter.Seq[mapof.Any], error) {
		return func(yield func(mapof.Any) bool) {
			for _, activity := range activities {
				if !yield(activity) {
					return
				}
			}
		}, nil
	}
}

// decodeBody parses the recorded JSON response body into a mapof.Any.
func decodeBody(t *testing.T, recorder *httptest.ResponseRecorder) mapof.Any {
	t.Helper()
	result := mapof.NewAny()
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &result))
	return result
}

// makeActivities builds n activity maps. If fullObjects is true, each carries an
// extra field so it is rendered as a full object; otherwise each is id-only.
func makeActivities(n int, fullObjects bool) []mapof.Any {
	result := make([]mapof.Any, 0, n)
	for i := 0; i < n; i++ {
		activity := mapof.Any{vocab.PropertyID: "https://example.com/activity/" + itoa(i)}
		if fullObjects {
			activity[vocab.PropertyType] = vocab.ActivityTypeCreate
		}
		result = append(result, activity)
	}
	return result
}

// itoa is a tiny int-to-string helper to avoid importing strconv in fixtures.
func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	digits := ""
	for i > 0 {
		digits = string(rune('0'+i%10)) + digits
		i /= 10
	}
	return digits
}

// newContextWithAccept is like newContext but sets the Accept header, used to
// exercise content-type negotiation in serveJSON.
func newContextWithAccept(target string, accept string) (*http.Request, *httptest.ResponseRecorder) {
	request := httptest.NewRequest(http.MethodGet, target, nil)
	request.Header.Set("Accept", accept)
	return request, httptest.NewRecorder()
}
