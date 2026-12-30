package collections

import (
	"iter"
	"time"

	"github.com/EmissarySocial/hannibal/streams"
)

// RangeDocumentsBefore returns an iterator over the Documents published at or before a Unix
// timestamp, in seconds. A timestamp of zero or less yields every Document, dated or not.
func RangeDocumentsBefore(iterator iter.Seq[streams.Document], beforeUnix int64) iter.Seq[streams.Document] {

	return func(yield func(streams.Document) bool) {

		// RULE: A nil iterator is empty
		if iterator == nil {
			return
		}

		// Determine if there is a timestamp to filter by.
		hasLimit := (beforeUnix > 0)

		// Convert to a time.Time object for comparison
		limitTime := time.Unix(beforeUnix, 0)

		// Scan through the range of documents
		for document := range iterator {

			// Filter out documents that are not shown to be before the limit
			if hasLimit && !isPublishedBy(document, limitTime) {
				continue
			}

			if !yield(document) {
				return
			}
		}
	}
}

// isPublishedBy returns TRUE if a document was published at or before the limit. One published
// in that same second is included.
func isPublishedBy(document streams.Document, limit time.Time) bool {

	published := document.Published()

	// RULE: A document with no published date is not shown to be before the limit
	if published.IsZero() {
		return false
	}

	return !published.After(limit)
}
