package delivery

import (
	"iter"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/benpate/derp"
	"github.com/benpate/rosetta/ranges"
	"github.com/rs/zerolog/log"
)

/******************************************
 * Pipeline Stages
 *
 * Each stage takes an iterator and returns an iterator, so that
 * the stages stack and a recipient flows through all of them
 * before the next one is read. No stage loads anything from the
 * network, and no stage feeds an earlier one.
 ******************************************/

// Collections expands the collections that belong to the application, such as an actor's
// followers or one of its circles
type Collections interface {

	// IsCollection returns TRUE if a URL names one of the application's own collections. It must
	// decide from the URL alone, without a lookup.
	IsCollection(collectionURL string) bool

	// Members returns the members of one of the application's own collections: an actor URL for
	// each member who receives ActivityPub deliveries, and a mailto: URL for each who receives email
	Members(collectionURL string) (iter.Seq[string], error)
}

// HostList is a set of hosts that nothing should be queued for
type HostList interface {
	Contains(host string) bool
}

// addressingFields lists the properties that name an activity's recipients, in the order they are read
var addressingFields = []string{FieldTo, FieldCC, FieldBTo, FieldBCC}

// Extract yields every recipient that an activity names in `to`, `cc`, `bto` and `bcc`, with the
// property it came from. It reads the activity only: nothing is looked up, expanded or dropped.
func Extract(activity map[string]any) iter.Seq[Recipient] {
	return extract(streams.NewDocument(activity))
}

// extract yields the recipients of an activity that is already a Document
func extract(activity streams.Document) iter.Seq[Recipient] {

	return func(yield func(Recipient) bool) {

		for _, field := range addressingFields {
			for recipientURL := range activity.Get(field).RangeIDs() {
				if !yield(Recipient{URL: recipientURL, Field: field}) {
					return
				}
			}
		}
	}
}

// ExpandRelays replaces the Public marker with the relays that receive public activities. A
// marker in `to` yields every relay, once; a marker anywhere else is dropped, because an
// unlisted activity goes to no relay. Every other recipient passes through.
func ExpandRelays(recipients iter.Seq[Recipient], relays iter.Seq[string]) iter.Seq[Recipient] {

	// RULE: A nil list of relays names none
	if relays == nil {
		relays = ranges.Empty[string]()
	}

	return func(yield func(Recipient) bool) {

		// RULE: A nil sequence is empty
		if recipients == nil {
			return
		}

		// Copied for each walk, because the sequence may be read more than once
		unsent := relays

		for recipient := range recipients {

			for result := range replaceMarker(recipient, unsent) {
				if !yield(result) {
					return
				}
			}

			// RULE: Each relay is yielded once, so a second marker finds none left
			if namesRelays(recipient) {
				unsent = ranges.Empty[string]()
			}
		}
	}
}

// replaceMarker yields the relays in place of a Public marker in `to`, and nothing in place of
// any other marker. A recipient that is not a marker is yielded as it is.
func replaceMarker(recipient Recipient, relays iter.Seq[string]) iter.Seq[Recipient] {

	if !recipient.IsPublic() {
		return ranges.Values(recipient)
	}

	// RULE: The Public marker is never a place to deliver to
	if !namesRelays(recipient) {
		return ranges.Empty[Recipient]()
	}

	return ranges.Map(relays, func(relayURL string) Recipient {
		return Recipient{URL: relayURL, Field: FieldRelay}
	})
}

// namesRelays returns TRUE for a Public marker in `to`, the only one that relays receive
func namesRelays(recipient Recipient) bool {
	return recipient.IsPublic() && (recipient.Field == FieldTo)
}

// ExpandCollections replaces each of the application's own collections with its members, one
// level deep, and passes every other recipient through as its URL. A collection found inside a
// collection is dropped. The first error from a collection is handed to onError, and that
// collection yields nothing.
func ExpandCollections(recipients iter.Seq[Recipient], collections Collections, onError func(error)) iter.Seq[string] {

	// RULE: Without Collections, no recipient is a collection
	if collections == nil {
		collections = noCollections{}
	}

	// RULE: Without onError, an error is still reported, and never dropped
	if onError == nil {
		onError = reportCollectionError
	}

	return func(yield func(string) bool) {

		// RULE: A nil sequence is empty
		if recipients == nil {
			return
		}

		for recipient := range recipients {

			for recipientURL := range expandRecipient(recipient.URL, collections, onError) {
				if !yield(recipientURL) {
					return
				}
			}
		}
	}
}

// reportCollectionError reports a collection that could not be read, for a caller that gave
// ExpandCollections no onError
func reportCollectionError(err error) {
	derp.Report(derp.Wrap(err, "hannibal.delivery.ExpandCollections", "Reading collection members"))
}

// expandRecipient yields the members of a collection, or the recipient itself when it is not one.
// A collection that cannot be read is handed to onError, and yields nothing.
func expandRecipient(recipientURL string, collections Collections, onError func(error)) iter.Seq[string] {

	if !collections.IsCollection(recipientURL) {
		return ranges.Values(recipientURL)
	}

	members, err := collections.Members(recipientURL)

	if err != nil {
		onError(err)
		return ranges.Empty[string]()
	}

	// RULE: Expansion goes one level deep, so that no collection can loop back on itself.
	// A collection whose members are nil has none, and Filter yields nothing for it.
	return ranges.Filter(members, func(member string) bool {

		if collections.IsCollection(member) {
			log.Warn().Str("collection", recipientURL).Str("member", member).Msg("hannibal.delivery: dropped a collection nested inside a collection")
			return false
		}

		return true
	})
}

// Deduplicate yields each URL the first time it appears, so that someone who is in several
// collections is sent one copy
func Deduplicate(recipientURLs iter.Seq[string]) iter.Seq[string] {

	return func(yield func(string) bool) {

		// RULE: A nil sequence is empty
		if recipientURLs == nil {
			return
		}

		seen := make(map[string]struct{})

		for recipientURL := range recipientURLs {

			if recipientURL == "" {
				continue
			}

			if _, duplicate := seen[recipientURL]; duplicate {
				continue
			}

			seen[recipientURL] = struct{}{}

			if !yield(recipientURL) {
				return
			}
		}
	}
}

// SkipBlockedHosts drops every recipient whose host is in the list. A recipient who receives
// email passes through, because the list describes ActivityPub hosts.
func SkipBlockedHosts(recipientURLs iter.Seq[string], blocked HostList) iter.Seq[string] {

	// RULE: A nil HostList blocks no host
	if blocked == nil {
		blocked = noHosts{}
	}

	return func(yield func(string) bool) {

		// RULE: A nil sequence is empty
		if recipientURLs == nil {
			return
		}

		for recipientURL := range recipientURLs {

			if !IsEmail(recipientURL) && blocked.Contains(HostOf(recipientURL)) {
				continue
			}

			if !yield(recipientURL) {
				return
			}
		}
	}
}

// Filter yields only the recipients that the application allows. It runs once, after the
// duplicates are gone, so that each recipient is checked a single time.
func Filter(recipientURLs iter.Seq[string], allowed func(recipientURL string) bool) iter.Seq[string] {

	// RULE: A nil test excludes no one, as a Pipeline with no filter does
	if allowed == nil {
		allowed = allowAll
	}

	return func(yield func(string) bool) {

		// RULE: A nil sequence is empty
		if recipientURLs == nil {
			return
		}

		for recipientURL := range recipientURLs {

			if !allowed(recipientURL) {
				continue
			}

			if !yield(recipientURL) {
				return
			}
		}
	}
}
