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

			// Filter out documents published after the "before" date. One published in that
			// same second is kept.
			if hasLimit {

				published := document.Published()

				// RULE: A document with no published date is not shown to be before the limit
				if published.IsZero() {
					continue
				}

				if published.After(limitTime) {
					continue
				}
			}

			if !yield(document) {
				return
			}
		}
	}
}
