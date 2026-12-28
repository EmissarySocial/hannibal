package clients

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/EmissarySocial/hannibal/proof"
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/benpate/rosetta/mapof"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockInnerClient is a streams.Client whose Load returns a scripted document (or
// error) and records the arguments it was called with. It also records calls to
// the delegate methods.
type mockInnerClient struct {
	loadResult    streams.Document
	loadErr       error
	lastLoadURL   string
	lastLoadOpts  []any
	savedDocument streams.Document
	deletedID     string
	rootClientSet bool
}

// Load records the URL and options it was called with, then returns the scripted document and error
func (c *mockInnerClient) Load(url string, options ...any) (streams.Document, error) {
	c.lastLoadURL = url
	c.lastLoadOpts = options
	return c.loadResult, c.loadErr
}

// Save records the document it was given
func (c *mockInnerClient) Save(document streams.Document) error {
	c.savedDocument = document
	return nil
}

// Delete records the document ID it was given
func (c *mockInnerClient) Delete(documentID string) error {
	c.deletedID = documentID
	return nil
}

// SetRootClient records that it was called, ignoring the client it was given
func (c *mockInnerClient) SetRootClient(streams.Client) {
	c.rootClientSet = true
}

// TestHashLookup_NoHash confirms a URL without a fragment is passed straight
// through to the inner client, with options spread intact.
func TestHashLookup_NoHash(t *testing.T) {

	inner := &mockInnerClient{
		loadResult: streams.NewDocument(map[string]any{vocab.PropertyID: "https://example.com/actor"}),
	}
	client := NewHashLookup(inner)

	result, err := client.Load("https://example.com/actor", "opt1", "opt2")
	require.NoError(t, err)

	assert.Equal(t, "https://example.com/actor", inner.lastLoadURL)
	assert.Equal(t, "https://example.com/actor", result.ID())

	// Options must pass through individually (spread), not nested.
	assert.Equal(t, []any{"opt1", "opt2"}, inner.lastLoadOpts)
}

// TestHashLookup_OptionsSpread is the regression guard for the variadic-spread
// bug: on a HASH-url lookup, the base-document Load must receive each option
// individually, not a single nested slice.
func TestHashLookup_OptionsSpread(t *testing.T) {

	inner := &mockInnerClient{
		loadResult: streams.NewDocument(map[string]any{
			vocab.PropertyPublicKey: map[string]any{
				vocab.PropertyID: "https://example.com/actor#main-key",
			},
		}),
	}
	client := NewHashLookup(inner)

	_, _ = client.Load("https://example.com/actor#main-key", "opt1", "opt2")

	// The inner client must be loaded with the BASE url and the spread options.
	assert.Equal(t, "https://example.com/actor", inner.lastLoadURL)
	assert.Equal(t, []any{"opt1", "opt2"}, inner.lastLoadOpts,
		"options must be spread, not wrapped in a nested slice")
}

// TestHashLookup_FindInProperty confirms the fragment is resolved to a top-level
// property whose ID matches the full URL.
func TestHashLookup_FindInProperty(t *testing.T) {

	fullURL := "https://example.com/actor#main-key"
	inner := &mockInnerClient{
		loadResult: streams.NewDocument(map[string]any{
			vocab.PropertyID: "https://example.com/actor",
			vocab.PropertyPublicKey: map[string]any{
				vocab.PropertyID:           fullURL,
				vocab.PropertyPublicKeyPEM: "PEM-DATA",
			},
		}),
	}
	client := NewHashLookup(inner)

	result, err := client.Load(fullURL)
	require.NoError(t, err)
	assert.Equal(t, fullURL, result.ID())
	assert.Equal(t, "PEM-DATA", result.PublicKeyPEM())
}

// TestHashLookup_FindInArray confirms the fragment is resolved when the matching
// object lives inside an array-valued property.
func TestHashLookup_FindInArray(t *testing.T) {

	fullURL := "https://example.com/actor#key-2"
	inner := &mockInnerClient{
		loadResult: streams.NewDocument(map[string]any{
			vocab.PropertyID: "https://example.com/actor",
			vocab.PropertyPublicKey: []any{
				map[string]any{vocab.PropertyID: "https://example.com/actor#key-1"},
				map[string]any{vocab.PropertyID: fullURL, vocab.PropertyPublicKeyPEM: "SECOND"},
			},
		}),
	}
	client := NewHashLookup(inner)

	result, err := client.Load(fullURL)
	require.NoError(t, err)
	assert.Equal(t, fullURL, result.ID())
	assert.Equal(t, "SECOND", result.PublicKeyPEM())
}

// TestHashLookup_NotFound confirms a fragment with no matching sub-object returns
// a NotFound error.
func TestHashLookup_NotFound(t *testing.T) {

	inner := &mockInnerClient{
		loadResult: streams.NewDocument(map[string]any{
			vocab.PropertyID:   "https://example.com/actor",
			vocab.PropertyName: "Alice",
		}),
	}
	client := NewHashLookup(inner)

	result, err := client.Load("https://example.com/actor#missing-key")
	require.Error(t, err)
	assert.True(t, derp.IsNotFound(err))
	assert.True(t, result.IsNil())
}

// TestHashLookup_InnerError confirms an error loading the base document is
// propagated.
func TestHashLookup_InnerError(t *testing.T) {

	innerErr := errors.New("network failure")
	inner := &mockInnerClient{
		loadErr: innerErr,
	}
	client := NewHashLookup(inner)

	_, err := client.Load("https://example.com/actor#main-key")
	require.Error(t, err)
	assert.ErrorIs(t, err, innerErr)
}

// TestHashLookup_Delegates confirms Save, Delete, and SetRootClient pass through
// to the inner client (so HashLookup is a transparent streams.Client wrapper).
func TestHashLookup_Delegates(t *testing.T) {

	inner := &mockInnerClient{}
	client := NewHashLookup(inner)

	document := streams.NewDocument(map[string]any{vocab.PropertyID: "https://example.com/1"})
	require.NoError(t, client.Save(document))
	assert.Equal(t, "https://example.com/1", inner.savedDocument.ID())

	require.NoError(t, client.Delete("https://example.com/2"))
	assert.Equal(t, "https://example.com/2", inner.deletedID)

	client.SetRootClient(client)
	assert.True(t, inner.rootClientSet)
}

// lookupAttempts is how many times a test repeats a lookup, so that a result that depends on
// the random order of a map's keys cannot pass by luck
const lookupAttempts = 200

// rootedClient is a streams.Client that serves fixed documents, each bound to the root client
type rootedClient struct {
	documents map[string]map[string]any
	root      streams.Client
}

// Load returns the document stored under the URL, and a Not Found error for any other
func (client *rootedClient) Load(url string, _ ...any) (streams.Document, error) {

	value, exists := client.documents[url]

	if !exists {
		return streams.NilDocument(), derp.NotFound("test", "Document not found", url)
	}

	return streams.NewDocument(value, streams.WithClient(client.root)), nil
}

// Save implements streams.Client, and does nothing
func (client *rootedClient) Save(streams.Document) error { return nil }

// Delete implements streams.Client, and does nothing
func (client *rootedClient) Delete(string) error { return nil }

// SetRootClient records the client that loaded documents are bound to
func (client *rootedClient) SetRootClient(rootClient streams.Client) {
	client.root = rootClient
}

// controllerDocument returns an actor that defines one key as an object, and names it by URL
// in two other properties
func controllerDocument(actorID string, key map[string]any) map[string]any {

	keyID, _ := key[vocab.PropertyID].(string)

	return map[string]any{
		vocab.PropertyID:              actorID,
		"verificationMethod":          []any{key},
		vocab.PropertyAssertionMethod: []any{keyID},
		"authentication":              []any{keyID},
	}
}

// TestHashLookup_ObjectNotReference confirms that a fragment resolves to the object that carries
// the id, and never to a string that names it, whatever order the properties are read in
func TestHashLookup_ObjectNotReference(t *testing.T) {

	const actorID = "https://example.com/actor"
	const keyID = actorID + "#key"

	key := map[string]any{vocab.PropertyID: keyID, vocab.PropertyType: vocab.SecurityTypeMultikey}
	inner := &mockInnerClient{loadResult: streams.NewDocument(controllerDocument(actorID, key))}
	client := NewHashLookup(inner)

	for range lookupAttempts {
		result, err := client.Load(keyID)
		require.NoError(t, err)
		require.True(t, result.IsMap(), "a reference string was returned in place of the key")
		require.Equal(t, keyID, result.ID())
		require.Equal(t, vocab.SecurityTypeMultikey, result.Get(vocab.PropertyType).UnsafeStringStrict())
	}
}

// TestHashLookup_OnlyReferences confirms that a fragment the document names only by URL is
// not found
func TestHashLookup_OnlyReferences(t *testing.T) {

	const keyID = "https://example.com/actor#key"

	inner := &mockInnerClient{loadResult: streams.NewDocument(map[string]any{
		vocab.PropertyID:              "https://example.com/actor",
		vocab.PropertyAssertionMethod: []any{keyID},
		"authentication":              keyID,
	})}

	result, err := NewHashLookup(inner).Load(keyID)
	require.True(t, derp.IsNotFound(err))
	require.True(t, result.IsNil())
}

// TestHashLookup_OneObjectFromList confirms that a match inside a list is returned alone,
// without the items that follow it
func TestHashLookup_OneObjectFromList(t *testing.T) {

	const keyID = "https://example.com/actor#key"

	inner := &mockInnerClient{loadResult: streams.NewDocument(map[string]any{
		vocab.PropertyID: "https://example.com/actor",
		vocab.PropertyAssertionMethod: []any{
			map[string]any{vocab.PropertyID: keyID, vocab.PropertyName: "wanted"},
			map[string]any{vocab.PropertyID: "https://example.com/actor#other", vocab.PropertyName: "unrelated"},
		},
	})}
	client := NewHashLookup(inner)

	for range lookupAttempts {
		result, err := client.Load(keyID)
		require.NoError(t, err)
		require.True(t, result.IsMap())
		require.False(t, result.IsSlice())
		require.Equal(t, 1, result.Len())
		require.True(t, result.Tail().IsNil())
		require.Equal(t, map[string]any{vocab.PropertyID: keyID, vocab.PropertyName: "wanted"}, result.Value())
	}
}

// TestHashLookup_DocumentsOwnID confirms that a document whose own id carries the fragment is
// returned whole
func TestHashLookup_DocumentsOwnID(t *testing.T) {

	const documentID = "https://example.com/card#me"

	for _, idProperty := range []string{vocab.PropertyID, vocab.PropertyID_Alternate} {

		inner := &mockInnerClient{loadResult: streams.NewDocument(map[string]any{
			idProperty:         documentID,
			vocab.PropertyType: vocab.ActorTypePerson,
			vocab.PropertyName: "Alice",
		})}
		client := NewHashLookup(inner)

		for range lookupAttempts {
			result, err := client.Load(documentID)
			require.NoError(t, err)
			require.True(t, result.IsMap(), "the id string was returned in place of the document")
			require.Equal(t, documentID, result.ID())
			require.Equal(t, "Alice", result.Name())
			require.Equal(t, "https://example.com/card", inner.lastLoadURL)
		}
	}
}

// TestHashLookup_SameAnswerEveryTime confirms that two objects sharing an id resolve to the
// same one on every lookup
func TestHashLookup_SameAnswerEveryTime(t *testing.T) {

	const keyID = "https://example.com/actor#key"

	inner := &mockInnerClient{loadResult: streams.NewDocument(map[string]any{
		vocab.PropertyID:              "https://example.com/actor",
		vocab.PropertyAssertionMethod: map[string]any{vocab.PropertyID: keyID, vocab.PropertyName: "first"},
		vocab.PropertyPublicKey:       map[string]any{vocab.PropertyID: keyID, vocab.PropertyName: "second"},
	})}
	client := NewHashLookup(inner)

	for range lookupAttempts {
		result, err := client.Load(keyID)
		require.NoError(t, err)
		require.Equal(t, "first", result.Name())
	}
}

// TestHashLookup_NotFound_NamesNoDocument confirms that the error for a missing fragment names
// the URL, and holds nothing from the document that was searched
func TestHashLookup_NotFound_NamesNoDocument(t *testing.T) {

	const marker = "MARKER-FROM-THE-REMOTE-DOCUMENT"

	inner := &mockInnerClient{loadResult: streams.NewDocument(map[string]any{
		vocab.PropertyID:      "https://example.com/actor",
		vocab.PropertySummary: marker,
	})}

	_, err := NewHashLookup(inner).Load("https://example.com/actor#missing-key")
	require.True(t, derp.IsNotFound(err))

	serialized, marshalErr := json.Marshal(err)
	require.NoError(t, marshalErr)
	require.NotContains(t, string(serialized), marker)
	require.NotContains(t, err.Error(), marker)
	require.Contains(t, string(serialized), "https://example.com/actor")
	require.Contains(t, string(serialized), "missing-key")
}

// TestHashLookup_InnerError_IsWrapped confirms that a failed load of the base document reports
// this client's location, and keeps the inner error and its code
func TestHashLookup_InnerError_IsWrapped(t *testing.T) {

	inner := &mockInnerClient{loadErr: derp.Gone("test", "Actor was deleted")}

	_, err := NewHashLookup(inner).Load("https://example.com/actor#main-key")
	require.Error(t, err)
	require.Equal(t, 410, derp.ErrorCode(err))

	serialized, marshalErr := json.Marshal(err)
	require.NoError(t, marshalErr)
	require.Contains(t, string(serialized), "hannibal.clients.HashLookup.Load")
	require.Contains(t, string(serialized), "Actor was deleted")
}

// TestHashLookup_VerifiesProof confirms that a proof verifies on every attempt when the actor
// lists its key by URL beside the object that defines it
func TestHashLookup_VerifiesProof(t *testing.T) {

	const actorID = "https://example.com/actor"
	const keyID = actorID + "#key"

	publicKey, privateKey, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)

	note := mapof.Any{
		vocab.PropertyID:           "https://example.com/notes/1",
		vocab.PropertyType:         vocab.ObjectTypeNote,
		vocab.PropertyAttributedTo: actorID,
	}

	signed, err := proof.Sign(note, keyID, privateKey, time.Now())
	require.NoError(t, err)

	key := map[string]any{
		vocab.PropertyID:                 keyID,
		vocab.PropertyType:               vocab.SecurityTypeMultikey,
		vocab.PropertyController:         actorID,
		vocab.PropertyPublicKeyMultibase: proof.EncodeEd25519PublicKey(publicKey),
	}

	inner := &rootedClient{documents: map[string]map[string]any{actorID: controllerDocument(actorID, key)}}
	client := NewHashLookup(inner)
	inner.SetRootClient(client)

	for range lookupAttempts {
		signerID, err := proof.Verify(streams.NewDocument(map[string]any(signed), streams.WithClient(client)))
		require.NoError(t, err)
		require.Equal(t, actorID, signerID)
	}
}

// TestHashLookup_NilInnerClient confirms that a HashLookup with no inner client returns
// errors instead of panicking, whether it was built by NewHashLookup(nil) or as a zero value.
func TestHashLookup_NilInnerClient(t *testing.T) {

	clients := map[string]HashLookup{
		"NewHashLookup(nil)": NewHashLookup(nil),
		"zero value":         {},
	}

	for name, client := range clients {
		t.Run(name, func(t *testing.T) {

			result, err := client.Load("https://example.com/actor")
			require.True(t, derp.IsInternal(err), "load without a hash")
			require.True(t, result.IsNil())

			result, err = client.Load("https://example.com/actor#main-key")
			require.True(t, derp.IsInternal(err), "load with a hash")
			require.True(t, result.IsNil())

			err = client.Save(streams.NewDocument(map[string]any{vocab.PropertyID: "https://example.com/actor"}))
			require.True(t, derp.IsInternal(err), "save")

			err = client.Delete("https://example.com/actor")
			require.True(t, derp.IsInternal(err), "delete")

			// SetRootClient has nothing to pass the root to, and does nothing
			client.SetRootClient(client)
		})
	}
}
