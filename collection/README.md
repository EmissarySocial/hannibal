# Hannibal / collection

Collection serves an ActivityStreams [`OrderedCollection`](https://www.w3.org/TR/activitystreams-vocabulary/#dfn-orderedcollection)
(or a single [`OrderedCollectionPage`](https://www.w3.org/TR/activitystreams-vocabulary/#dfn-orderedcollectionpage))
over HTTP. You supply two functions — one that counts the items and one that iterates them — and
`Serve` handles paging, content negotiation, and JSON-LD rendering.

```go
func handleOutbox(writer http.ResponseWriter, request *http.Request) error {

	// Returns the total number of items in the collection
	countFunc := func() (int64, error) {
		return myService.CountActivities(actorID)
	}

	// Returns an iterator over items, starting after the given cursor
	iteratorFunc := func(startIndex string) (iter.Seq[mapof.Any], error) {
		return myService.ActivitiesAfter(actorID, startIndex)
	}

	return collection.Serve(writer, request, collectionID, countFunc, iteratorFunc,
		collection.WithAttributedTo(actorID),
	)
}
```

## Paging

`Serve` inspects the request's `after` query parameter:

- **no `after`** — returns the top-level `OrderedCollection` with the total count. A count of 1 to 59 includes the items in `orderedItems`, and a count of 60 or more links to the `first` page instead. A count under 60 whose iterator still yields a full page of 60 also links to `first`, so a stale count cannot hide the items past the first page. No `last` link is written.
- **`after=<id>`** — returns the `OrderedCollectionPage` of items following that cursor.

Every response is served as `application/activity+json`. `Serve` takes a standard `http.ResponseWriter` and `*http.Request`, so it works under any router; with echo, pass `ctx.Response()` and `ctx.Request()`. The cursor in `first` and `next` is an item's id, query-escaped, and a collection id that already has a query keeps it. A full page whose last item has no id names no `next` page. A count below zero is served as an empty collection, by `Serve` and `ServeSummary` alike.

A nil request, a request with no URL, and a nil writer are refused with a 500 error, and so is a nil `countFunc` or `iteratorFunc` where `Serve` needs to call it. An `iteratorFunc` that returns a nil sequence serves no items. `ServeSummary` and `ServeEmpty` need no request, and serve a nil one as they would a browser.

The `countFunc` and `iteratorFunc` are expected to already encode any filtering (actor permissions,
visibility, cursors); `Serve` does not add its own access control.

## Options

- `WithAttributedTo(id)` — sets the collection's `attributedTo` property.
- `WithAudience(id)` — sets the collection's `audience` property.
- `WithSSEEndpoint(url)` — advertises a Server-Sent Events endpoint for live updates.

A nil option is skipped.
