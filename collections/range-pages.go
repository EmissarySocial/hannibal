// Package collections provides tools for traversing ActivityStreams collections,
// represented as streams.Documents, including pagination.
package collections

import (
	"iter"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/benpate/derp"
)

// RangePages returns an iterator over every page of a paged collection. A page that
// cannot be loaded ends the walk.
func RangePages(collection streams.Document, options ...Option) iter.Seq[streams.Document] {

	config := newRangeConfig(options...)

	return func(yield func(streams.Document) bool) {

		// A failed load ends the walk without an error, which only CountItems reports
		_ = rangePages(collection, yield, config)
	}
}

// rangePages walks every page of a paged collection, yielding each one to the caller,
// and returns an error when a page cannot be loaded.
func rangePages(collection streams.Document, yield func(streams.Document) bool, config RangeConfig) error {

	const location = "hannibal.collections.rangePages"

	// RULE: A cap below one yields no pages, so none are loaded
	if config.maxPages < 1 {
		return nil
	}

	// emptyPage is used to prevent WriteFreely-style infinite loops
	var emptyPage bool

	// visited lists the ids of the pages already yielded, to stop a "next" chain that cycles
	visited := make(map[string]struct{})

	// If this is a collection header, then move to the first page of results.
	collection, err := firstPage(collection)

	if err != nil {
		return derp.Wrap(err, location, "Loading first page")
	}

	// As long as we have a valid collection...
	for pageCount := 1; collection.NotNil(); pageCount++ {

		// RULE: A page already yielded ends the walk, because its "next" chain has cycled
		if !markVisited(visited, collection.ID()) {
			return nil
		}

		// Send the collection to the caller
		if !yield(collection) {
			return nil
		}

		// RULE: Cap the total number of pages before loading another. The "next" chain is
		// remote-controlled, so an endless chain of NON-empty pages would iterate forever.
		if pageCount >= config.maxPages {
			return nil
		}

		// Move to the next page in the collection. After the last page, this is a nil
		// Document, which has no items and ends the loop.
		page, err := nextPage(collection, visited)

		if err != nil {
			return derp.Wrap(err, location, "Loading next page")
		}

		collection = page

		// A page with items resets the count of empty pages in a row
		if collection.Items().Len() > 0 {
			emptyPage = false
			continue
		}

		// RULE: The second empty page in a row ends the walk, to prevent
		// WriteFreely-style infinite loops.
		if emptyPage {
			return nil
		}

		emptyPage = true
	}

	// Fin.
	return nil
}

// firstPage returns the first page of a collection, or the collection itself when it names none.
// "first" may be a URL, which is loaded, or an inline page with no "id", which is used as-is.
func firstPage(collection streams.Document) (streams.Document, error) {

	first := collection.First()

	if first.IsNil() {
		return collection, nil
	}

	return loadPage(first)
}

// markVisited records the id of a page, and returns FALSE if it was already recorded. A page
// with no id cannot be recognized again, so it is never recorded.
func markVisited(visited map[string]struct{}, pageID string) bool {

	if pageID == "" {
		return true
	}

	if _, seen := visited[pageID]; seen {
		return false
	}

	visited[pageID] = struct{}{}
	return true
}

// nextPage returns the page that follows this one, loading it from a URL when necessary. It
// returns a nil Document when there is none, or when that page was already visited.
func nextPage(page streams.Document, visited map[string]struct{}) (streams.Document, error) {

	next := page.Next()

	// A page with no "next" is the last one
	if next.IsNil() {
		return streams.NilDocument(), nil
	}

	// RULE: A link to a page already yielded ends the walk before it is loaded again
	if _, seen := visited[next.ID()]; seen {
		return streams.NilDocument(), nil
	}

	return loadPage(next)
}

// loadPage returns an inline page as-is, and loads a page named by its URL.
func loadPage(link streams.Document) (streams.Document, error) {

	const location = "hannibal.collections.loadPage"

	// An inline page is already loaded. This is LoadLink's rule with the error kept:
	// Load() on an inline page with no "id" would return NilDocument and drop the page.
	if !link.Head().IsString() {
		return link, nil
	}

	page, err := link.Load()

	if err != nil {
		return streams.NilDocument(), derp.Wrap(err, location, "Loading page")
	}

	// Paged
	return page, nil
}
