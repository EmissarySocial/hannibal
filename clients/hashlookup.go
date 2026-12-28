package clients

import (
	"slices"
	"strings"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/benpate/derp"
)

// HashLookup is a streams.Client wrapper that searches for hash values in a document.
type HashLookup struct {
	innerClient streams.Client
}

// NewHashLookup creates a fully initialized Client object
func NewHashLookup(innerClient streams.Client) HashLookup {
	return HashLookup{
		innerClient: innerClient,
	}
}

// Load retrieves a document from the underlying innerClient, then searches for hash values
// inside it (if required)
func (client HashLookup) Load(url string, options ...any) (streams.Document, error) {

	const location = "hannibal.clients.HashLookup.Load"

	// RULE: A HashLookup made without an inner client has nothing to load from
	if client.innerClient == nil {
		return streams.NilDocument(), derp.Internal(location, "HashLookup has no inner client", url)
	}

	// Try to find a hash in the URL
	baseURL, hash, found := strings.Cut(url, "#")

	// If there is no hash, then proceed as is.
	if !found {
		return client.innerClient.Load(url, options...)
	}

	// Otherwise, try to load the baseURL and find the hash inside that document.
	// Spread options... so they pass through individually; passing the slice
	// as one argument would nest it and silently drop caller options.
	result, err := client.innerClient.Load(baseURL, options...)

	if err != nil {
		return result, derp.Wrap(err, location, "Loading base document", baseURL)
	}

	// A document whose own id is the full URL is the answer, whole
	if result.IsMap() && (result.ID() == url) {
		return result, nil
	}

	// Search the top-level properties (not recursive), and the lists they hold, in sorted
	// order so that every lookup of one document gives the same answer
	keys := result.MapKeys()
	slices.Sort(keys)

	for _, key := range keys {
		for property := range result.Get(key).Range() {

			// RULE: Only an object. A string that equals the URL is a reference to the
			// thing being looked for, not the thing itself.
			if !property.IsMap() {
				continue
			}

			if property.ID() == url {
				return property, nil
			}
		}
	}

	// These aren't the droids you're looking for
	return streams.NilDocument(), derp.NotFound(location, "Hash value not found in document", baseURL, hash)
}

// Save stores the Document in the underlying cache.
func (client HashLookup) Save(document streams.Document) error {

	const location = "hannibal.clients.HashLookup.Save"

	// RULE: A HashLookup made without an inner client has nothing to save to
	if client.innerClient == nil {
		return derp.Internal(location, "HashLookup has no inner client")
	}

	return client.innerClient.Save(document)
}

// Delete removes a document from the underlying client's cache.
func (client HashLookup) Delete(documentID string) error {

	const location = "hannibal.clients.HashLookup.Delete"

	// RULE: A HashLookup made without an inner client has nothing to delete from
	if client.innerClient == nil {
		return derp.Internal(location, "HashLookup has no inner client", documentID)
	}

	return client.innerClient.Delete(documentID)
}

// SetRootClient passes the top-level client down to the underlying client, so
// stacked clients that make recursive calls resolve through the whole chain.
func (client HashLookup) SetRootClient(rootClient streams.Client) {
	if client.innerClient != nil {
		client.innerClient.SetRootClient(rootClient)
	}
}

// Verify that HashLookup satisfies the streams.Client interface.
var _ streams.Client = HashLookup{}
