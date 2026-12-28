package collections

import (
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/benpate/derp"
)

// CountItems returns a collection's `totalItems`, or counts its items page by page when it
// names none. It accepts the options of RangePages, which bound how much is read.
func CountItems(collection streams.Document, options ...Option) (count int, err error) {

	const location = "hannibal.collections.CountItems"

	// If the collection does not exist, then there are no items.
	if collection.IsNil() {
		return 0, nil
	}

	// RULE: A panic or a failed load is an error, and not a count. Reporting it as
	// zero items, or as the items read before it, would misstate the collection.
	defer func() {
		if recovered := recover(); recovered != nil {
			count = 0
			err = derp.Internal(location, "Recovered from a panic while counting", recovered, collection.ID())
		}
	}()

	// If this is not already a "map" then load the complete document.
	collection, err = loadPage(collection)

	if err != nil {
		return 0, derp.Wrap(err, location, "Loading collection")
	}

	// If the collection already reports the `TotalItems` count, then just use that.
	// This is the best case scenario.
	if totalItems := collection.TotalItems(); totalItems > 0 {
		return totalItems, nil
	}

	// Otherwise, we have to do your work for you.  Let's start paging and counting...
	var result int

	// Retrieve each page in the collection and count the number of items it contains.
	// An empty page is counted too, because a Mastodon first page is empty, with items after it.
	countPage := func(page streams.Document) bool {
		result += page.Items().Len()
		return true
	}

	if err := rangePages(collection, countPage, newRangeConfig(options...)); err != nil {
		return 0, derp.Wrap(err, location, "Loading page", collection.ID())
	}

	// Return the number of items found
	return result, nil
}
