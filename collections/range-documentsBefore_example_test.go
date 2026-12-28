package collections

import (
	"fmt"
	"time"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
)

// ExampleRangeDocumentsBefore reads the posts in an outbox that were published at or before
// a moment in time
func ExampleRangeDocumentsBefore() {

	// A client that answers for one outbox. A real one loads from the network.
	client := mapClient{documents: map[string]map[string]any{
		"https://example.com/@alice/outbox": {
			vocab.PropertyType: vocab.CoreTypeOrderedCollection,
			vocab.PropertyOrderedItems: []any{
				map[string]any{vocab.PropertyID: "https://example.com/notes/3", vocab.PropertyPublished: "2026-03-01T00:00:00Z"},
				map[string]any{vocab.PropertyID: "https://example.com/notes/2", vocab.PropertyPublished: "2026-02-01T00:00:00Z"},
				map[string]any{vocab.PropertyID: "https://example.com/notes/1", vocab.PropertyPublished: "2026-01-01T00:00:00Z"},
			},
		},
	}}

	outbox := streams.NewDocument("https://example.com/@alice/outbox", streams.WithClient(client))

	// The second argument is a Unix timestamp, and never a count of documents
	before := time.Date(2026, time.February, 15, 0, 0, 0, 0, time.UTC).Unix()

	for document := range RangeDocumentsBefore(RangeDocuments(outbox), before) {
		fmt.Println(document.ID())
	}

	// Output:
	// https://example.com/notes/2
	// https://example.com/notes/1
}
