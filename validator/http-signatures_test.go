package validator

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/EmissarySocial/hannibal/sigs"
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/benpate/derp"
	"github.com/stretchr/testify/require"
)

// TestHTTPSig_NoSignature confirms an unsigned request yields Unknown (the
// validator abstains so other validators in the chain can run).
func TestHTTPSig_NoSignature(t *testing.T) {

	v := NewHTTPSig(func(string) (sigs.PublicKey, error) { return sigs.PublicKey{}, nil })

	request := httptest.NewRequest(http.MethodPost, "https://example.com/inbox", nil)
	activity := streams.NewDocument(map[string]any{})

	require.Equal(t, ResultUnknown, v.Validate(request, &activity))
}

// TestHTTPSig_DefaultKeyFinder confirms that, when no key finder is supplied,
// the validator falls back to its default finder, which loads the signing actor
// from its origin server. Offline, that load fails, so the key cannot be found
// and the validator abstains. This exercises the defaultKeyFinder construction
// and its error path.
func TestHTTPSig_DefaultKeyFinder(t *testing.T) {

	actorID := "https://offline.example.com/users/alice"
	request, _ := signedRequestForActor(t, actorID+"#main-key")

	// Passing nil forces the validator to build and use defaultKeyFinder.
	v := NewHTTPSig(nil)
	activity := actorDocument(actorID)

	require.Equal(t, ResultUnknown, v.Validate(request, &activity))
}

// TestDefaultKeyFinder_UsesANetworkClient verifies that the default finder asks the actor's
// server for the key. A Document made without a client loads nothing, so the finder must give
// its Document a client of its own.
func TestDefaultKeyFinder_UsesANetworkClient(t *testing.T) {

	activity := actorDocument("https://offline.example.com/users/alice")

	_, err := defaultKeyFinder(&activity, streams.NewDefaultClient())("https://offline.example.com/users/alice#main-key")
	require.Error(t, err)

	// The failure comes from the request, and not from a Document that had no client
	locations := make([]string, 0)

	for inner := err; inner != nil; inner = errors.Unwrap(inner) {
		locations = append(locations, derp.Location(inner))
	}

	require.Contains(t, locations, "hannibal.streams.DefaultClient.Load")
	require.NotContains(t, locations, "hannibal.streams.NilClient.Load")
}

// TestDefaultKeyFinder_BareActorURL confirms that the default finder loads the actor of an
// activity that names it as a bare URL and carries no client, which is how a request arrives
// when the router is given none
func TestDefaultKeyFinder_BareActorURL(t *testing.T) {

	actorID := "https://example.com/users/alice"
	keyID := actorID + "#main-key"

	activity := bareActorActivity(t, actorID)

	client := &actorClient{actor: map[string]any{
		"id":   actorID,
		"type": "Person",
		"publicKey": map[string]any{
			"id":           keyID,
			"owner":        actorID,
			"publicKeyPem": "PEM-ENCODED-KEY",
		},
	}}

	key, err := defaultKeyFinder(&activity, client)(keyID)

	require.NoError(t, err)
	require.Equal(t, sigs.PublicKey{PEM: "PEM-ENCODED-KEY", Owner: actorID}, key)
	require.Equal(t, []string{actorID}, client.loaded, "the finder must ask for the actor by its URL")
}

// TestHTTPSig_BareActorWithoutClient confirms that a correctly signed request is Valid when
// its activity names the actor as a bare URL and carries no client
func TestHTTPSig_BareActorWithoutClient(t *testing.T) {

	actorID := "https://example.com/users/alice"
	request, keyFinder := signedRequestForActor(t, actorID+"#main-key")

	v := NewHTTPSig(keyFinder)
	activity := bareActorActivity(t, actorID)

	require.Equal(t, ResultValid, v.Validate(request, &activity))
}

// bareActorActivity returns an activity as router.ReceiveRequest builds one with no client:
// parsed from JSON, with its actor written as a bare URL
func bareActorActivity(t *testing.T, actorID string) streams.Document {
	t.Helper()

	activity, err := streams.ParseDocument([]byte(`{"type":"Create","actor":"` + actorID + `"}`))
	require.NoError(t, err)

	return activity
}

// actorClient is a streams.Client that answers every load with one actor, and records each URL
type actorClient struct {
	actor  map[string]any
	loaded []string
}

// Load returns the actor, whatever URL is asked for
func (client *actorClient) Load(url string, _ ...any) (streams.Document, error) {
	client.loaded = append(client.loaded, url)
	return streams.NewDocument(client.actor), nil
}

// Save implements the streams.Client interface, and stores nothing
func (client *actorClient) Save(streams.Document) error {
	return nil
}

// Delete implements the streams.Client interface, and removes nothing
func (client *actorClient) Delete(string) error {
	return nil
}

// SetRootClient implements the streams.Client interface, and keeps no root
func (client *actorClient) SetRootClient(streams.Client) {}

// TestHTTPSig_KeyNotFound confirms that a signature whose key cannot be found is left to the
// next validator, while a key that was found and does not match is refused
func TestHTTPSig_KeyNotFound(t *testing.T) {

	actorID := "https://example.com/users/alice"
	request, _ := signedRequestForActor(t, actorID+"#main-key")
	activity := actorDocument(actorID)

	gone := NewHTTPSig(func(string) (sigs.PublicKey, error) {
		return sigs.PublicKey{}, derp.Gone("test", "Actor has been deleted")
	})
	require.Equal(t, ResultUnknown, gone.Validate(request, &activity))

	// Another actor's key is found, and the signature does not match it
	otherRequest, otherKey := signedRequestForActor(t, actorID+"#main-key")
	_ = otherRequest
	wrongKey := NewHTTPSig(otherKey)
	request, _ = signedRequestForActor(t, actorID+"#main-key")
	require.Equal(t, ResultInvalid, wrongKey.Validate(request, &activity))
}

// TestHTTPSig_With confirms the copy methods keep what they do not replace
func TestHTTPSig_With(t *testing.T) {

	actorID := "https://example.com/users/alice"
	request, keyFinder := signedRequestForActor(t, actorID+"#main-key")
	activity := actorDocument(actorID)

	failing := func(string) (sigs.PublicKey, error) {
		return sigs.PublicKey{}, derp.Internal("test", "This finder is replaced")
	}

	original := NewHTTPSig(failing, sigs.VerifierIgnoreTimeout())
	replaced := original.WithKeyFinder(keyFinder).WithOptions(sigs.VerifierMaxBodySize(1 << 21))

	require.Equal(t, ResultValid, replaced.Validate(request, &activity))
	require.Len(t, replaced.options, 2)
	require.Len(t, original.options, 1, "the original is unchanged")
}

// TestHTTPSig_Valid confirms a correctly signed request whose signature actor
// matches the activity actor is Valid.
func TestHTTPSig_Valid(t *testing.T) {

	actorID := "https://example.com/users/alice"
	request, keyFinder := signedRequestForActor(t, actorID+"#main-key")

	v := NewHTTPSig(keyFinder)
	activity := actorDocument(actorID)

	require.Equal(t, ResultValid, v.Validate(request, &activity))
}

// TestHTTPSig_ActorMismatch is the key security test: a request with a perfectly
// valid signature, but whose signing actor does NOT match the activity's actor,
// must be rejected. This prevents one actor from forging activities on behalf of
// another.
func TestHTTPSig_ActorMismatch(t *testing.T) {

	// The request is signed by alice...
	request, keyFinder := signedRequestForActor(t, "https://example.com/users/alice#main-key")

	v := NewHTTPSig(keyFinder)

	// ...but the activity claims to be from eve.
	activity := actorDocument("https://example.com/users/eve")

	require.Equal(t, ResultInvalid, v.Validate(request, &activity),
		"a valid signature whose actor does not match the activity actor must be rejected")
}

// TestHTTPSig_BadSignature confirms a tampered signature is rejected.
func TestHTTPSig_BadSignature(t *testing.T) {

	actorID := "https://example.com/users/alice"
	request, keyFinder := signedRequestForActor(t, actorID+"#main-key")

	// Corrupt the signature header after signing.
	signature, err := sigs.ParseSignature(sigs.GetSignature(request))
	require.NoError(t, err)
	signature.Signature[0] ^= 0xFF
	request.Header.Set("Signature", signature.String())

	v := NewHTTPSig(keyFinder)
	activity := actorDocument(actorID)

	require.Equal(t, ResultInvalid, v.Validate(request, &activity))
}

// TestHTTPSig_WrongKey confirms a signature that verifies against a different key
// than the one that signed it is rejected.
func TestHTTPSig_WrongKey(t *testing.T) {

	actorID := "https://example.com/users/alice"
	request, _ := signedRequestForActor(t, actorID+"#main-key")

	// The key finder returns an unrelated key.
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	wrongFinder := func(string) (sigs.PublicKey, error) {
		return sigs.PublicKey{PEM: sigs.EncodePublicPEM(otherKey)}, nil
	}

	v := NewHTTPSig(wrongFinder)
	activity := actorDocument(actorID)

	require.Equal(t, ResultInvalid, v.Validate(request, &activity))
}

// TestHTTPSig_Signature confirms that Signature reports who signed a request and does not
// compare the signer to the activity's actor, which Validate does
func TestHTTPSig_Signature(t *testing.T) {

	const relayID = "https://relay.example.com/actor"

	request, keyFinder := signedRequestForActor(t, relayID+"#main-key")
	v := NewHTTPSig(keyFinder)

	// The activity names another actor, as a post that a relay forwards does
	activity := actorDocument("https://example.com/users/alice")

	signature, result := v.Signature(request)
	require.Equal(t, ResultValid, result)
	require.Equal(t, relayID, signature.ActorID())
	require.Equal(t, ResultInvalid, v.Validate(request, &activity))

	// When the signer is the actor, both agree
	own := actorDocument(relayID)
	_, result = v.Signature(request)
	require.Equal(t, ResultValid, result)
	require.Equal(t, ResultValid, v.Validate(request, &own))

	// A request that cannot be verified names no signer
	failing := func(string) (sigs.PublicKey, error) { return sigs.PublicKey{}, derp.NotFound("test", "Key not found") }
	signature, result = NewHTTPSig(failing).Signature(request)
	require.Equal(t, ResultUnknown, result)
	require.Empty(t, signature.ActorID())
}

// TestHTTPSig_Signature_RequiresKeyFinder confirms that Signature refuses every request when the
// validator has no key finder, because the default finder lets the activity's actor name the signer
func TestHTTPSig_Signature_RequiresKeyFinder(t *testing.T) {

	request, keyFinder := signedRequestForActor(t, "https://relay.example.com/actor#main-key")

	require.False(t, NewHTTPSig(nil).HasKeyFinder())
	require.True(t, NewHTTPSig(keyFinder).HasKeyFinder())

	signature, result := NewHTTPSig(nil).Signature(request)
	require.Equal(t, ResultInvalid, result)
	require.Empty(t, signature.ActorID())
}

// TestHTTPSig_KeyOwner confirms that a key whose ID has no fragment is signed for by the owner
// that its key finder returns, and only when that owner is on the key's own origin
func TestHTTPSig_KeyOwner(t *testing.T) {

	const actorID = "https://gts.example.com/users/alice"
	const keyID = actorID + "/main-key"

	request, keyFinder := signedRequestForActor(t, keyID)
	activity := actorDocument(actorID)

	// ownedBy returns a finder that serves the same key, with the provided owner
	ownedBy := func(finder sigs.PublicKeyFinder, owner string) sigs.PublicKeyFinder {
		return func(keyID string) (sigs.PublicKey, error) {
			publicKey, err := finder(keyID)
			publicKey.Owner = owner
			return publicKey, err
		}
	}

	// With no owner, the signer is the key's own ID, which is no actor
	require.Equal(t, ResultInvalid, NewHTTPSig(keyFinder).Validate(request, &activity))

	// The owner on the key's origin is the signer
	v := NewHTTPSig(ownedBy(keyFinder, actorID))
	signature, result := v.Signature(request)
	require.Equal(t, ResultValid, result)
	require.Equal(t, actorID, signature.ActorID())
	require.Equal(t, ResultValid, v.Validate(request, &activity))

	// An owner on another origin is ignored, so a key cannot sign for an actor elsewhere
	victim := actorDocument("https://victim.example.com/users/bob")
	v = NewHTTPSig(ownedBy(keyFinder, "https://victim.example.com/users/bob"))
	signature, result = v.Signature(request)
	require.Equal(t, ResultValid, result)
	require.Equal(t, keyID, signature.ActorID())
	require.Equal(t, ResultInvalid, v.Validate(request, &victim))

	// A key ID with a fragment names its actor already, so its owner cannot be replaced
	fragmentRequest, fragmentFinder := signedRequestForActor(t, actorID+"#main-key")
	v = NewHTTPSig(ownedBy(fragmentFinder, "https://gts.example.com/users/mallory"))
	signature, result = v.Signature(fragmentRequest)
	require.Equal(t, ResultValid, result)
	require.Equal(t, actorID, signature.ActorID())
}

// TestHTTPSig_KeyOwner_RefreshedKey confirms that the owner comes from the key that verified
// the signature, which after a rotation is the refreshed one
func TestHTTPSig_KeyOwner_RefreshedKey(t *testing.T) {

	const actorID = "https://gts.example.com/users/alice"
	const keyID = actorID + "/main-key"

	request, keyFinder := signedRequestForActor(t, keyID)
	_, staleFinder := signedRequestForActor(t, keyID)

	stale := func(keyID string) (sigs.PublicKey, error) {
		publicKey, err := staleFinder(keyID)
		publicKey.Owner = "https://gts.example.com/users/mallory"
		return publicKey, err
	}

	refreshed := func(keyID string) (sigs.PublicKey, error) {
		publicKey, err := keyFinder(keyID)
		publicKey.Owner = actorID
		return publicKey, err
	}

	signature, result := NewHTTPSig(stale, sigs.WithRefreshKey(refreshed)).Signature(request)
	require.Equal(t, ResultValid, result)
	require.Equal(t, actorID, signature.ActorID())
}

// TestHTTPSig_DefaultKeyFinder_PathKey confirms that the default finder, which reads the key
// from the activity's actor, accepts a key whose ID has no fragment and loads only the actor
func TestHTTPSig_DefaultKeyFinder_PathKey(t *testing.T) {

	const actorID = "https://gts.example.com/users/alice"
	const keyID = actorID + "/main-key"

	request, keyFinder := signedRequestForActor(t, keyID)
	publicKey, err := keyFinder(keyID)
	require.NoError(t, err)

	client := &actorClient{actor: map[string]any{
		"id":   actorID,
		"type": "Person",
		"publicKey": map[string]any{
			"id":           keyID,
			"owner":        actorID,
			"publicKeyPem": publicKey.PEM,
		},
	}}

	activity := bareActorActivity(t, actorID)

	require.Equal(t, ResultValid, NewHTTPSig(nil).WithClient(client).Validate(request, &activity))
	require.Equal(t, []string{actorID}, client.loaded, "the key's own URL is never loaded")

	// An actor on another server cannot claim the key, because it is not on the key's origin
	const otherID = "https://other.example.com/users/mallory"
	other := &actorClient{actor: map[string]any{
		"id":        otherID,
		"type":      "Person",
		"publicKey": client.actor["publicKey"],
	}}

	otherActivity := bareActorActivity(t, otherID)
	require.Equal(t, ResultInvalid, NewHTTPSig(nil).WithClient(other).Validate(request, &otherActivity))
}

// TestHTTPSig_DefaultKeyFinder_KeyAsBareURL confirms that the default finder reads only a key
// that the actor's document embeds. A key listed by its URL is not loaded, so it is not found.
func TestHTTPSig_DefaultKeyFinder_KeyAsBareURL(t *testing.T) {

	const actorID = "https://example.com/users/alice"
	const keyID = "https://example.com/keys/alice"

	request, keyFinder := signedRequestForActor(t, keyID)
	publicKey, err := keyFinder(keyID)
	require.NoError(t, err)

	keyDocument := map[string]any{"id": keyID, "owner": actorID, "publicKeyPem": publicKey.PEM}

	for name, listed := range map[string]any{
		"OneURL":           keyID,
		"ListOfURLs":       []any{"https://example.com/keys/other", keyID},
		"URLAfterAnObject": []any{map[string]any{"id": "https://example.com/keys/other", "publicKeyPem": "OTHER"}, keyID},
	} {
		t.Run(name, func(t *testing.T) {

			client := &urlClient{documents: map[string]map[string]any{
				actorID: {"id": actorID, "type": "Person", "publicKey": listed},
				keyID:   keyDocument,
			}}

			activity := bareActorActivity(t, actorID)

			require.Equal(t, ResultUnknown, NewHTTPSig(nil).WithClient(client).Validate(request, &activity))
			require.Equal(t, []string{actorID}, client.loaded, "the key's own URL is never loaded")
		})
	}

	// An embedded key is still found when it follows a key listed by URL
	client := &urlClient{documents: map[string]map[string]any{
		actorID: {"id": actorID, "type": "Person", "publicKey": []any{"https://example.com/keys/other", keyDocument}},
	}}

	activity := bareActorActivity(t, actorID)

	require.Equal(t, ResultValid, NewHTTPSig(nil).WithClient(client).Validate(request, &activity))
	require.Equal(t, []string{actorID}, client.loaded)
}

// urlClient is a streams.Client that answers each URL with its own document, bound to this
// client, and records every URL it is asked for
type urlClient struct {
	documents map[string]map[string]any
	loaded    []string
}

// Load returns the document for a URL, or NotFound
func (client *urlClient) Load(url string, _ ...any) (streams.Document, error) {

	client.loaded = append(client.loaded, url)

	document, exists := client.documents[url]

	if !exists {
		return streams.NilDocument(), derp.NotFound("test", "Document not found", url)
	}

	return streams.NewDocument(document, streams.WithClient(client)), nil
}

// Save implements the streams.Client interface, and stores nothing
func (client *urlClient) Save(streams.Document) error {
	return nil
}

// Delete implements the streams.Client interface, and removes nothing
func (client *urlClient) Delete(string) error {
	return nil
}

// SetRootClient implements the streams.Client interface, and keeps no root
func (client *urlClient) SetRootClient(streams.Client) {}

// TestHTTPSig_OptionsReachVerifier confirms that options given to NewHTTPSig are actually forwarded
// to sigs.Verify, rather than being accepted and quietly dropped.
func TestHTTPSig_OptionsReachVerifier(t *testing.T) {

	actorID := "https://example.com/users/alice"
	request, keyFinder := signedRequestForActor(t, actorID+"#main-key")

	// VerifierFields demands a header that this request does not sign, so a validator that honors the
	// option must reject a request that it would otherwise accept.
	v := NewHTTPSig(keyFinder, sigs.VerifierFields("(request-target)", "host", "date", "digest", "x-not-signed"))
	activity := actorDocument(actorID)

	require.Equal(t, ResultInvalid, v.Validate(request, &activity))
}

// TestHTTPSig_RefreshKeyRepairsRotation is the whole point of forwarding options: a peer that has
// rotated its key is accepted through the validator, without the caller re-implementing the retry.
func TestHTTPSig_RefreshKeyRepairsRotation(t *testing.T) {

	actorID := "https://example.com/users/alice"
	request, rotatedFinder := signedRequestForActor(t, actorID+"#main-key")

	// The primary finder is holding a stale key, as a cache would be after the peer rotated
	staleKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	staleFinder := func(string) (sigs.PublicKey, error) {
		return sigs.PublicKey{PEM: sigs.EncodePublicPEM(staleKey)}, nil
	}

	v := NewHTTPSig(staleFinder, sigs.WithRefreshKey(rotatedFinder))
	activity := actorDocument(actorID)

	require.Equal(t, ResultValid, v.Validate(request, &activity))
}

// TestHTTPSig_RefreshKeyStillChecksActor confirms the two rules compose in the right order: a
// refreshed key gets a signature verified, and the actor-match rule then rejects it anyway.
func TestHTTPSig_RefreshKeyStillChecksActor(t *testing.T) {

	// This is the rule that Emissary had to duplicate while the retry lived downstream. A refresh
	// that skipped it would let alice's rotated key authenticate an activity attributed to eve.
	request, rotatedFinder := signedRequestForActor(t, "https://example.com/users/alice#main-key")

	staleKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	staleFinder := func(string) (sigs.PublicKey, error) {
		return sigs.PublicKey{PEM: sigs.EncodePublicPEM(staleKey)}, nil
	}

	v := NewHTTPSig(staleFinder, sigs.WithRefreshKey(rotatedFinder))
	activity := actorDocument("https://example.com/users/eve")

	require.Equal(t, ResultInvalid, v.Validate(request, &activity))
}

// signedRequestForActor builds and signs a POST request, returning the request
// and a key finder that serves the signing key. keyID is the public key ID used
// as the signature's keyID (and therefore its ActorID once the fragment is
// stripped).
func signedRequestForActor(t *testing.T, keyID string) (*http.Request, sigs.PublicKeyFinder) {
	t.Helper()

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	request := httptest.NewRequest(http.MethodPost, "https://example.com/inbox",
		bytes.NewReader([]byte(`{"hello":"world"}`)))

	// Sign supplies the "Date" header itself when it is absent.
	require.NoError(t, sigs.Sign(request, keyID, privateKey))

	keyFinder := func(_ string) (sigs.PublicKey, error) {
		return sigs.PublicKey{PEM: sigs.EncodePublicPEM(privateKey)}, nil
	}

	return request, keyFinder
}

// TestChain_DeleteFromADeletedAccount confirms the case both validators exist for: a signed
// Delete whose key is gone is decided by whether the object is gone
func TestChain_DeleteFromADeletedAccount(t *testing.T) {

	// The account's server answers 410 for everything
	server, _ := serveDeleteTarget(t, http.StatusGone, "")
	actorID := server.URL + "/users/alice"

	request, _ := signedRequestForActor(t, actorID+"#main-key")

	keyGone := NewHTTPSig(func(string) (sigs.PublicKey, error) {
		return sigs.PublicKey{}, derp.Gone("test", "Actor has been deleted")
	})

	activity := streams.NewDocument(map[string]any{"type": "Delete", "actor": actorID, "object": actorID})

	require.Equal(t, ResultUnknown, keyGone.Validate(request, &activity))
	require.Equal(t, ResultValid, DeletedObject{allowPrivateIPs: true}.Validate(request, &activity))

	// The object's own server decides, whoever the activity names as its actor
	elsewhere := streams.NewDocument(map[string]any{"type": "Delete", "actor": "https://other.example/users/mallory", "object": actorID})

	require.Equal(t, ResultUnknown, keyGone.Validate(request, &elsewhere))
	require.Equal(t, ResultValid, DeletedObject{allowPrivateIPs: true}.Validate(request, &elsewhere))
}

// TestHTTPSig_MissingArguments confirms that a nil request or a nil activity is refused, with or
// without a key finder, instead of being verified
func TestHTTPSig_MissingArguments(t *testing.T) {

	const actorID = "https://example.com/users/alice"

	request, keyFinder := signedRequestForActor(t, actorID+"#main-key")
	activity := actorDocument(actorID)

	for name, v := range map[string]HTTPSig{"key finder": NewHTTPSig(keyFinder), "default key finder": NewHTTPSig(nil)} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, ResultInvalid, v.Validate(nil, &activity), "nil request")
			require.Equal(t, ResultInvalid, v.Validate(request, nil), "nil activity")
			require.Equal(t, ResultInvalid, v.Validate(nil, nil), "nil request and activity")

			signature, result := v.Signature(nil)
			require.Equal(t, ResultInvalid, result, "signature of a nil request")
			require.Empty(t, signature.ActorID())
		})
	}
}

// TestDefaultKeyFinder_ActorClaimsAnotherID confirms that the default finder refuses an actor
// document whose ID is not the URL it was loaded from
func TestDefaultKeyFinder_ActorClaimsAnotherID(t *testing.T) {

	actorID := "https://example.com/users/alice"
	keyID := actorID + "#main-key"

	activity := bareActorActivity(t, actorID)

	client := &actorClient{actor: map[string]any{
		"id":   "https://other.com/users/mallory",
		"type": "Person",
		"publicKey": map[string]any{
			"id":           keyID,
			"publicKeyPem": "PEM-ENCODED-KEY",
		},
	}}

	key, err := defaultKeyFinder(&activity, client)(keyID)

	require.Error(t, err)
	require.Empty(t, key.PEM)
}

// TestHTTPSig_EmptyActor confirms that an activity with no actor is refused, even when the
// signature's key ID names no actor either
func TestHTTPSig_EmptyActor(t *testing.T) {

	request, keyFinder := signedRequestForActor(t, "#main-key")

	v := NewHTTPSig(keyFinder)
	activity := streams.NewDocument(map[string]any{"type": "Create"})

	require.Equal(t, ResultInvalid, v.Validate(request, &activity))
}
