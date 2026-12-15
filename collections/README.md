# Hannibal / collections

This package provides tools for traversing [ActivityStreams](https://www.w3.org/TR/activitystreams-core/) collections. It works with both [`Collections`](https://www.w3.org/TR/activitystreams-vocabulary/#dfn-collection) and [`OrderedCollections`](https://www.w3.org/TR/activitystreams-vocabulary/#dfn-orderedcollection), whether the items are embedded directly in the collection or spread across multiple pages — following pagination automatically as it goes.

The traversal functions return Go 1.23 iterators (`iter.Seq[streams.Document]`), so you consume them with a plain `range` loop.

```go
// Bind the collection's address to a client, which is what loads it. A Document
// made without a client loads nothing, and the loop would never run.
client := streams.NewDefaultClient()
outbox := streams.NewDocument("https://your-website/@your-actor/outbox", streams.WithClient(client))

// RangeDocuments iterates over every document in the collection,
// loading additional pages from the web as needed.
for document := range collections.RangeDocuments(outbox) {
	// do stuff
}
```

`NewDefaultClient` goes straight to the origin server and caches nothing. An application that reads the same documents often passes its own caching client instead.

## Functions

- **`RangeDocuments(collection)`** — an iterator over every document in the collection, following pagination. This is the one you'll usually want.
- **`RangePages(collection)`** — an iterator over each *page* of a paged collection, rather than the individual documents.
- **`RangeDocumentsBefore(iterator, beforeUnix)`** — wraps a document iterator, and yields only the documents published at or before a Unix timestamp. It is a filter by date, not a count.
- **`CountItems(collection)`** — returns the total number of items, walking every page if the collection does not report a `totalItems` count directly. A collection or page that does not load is an error; the iterators instead stop quietly at it.

## Limiting Traversal

To read only part of a large collection, break out of the `range` loop. Iteration stops, and no further pages are fetched.

```go
client := streams.NewDefaultClient()
outbox := streams.NewDocument("https://your-website/@your-actor/outbox", streams.WithClient(client))

// Read at most the first 10 documents
count := 0

for document := range collections.RangeDocuments(outbox) {
	// do stuff

	if count++; count == 10 {
		break
	}
}
```

`RangeDocumentsBefore` filters by date instead. Its second argument is a Unix timestamp in seconds, and it yields the documents whose `published` time is at or before that moment, skipping any with no `published` time. A timestamp of zero or less yields everything, and a nil iterator yields nothing.

```go
// Skip everything published in the last week
before := time.Now().AddDate(0, 0, -7).Unix()

for document := range collections.RangeDocumentsBefore(collections.RangeDocuments(outbox), before) {
	// do stuff
}
```

The filter skips a newer document and keeps reading, so on its own it still walks the whole collection. Break out of the loop once you have what you need. `WithMaxPages` and `WithMaxDocuments`, passed to `RangeDocuments`, cap a traversal from the start. A nil option is skipped.
