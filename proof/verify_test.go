package proof

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/benpate/derp"
	"github.com/benpate/hannibal/streams"
	"github.com/benpate/hannibal/vocab"
	"github.com/benpate/rosetta/mapof"
	"github.com/benpate/uri"
	"github.com/stretchr/testify/require"
)

// testActorID is the actor these tests sign for. The vector's own host, server.example, is not
// one that a Document will load from.
const testActorID = "https://example.com/users/alice"

// testKeyID is the URL of that actor's key
const testKeyID = testActorID + "#ed25519-key"

// testDocument is the vector's document, moved to a host that loads
var testDocument = strings.ReplaceAll(vectorDocument, "https://server.example/", "https://example.com/")

// testActors is a streams.Client that serves fixed documents and records every URL it is asked for
type testActors struct {
	actors map[string]mapof.Any
	err    error
	calls  []string
}

// Load returns the document stored under the URL, and a Not Found error for any other
func (client *testActors) Load(url string, _ ...any) (streams.Document, error) {

	client.calls = append(client.calls, url)

	if client.err != nil {
		return streams.NilDocument(), client.err
	}

	value, exists := client.actors[url]

	if !exists {
		return streams.NilDocument(), derp.NotFound("test", "Document not found")
	}

	return streams.NewDocument(map[string]any(value), streams.WithClient(client)), nil
}

// SetRootClient implements streams.Client, and does nothing
func (client *testActors) SetRootClient(streams.Client) {}

// Save implements streams.Client, and does nothing
func (client *testActors) Save(streams.Document) error { return nil }

// Delete implements streams.Client, and does nothing
func (client *testActors) Delete(string) error { return nil }

// received returns the map as the Document an inbox holds, which loads through the client
func (client *testActors) received(value mapof.Any) streams.Document {
	return streams.NewDocument(map[string]any(value), streams.WithClient(client))
}

// testMultikey returns a Multikey document for the actor
func testMultikey(actorID string, keyID string, publicKey ed25519.PublicKey) map[string]any {
	return map[string]any{
		vocab.PropertyID:                 keyID,
		vocab.PropertyType:               vocab.SecurityTypeMultikey,
		vocab.PropertyController:         actorID,
		vocab.PropertyPublicKeyMultibase: EncodeEd25519PublicKey(publicKey),
	}
}

// testActor returns an actor document that publishes one Multikey
func testActor(actorID string, keyID string, publicKey ed25519.PublicKey) mapof.Any {
	return mapof.Any{
		vocab.PropertyID:              actorID,
		vocab.PropertyType:            "Person",
		vocab.PropertyAssertionMethod: []any{testMultikey(actorID, keyID, publicKey)},
	}
}

// testClient returns a client that serves the test actor, with the vector's key
func testClient(t *testing.T) *testActors {

	t.Helper()

	publicKey, isEd25519 := testPrivateKey(t).Public().(ed25519.PublicKey)
	require.True(t, isEd25519)

	return &testActors{actors: map[string]mapof.Any{
		testActorID: testActor(testActorID, testKeyID, publicKey),
	}}
}

// testSigned returns the test document with a proof, as a receiving server reads it
func testSigned(t *testing.T) mapof.Any {

	t.Helper()

	signed, err := Sign(parseDocument(t, testDocument), testKeyID, testPrivateKey(t), vectorTime(t))
	require.NoError(t, err)

	return roundTrip(t, signed)
}

// signWith returns the document with a proof made from exactly these options, so a test can
// carry a genuine signature over options that Sign would never write
func signWith(t *testing.T, document mapof.Any, options mapof.Any, privateKey ed25519.PrivateKey) mapof.Any {

	t.Helper()

	hash, err := hashData(options, document)
	require.NoError(t, err)

	options[vocab.PropertyProofValue] = encodeMultibase(ed25519.Sign(privateKey, hash))

	result := withoutKey(document, vocab.PropertyProof)
	result[vocab.PropertyProof] = options

	return roundTrip(t, mapof.Any(result))
}

// testOptions returns the proof options that Sign writes for the test document
func testOptions() mapof.Any {
	return mapof.Any{
		vocab.AtContext:                  []any{vocab.ContextTypeActivityStreams, vocab.ContextTypeDataIntegrity},
		vocab.PropertyType:               vocab.SecurityTypeDataIntegrityProof,
		vocab.PropertyCryptosuite:        CryptosuiteEdDSAJCS2022,
		vocab.PropertyVerificationMethod: testKeyID,
		vocab.PropertyProofPurpose:       vocab.PropertyAssertionMethod,
		vocab.PropertyCreated:            vectorCreated,
	}
}

// TestVerifySignature_FEP8b32Vector confirms that the signed document FEP-8b32 publishes verifies
// with the key its actor publishes. Its host is not a loadable one, so Verify itself cannot run here.
func TestVerifySignature_FEP8b32Vector(t *testing.T) {

	signed := parseDocument(t, vectorDocument)
	options := mapof.Any{
		vocab.AtContext:                  []any{vocab.ContextTypeActivityStreams, vocab.ContextTypeDataIntegrity},
		vocab.PropertyType:               vocab.SecurityTypeDataIntegrityProof,
		vocab.PropertyCryptosuite:        CryptosuiteEdDSAJCS2022,
		vocab.PropertyVerificationMethod: vectorKeyID,
		vocab.PropertyProofPurpose:       vocab.PropertyAssertionMethod,
		vocab.PropertyCreated:            vectorCreated,
		vocab.PropertyProofValue:         vectorProofValue,
	}
	signed[vocab.PropertyProof] = map[string]any(options)

	actor := streams.NewDocument(map[string]any{
		vocab.PropertyID: "https://server.example/users/alice",
		vocab.PropertyAssertionMethod: []any{map[string]any{
			vocab.PropertyID:                 vectorKeyID,
			vocab.PropertyType:               vocab.SecurityTypeMultikey,
			vocab.PropertyController:         "https://server.example/users/alice",
			vocab.PropertyPublicKeyMultibase: vectorPublicKey,
		}},
	})

	publicKey, err := FindEd25519PublicKey(actor, vectorKeyID)
	require.NoError(t, err)
	require.NoError(t, VerifySignature(streams.NewDocument(map[string]any(signed)), publicKey, time.Now()))

	// Any change to the document breaks it
	signed[vocab.PropertyID] = "https://server.example/activities/2"
	require.Error(t, VerifySignature(streams.NewDocument(map[string]any(signed)), publicKey, time.Now()))
}

// TestVerify confirms that Verify loads the actor once, and returns its ID
func TestVerify(t *testing.T) {

	actors := testClient(t)

	signerID, err := Verify(actors.received(testSigned(t)))
	require.NoError(t, err)
	require.Equal(t, testActorID, signerID)
	require.Equal(t, []string{testActorID}, actors.calls)
}

// TestVerify_WhatSignWrites confirms that Verify accepts a document from Sign, both as Sign
// returns it and as a receiving server reads it from the wire
func TestVerify_WhatSignWrites(t *testing.T) {

	signed, err := Sign(parseDocument(t, testDocument), testKeyID, testPrivateKey(t), time.Now())
	require.NoError(t, err)

	for name, document := range map[string]mapof.Any{"Direct": signed, "Received": roundTrip(t, signed)} {
		t.Run(name, func(t *testing.T) {
			signerID, err := Verify(testClient(t).received(document))
			require.NoError(t, err)
			require.Equal(t, testActorID, signerID)

			// And the independent verifier agrees
			publicKey, _ := testPrivateKey(t).Public().(ed25519.PublicKey)
			require.True(t, verifyProof(roundTrip(t, document), publicKey))
		})
	}
}

// TestVerify_Shapes confirms the forms of actor, proof, and key list that Verify reads
func TestVerify_Shapes(t *testing.T) {

	const keyURL = "https://example.com/keys/1"

	privateKey := testPrivateKey(t)
	publicKey, _ := privateKey.Public().(ed25519.PublicKey)

	object := mapof.Any{
		vocab.AtContext:            vocab.ContextTypeActivityStreams,
		vocab.PropertyID:           "https://example.com/objects/1",
		vocab.PropertyType:         "Note",
		vocab.PropertyAttributedTo: testActorID,
		vocab.PropertyContent:      "Hello world",
	}

	cases := map[string]func() (mapof.Any, *testActors){
		"ObjectAttributedTo": func() (mapof.Any, *testActors) {
			signed, err := Sign(object, testKeyID, privateKey, time.Now())
			require.NoError(t, err)
			return roundTrip(t, signed), testClient(t)
		},
		"ActorAsObject": func() (mapof.Any, *testActors) {
			document := parseDocument(t, testDocument)
			document[vocab.PropertyActor] = map[string]any{vocab.PropertyID: testActorID, vocab.PropertyType: "Person"}
			signed, err := Sign(document, testKeyID, privateKey, time.Now())
			require.NoError(t, err)
			return roundTrip(t, signed), testClient(t)
		},
		"ActorAsListOfOne": func() (mapof.Any, *testActors) {
			document := parseDocument(t, testDocument)
			document[vocab.PropertyActor] = []any{testActorID}
			signed, err := Sign(document, testKeyID, privateKey, time.Now())
			require.NoError(t, err)
			return roundTrip(t, signed), testClient(t)
		},
		"ProofAsListOfOne": func() (mapof.Any, *testActors) {
			signed := testSigned(t)
			signed[vocab.PropertyProof] = []any{signed[vocab.PropertyProof]}
			return signed, testClient(t)
		},
		"KeyAsSingleObject": func() (mapof.Any, *testActors) {
			actors := testClient(t)
			actor := actors.actors[testActorID]
			actor[vocab.PropertyAssertionMethod] = testMultikey(testActorID, testKeyID, publicKey)
			return testSigned(t), actors
		},
		"KeyAmongOthers": func() (mapof.Any, *testActors) {
			actors := testClient(t)
			actor := actors.actors[testActorID]
			others := []any{"https://example.com/users/alice#by-url", 7, nil, map[string]any{vocab.PropertyID: testActorID + "#other"}}
			actor[vocab.PropertyAssertionMethod] = append(others, testMultikey(testActorID, testKeyID, publicKey))
			return testSigned(t), actors
		},
		"KeyListedByURL": func() (mapof.Any, *testActors) {
			actors := testClient(t)
			others := []any{"https://example.com/keys/2", "https://example.com/keys/3"}
			actors.actors[testActorID][vocab.PropertyAssertionMethod] = append(others, keyURL)
			actors.actors[keyURL] = testMultikey(testActorID, keyURL, publicKey)

			options := testOptions()
			options[vocab.PropertyVerificationMethod] = keyURL
			return signWith(t, parseDocument(t, testDocument), options, privateKey), actors
		},
		"KeyEmbeddedWithAnotherPath": func() (mapof.Any, *testActors) {
			actors := testClient(t)
			actors.actors[testActorID][vocab.PropertyAssertionMethod] = testMultikey(testActorID, keyURL, publicKey)

			options := testOptions()
			options[vocab.PropertyVerificationMethod] = keyURL
			return signWith(t, parseDocument(t, testDocument), options, privateKey), actors
		},
		"ActorAndAttributedToAgree": func() (mapof.Any, *testActors) {
			document := parseDocument(t, testDocument)
			document[vocab.PropertyAttributedTo] = map[string]any{vocab.PropertyID: testActorID}
			return signWith(t, document, testOptions(), privateKey), testClient(t)
		},
		"AttributedToIsNull": func() (mapof.Any, *testActors) {
			document := parseDocument(t, testDocument)
			document[vocab.PropertyAttributedTo] = nil
			return signWith(t, document, testOptions(), privateKey), testClient(t)
		},
		"StringContext": func() (mapof.Any, *testActors) {
			options := testOptions()
			options[vocab.AtContext] = vocab.ContextTypeActivityStreams
			return signWith(t, object, options, privateKey), testClient(t)
		},
		"NoProofContext": func() (mapof.Any, *testActors) {
			options := testOptions()
			delete(options, vocab.AtContext)
			return signWith(t, object, options, privateKey), testClient(t)
		},
		"NotYetExpired": func() (mapof.Any, *testActors) {
			options := testOptions()
			options[vocab.PropertyExpires] = time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
			return signWith(t, parseDocument(t, testDocument), options, privateKey), testClient(t)
		},
	}

	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			document, actors := build()

			signerID, err := Verify(actors.received(document))
			require.NoError(t, err)
			require.Equal(t, testActorID, signerID)
			require.LessOrEqual(t, len(actors.calls), 2)
		})
	}
}

// TestVerify_Refuses confirms each rule on its own: every case but the first few carries a
// genuine signature, so the rule under test is the only thing wrong with it
func TestVerify_Refuses(t *testing.T) {

	const malloryID = "https://evil.example.org/users/mallory"
	const malloryKeyID = malloryID + "#ed25519-key"
	const bobID = "https://example.com/users/bob"
	const bobKeyID = bobID + "#ed25519-key"
	const keyURL = "https://example.com/keys/1"

	privateKey := testPrivateKey(t)
	malloryPublic, malloryPrivate, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	publicKey, _ := privateKey.Public().(ed25519.PublicKey)

	// withKeyURL returns a loader whose actor lists its key by URL, and serves this document there
	withKeyURL := func(key map[string]any) *testActors {
		actors := testClient(t)
		actors.actors[testActorID][vocab.PropertyAssertionMethod] = []any{keyURL}

		if key != nil {
			actors.actors[keyURL] = key
		}

		return actors
	}

	// withOption returns the vector's document, genuinely signed over one changed option
	withOption := func(name string, value any) mapof.Any {
		options := testOptions()
		options[name] = value
		return signWith(t, parseDocument(t, testDocument), options, privateKey)
	}

	// withActor returns a loader whose actor document was changed
	withActor := func(change func(actor mapof.Any, key map[string]any)) *testActors {
		actors := testClient(t)
		actor := actors.actors[testActorID]
		keys, isList := actor[vocab.PropertyAssertionMethod].([]any)
		require.True(t, isList)
		key, isMap := keys[0].(map[string]any)
		require.True(t, isMap)
		change(actor, key)
		return actors
	}

	cases := map[string]struct {
		document func() mapof.Any
		actors   func() *testActors
		fetches  int

		// malformed marks a document that cannot be judged at all, which is a 422 and not a 403
		malformed bool
	}{
		"NoProof": {
			malformed: true,
			document:  func() mapof.Any { return parseDocument(t, testDocument) },
		},
		"ProofIsNotAnObject": {
			malformed: true,
			document: func() mapof.Any {
				signed := testSigned(t)
				signed[vocab.PropertyProof] = "proof"
				return signed
			},
		},
		"TwoProofs": {
			malformed: true,
			document: func() mapof.Any {
				signed := testSigned(t)
				signed[vocab.PropertyProof] = []any{signed[vocab.PropertyProof], signed[vocab.PropertyProof]}
				return signed
			},
		},
		"NoActor": {
			malformed: true,
			document: func() mapof.Any {
				document := mapof.Any{vocab.PropertyID: "https://example.com/objects/1", vocab.PropertyType: "Note"}
				return signWith(t, document, testOptions(), privateKey)
			},
		},
		"TwoActors": {
			malformed: true,
			document: func() mapof.Any {
				document := parseDocument(t, testDocument)
				document[vocab.PropertyActor] = []any{testActorID, malloryID}
				return signWith(t, document, testOptions(), privateKey)
			},
		},
		"NullActorDoesNotFallBack": {
			malformed: true,
			document: func() mapof.Any {
				document := parseDocument(t, testDocument)
				document[vocab.PropertyActor] = nil
				document[vocab.PropertyAttributedTo] = testActorID
				return signWith(t, document, testOptions(), privateKey)
			},
		},

		// An `actor` and an `attributedTo` that disagree: the proof of one must not pass for the other
		"ActorAddedToAnotherActorsObject": {
			malformed: true,
			document: func() mapof.Any {
				options := testOptions()
				options[vocab.PropertyVerificationMethod] = malloryKeyID
				document := mapof.Any{
					vocab.AtContext:            []any{vocab.ContextTypeActivityStreams, vocab.ContextTypeDataIntegrity},
					vocab.PropertyID:           "https://example.com/objects/1",
					vocab.PropertyType:         "Note",
					vocab.PropertyAttributedTo: testActorID,
					vocab.PropertyActor:        malloryID,
				}
				return signWith(t, document, options, malloryPrivate)
			},
			actors: func() *testActors {
				actors := testClient(t)
				actors.actors[malloryID] = testActor(malloryID, malloryKeyID, malloryPublic)
				return actors
			},
		},
		"AttributedToAnotherActor": {
			malformed: true,
			document: func() mapof.Any {
				document := parseDocument(t, testDocument)
				document[vocab.PropertyAttributedTo] = malloryID
				return signWith(t, document, testOptions(), privateKey)
			},
		},
		"AttributedToTwoActors": {
			malformed: true,
			document: func() mapof.Any {
				document := parseDocument(t, testDocument)
				document[vocab.PropertyAttributedTo] = []any{testActorID, malloryID}
				return signWith(t, document, testOptions(), privateKey)
			},
		},
		"AttributedToAnObjectWithNoID": {
			malformed: true,
			document: func() mapof.Any {
				document := parseDocument(t, testDocument)
				document[vocab.PropertyAttributedTo] = map[string]any{vocab.PropertyName: "Alice"}
				return signWith(t, document, testOptions(), privateKey)
			},
		},

		// Another actor's key, however genuine, proves nothing about this actor's document
		"AnotherActorsKey": {
			document: func() mapof.Any {
				options := testOptions()
				options[vocab.PropertyVerificationMethod] = malloryKeyID
				return signWith(t, parseDocument(t, testDocument), options, malloryPrivate)
			},
			actors: func() *testActors {
				actors := testClient(t)
				actors.actors[malloryID] = testActor(malloryID, malloryKeyID, malloryPublic)
				return actors
			},
		},
		// Another actor on the same server can publish a key there, and it proves nothing either
		"AnotherActorOnTheSameServer": {
			document: func() mapof.Any {
				options := testOptions()
				options[vocab.PropertyVerificationMethod] = bobKeyID
				return signWith(t, parseDocument(t, testDocument), options, malloryPrivate)
			},
			actors: func() *testActors {
				actors := testClient(t)
				actors.actors[bobID] = testActor(bobID, bobKeyID, malloryPublic)
				return actors
			},
			fetches: 1,
		},

		// An actor that the document embeds is never read. The key comes from the loaded one.
		"EmbeddedActorIsNotTrusted": {
			document: func() mapof.Any {
				document := parseDocument(t, testDocument)
				document[vocab.PropertyActor] = map[string]any(testActor(testActorID, testKeyID, malloryPublic))
				return signWith(t, document, testOptions(), malloryPrivate)
			},
			fetches: 1,
		},
		"KeyTheActorDoesNotList": {
			document: func() mapof.Any {
				return withOption(vocab.PropertyVerificationMethod, testActorID+"/evil#ed25519-key")
			},
			fetches: 1,
		},
		"KeyIsTheActorItself": {
			document: func() mapof.Any { return withOption(vocab.PropertyVerificationMethod, testActorID) },
			fetches:  1,
		},
		"KeyIsNotAString": {
			document: func() mapof.Any { return withOption(vocab.PropertyVerificationMethod, 7) },
		},
		"KeyIsNotAURL": {
			document: func() mapof.Any { return withOption(vocab.PropertyVerificationMethod, "#ed25519-key") },
		},
		"KeyOnAnotherScheme": {
			document: func() mapof.Any {
				return withOption(vocab.PropertyVerificationMethod, "http://server.example/users/alice#ed25519-key")
			},
		},
		"ActorIsNotAURL": {
			malformed: true,
			document: func() mapof.Any {
				document := parseDocument(t, testDocument)
				document[vocab.PropertyActor] = "acct:alice@server.example"
				return signWith(t, document, testOptions(), privateKey)
			},
		},

		"ActorOnAHostThatCannotLoad": {
			malformed: true,
			document: func() mapof.Any {
				options := testOptions()
				options[vocab.PropertyVerificationMethod] = vectorKeyID
				return signWith(t, parseDocument(t, vectorDocument), options, privateKey)
			},
		},

		// An ID is compared and loaded exactly as written, with no entity decoded
		"EntitiesInAnIDAreNotDecoded": {
			document: func() mapof.Any {
				document := parseDocument(t, testDocument)
				document[vocab.PropertyActor] = "https://example.com/users/alice?a=1&amp;b=<b>2</b>"
				return signWith(t, document, testOptions(), privateKey)
			},
			fetches: 1,
		},

		// A key the actor lists by URL
		"KeyURLIsNotFound": {
			document: func() mapof.Any { return withOption(vocab.PropertyVerificationMethod, keyURL) },
			actors:   func() *testActors { return withKeyURL(nil) },
			fetches:  2,
		},
		"KeyURLAnswersWithAnotherKey": {
			document: func() mapof.Any { return withOption(vocab.PropertyVerificationMethod, keyURL) },
			actors: func() *testActors {
				return withKeyURL(testMultikey(testActorID, "https://example.com/keys/2", publicKey))
			},
			fetches: 2,
		},
		"KeyURLIsControlledByAnotherActor": {
			document: func() mapof.Any { return withOption(vocab.PropertyVerificationMethod, keyURL) },
			actors:   func() *testActors { return withKeyURL(testMultikey(bobID, keyURL, publicKey)) },
			fetches:  2,
		},
		"KeyURLHoldsADifferentKey": {
			document: func() mapof.Any { return withOption(vocab.PropertyVerificationMethod, keyURL) },
			actors:   func() *testActors { return withKeyURL(testMultikey(testActorID, keyURL, malloryPublic)) },
			fetches:  2,
		},
		"KeyURLOnAnotherOrigin": {
			document: func() mapof.Any {
				return withOption(vocab.PropertyVerificationMethod, "https://evil.example.org/keys/1")
			},
			actors: func() *testActors {
				actors := testClient(t)
				actors.actors[testActorID][vocab.PropertyAssertionMethod] = []any{"https://evil.example.org/keys/1"}
				actors.actors["https://evil.example.org/keys/1"] = testMultikey(testActorID, "https://evil.example.org/keys/1", publicKey)
				return actors
			},
		},

		// The actor document must be the signer's own, and must publish the key itself
		"ActorNotFound": {
			document: func() mapof.Any { return testSigned(t) },
			actors:   func() *testActors { return &testActors{} },
			fetches:  1,
		},
		"LoaderAnswersWithAnotherActor": {
			document: func() mapof.Any { return testSigned(t) },
			actors: func() *testActors {
				return withActor(func(actor mapof.Any, _ map[string]any) { actor[vocab.PropertyID] = malloryID })
			},
			fetches: 1,
		},
		"LoaderAnswersWithNothing": {
			document: func() mapof.Any { return testSigned(t) },
			actors: func() *testActors {
				return &testActors{actors: map[string]mapof.Any{testActorID: {}}}
			},
			fetches: 1,
		},
		"ActorPublishesNoKeys": {
			document: func() mapof.Any { return testSigned(t) },
			actors: func() *testActors {
				return withActor(func(actor mapof.Any, _ map[string]any) { delete(actor, vocab.PropertyAssertionMethod) })
			},
			fetches: 1,
		},
		"KeyListedByAURLThatAnswersNothing": {
			document: func() mapof.Any { return testSigned(t) },
			actors: func() *testActors {
				return withActor(func(actor mapof.Any, _ map[string]any) { actor[vocab.PropertyAssertionMethod] = testKeyID })
			},
			fetches: 2,
		},
		"KeyHasAnotherID": {
			document: func() mapof.Any { return testSigned(t) },
			actors: func() *testActors {
				return withActor(func(_ mapof.Any, key map[string]any) { key[vocab.PropertyID] = testActorID + "#other" })
			},
			fetches: 1,
		},
		"KeyIsNotAMultikey": {
			document: func() mapof.Any { return testSigned(t) },
			actors: func() *testActors {
				return withActor(func(_ mapof.Any, key map[string]any) { key[vocab.PropertyType] = "Key" })
			},
			fetches: 1,
		},
		"KeyControlledByAnotherActor": {
			document: func() mapof.Any { return testSigned(t) },
			actors: func() *testActors {
				return withActor(func(_ mapof.Any, key map[string]any) { key[vocab.PropertyController] = malloryID })
			},
			fetches: 1,
		},
		"KeyIsNotEd25519": {
			document: func() mapof.Any { return testSigned(t) },
			actors: func() *testActors {
				return withActor(func(_ mapof.Any, key map[string]any) { key[vocab.PropertyPublicKeyMultibase] = "zQ3shokFTS3" })
			},
			fetches: 1,
		},
		"ActorPublishesADifferentKey": {
			document: func() mapof.Any { return testSigned(t) },
			actors: func() *testActors {
				return withActor(func(_ mapof.Any, key map[string]any) {
					key[vocab.PropertyPublicKeyMultibase] = EncodeEd25519PublicKey(malloryPublic)
				})
			},
			fetches: 1,
		},

		// The proof itself
		"NotADataIntegrityProof": {
			document: func() mapof.Any { return withOption(vocab.PropertyType, "Ed25519Signature2020") },
			fetches:  1,
		},
		"AnotherCryptosuite": {
			document: func() mapof.Any { return withOption(vocab.PropertyCryptosuite, "eddsa-rdfc-2022") },
			fetches:  1,
		},
		"AnotherPurpose": {
			document: func() mapof.Any { return withOption(vocab.PropertyProofPurpose, "authentication") },
			fetches:  1,
		},

		// Each name is compared as it was written, so no second spelling passes for the first
		"TypeWithMarkup": {
			document: func() mapof.Any { return withOption(vocab.PropertyType, "DataIntegrityProof<b></b>") },
			fetches:  1,
		},
		"TypeAsAList": {
			document: func() mapof.Any { return withOption(vocab.PropertyType, []any{"DataIntegrityProof", "Other"}) },
			fetches:  1,
		},
		"TypeUnderItsJSONLDName": {
			document: func() mapof.Any {
				options := testOptions()
				delete(options, vocab.PropertyType)
				options[vocab.PropertyType_Alternate] = vocab.SecurityTypeDataIntegrityProof
				return signWith(t, parseDocument(t, testDocument), options, privateKey)
			},
			fetches: 1,
		},
		"CryptosuiteAsAnEntity": {
			document: func() mapof.Any { return withOption(vocab.PropertyCryptosuite, "eddsa&#45;jcs-2022") },
			fetches:  1,
		},
		"PurposeWithMarkup": {
			document: func() mapof.Any { return withOption(vocab.PropertyProofPurpose, "<i>assertionMethod</i>") },
			fetches:  1,
		},
		"Expired": {
			document: func() mapof.Any { return withOption(vocab.PropertyExpires, "2023-02-25T00:00:00Z") },
			fetches:  1,
		},
		"ExpiresIsNotATime": {
			document: func() mapof.Any { return withOption(vocab.PropertyExpires, "never") },
			fetches:  1,
		},
		"ExpiresIsNotAString": {
			document: func() mapof.Any { return withOption(vocab.PropertyExpires, 99999999999) },
			fetches:  1,
		},
		"ProofContextDoesNotBeginTheDocuments": {
			document: func() mapof.Any {
				return withOption(vocab.AtContext, []any{vocab.ContextTypeDataIntegrity, vocab.ContextTypeActivityStreams})
			},
			fetches: 1,
		},
		"ProofContextIsLongerThanTheDocuments": {
			document: func() mapof.Any {
				contexts := []any{vocab.ContextTypeActivityStreams, vocab.ContextTypeDataIntegrity, vocab.ContextTypeMultikey}
				return withOption(vocab.AtContext, contexts)
			},
			fetches: 1,
		},
		"NoProofValue": {
			document: func() mapof.Any {
				signed := testSigned(t)
				delete(signed.GetMap(vocab.PropertyProof), vocab.PropertyProofValue)
				return signed
			},
			fetches: 1,
		},
		"ProofValueIsNotBase58BTC": {
			document: func() mapof.Any {
				signed := testSigned(t)
				signed.GetMap(vocab.PropertyProof)[vocab.PropertyProofValue] = "u" + vectorProofValue[1:]
				return signed
			},
			fetches: 1,
		},
		"ProofValueIsTooShort": {
			document: func() mapof.Any {
				signed := testSigned(t)
				signed.GetMap(vocab.PropertyProof)[vocab.PropertyProofValue] = "z1111"
				return signed
			},
			fetches: 1,
		},
		"ProofValueIsTooLong": {
			document: func() mapof.Any {
				signed := testSigned(t)
				signed.GetMap(vocab.PropertyProof)[vocab.PropertyProofValue] = "z" + strings.Repeat("2", 100000)
				return signed
			},
			fetches: 1,
		},

		// The document
		"ContentChanged": {
			document: func() mapof.Any {
				signed := testSigned(t)
				signed.GetMap(vocab.PropertyObject)[vocab.PropertyContent] = "Goodbye"
				return signed
			},
			fetches: 1,
		},
		"FieldAdded": {
			document: func() mapof.Any {
				signed := testSigned(t)
				signed[vocab.PropertyTo] = vocab.NamespaceActivityStreamsPublic
				return signed
			},
			fetches: 1,
		},
		"CreatedChanged": {
			document: func() mapof.Any {
				signed := testSigned(t)
				signed.GetMap(vocab.PropertyProof)[vocab.PropertyCreated] = "2024-01-01T00:00:00Z"
				return signed
			},
			fetches: 1,
		},
		"ContextAddedAhead": {
			document: func() mapof.Any {
				signed := testSigned(t)
				contexts, _ := signed[vocab.AtContext].([]any)
				signed[vocab.AtContext] = append([]any{"https://evil.example.org/context"}, contexts...)
				return signed
			},
			fetches: 1,
		},
	}

	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {

			actors := testClient(t)

			if testCase.actors != nil {
				actors = testCase.actors()
			}

			signerID, err := Verify(actors.received(testCase.document()))
			require.Error(t, err)
			require.Empty(t, signerID)

			// A document that cannot be judged is a 422, a failed load keeps the client's code,
			// and every other refusal is a 403
			switch {

			case testCase.malformed:
				require.True(t, derp.IsValidationError(err), derp.Message(err))

			case derp.IsNotFound(err):

			default:
				require.True(t, derp.IsForbidden(err), derp.Message(err))
			}

			// A proof that names the wrong key is refused before anything is fetched
			require.Len(t, actors.calls, testCase.fetches)
		})
	}
}

// TestVerify_ContextAddedBehind confirms the one change a proof allows: contexts added after
// the proof's own, because the proof's @context is what was hashed
func TestVerify_ContextAddedBehind(t *testing.T) {

	signed := testSigned(t)
	contexts, _ := signed[vocab.AtContext].([]any)
	signed[vocab.AtContext] = append(contexts, "https://w3id.org/security/v1")

	signerID, err := Verify(testClient(t).received(signed))
	require.NoError(t, err)
	require.Equal(t, testActorID, signerID)
}

// TestVerify_ClientError confirms that a client's error is returned, and is not read as a refusal
func TestVerify_ClientError(t *testing.T) {

	actors := &testActors{err: derp.Internal("test", "Remote host unreachable")}

	signerID, err := Verify(actors.received(testSigned(t)))
	require.Error(t, err)
	require.Empty(t, signerID)
	require.False(t, derp.IsForbidden(err))
}

// TestVerify_NoClient confirms that a Document with no client verifies nothing, and does not panic
func TestVerify_NoClient(t *testing.T) {

	signerID, err := Verify(streams.NewDocument(map[string]any(testSigned(t))))
	require.Error(t, err)
	require.Empty(t, signerID)

	signerID, err = Verify(streams.NilDocument())
	require.Error(t, err)
	require.Empty(t, signerID)

	signerID, err = Verify(streams.Document{})
	require.Error(t, err)
	require.Empty(t, signerID)
}

// TestVerify_LeavesTheDocumentUnchanged confirms that neither a success nor a refusal changes the caller's Document
func TestVerify_LeavesTheDocumentUnchanged(t *testing.T) {

	signed := testSigned(t)
	contexts, _ := signed[vocab.AtContext].([]any)
	signed[vocab.AtContext] = append(contexts, "https://w3id.org/security/v1")
	before, err := json.Marshal(signed)
	require.NoError(t, err)

	_, err = Verify(testClient(t).received(signed))
	require.NoError(t, err)

	_, err = Verify((&testActors{}).received(signed))
	require.Error(t, err)

	after, err := json.Marshal(signed)
	require.NoError(t, err)
	require.JSONEq(t, string(before), string(after))
	require.Len(t, signed[vocab.AtContext], 3)
	require.Contains(t, signed.GetMap(vocab.PropertyProof), vocab.PropertyProofValue)
}

// TestVerifySignature_Key confirms that only a whole Ed25519 key is used, and only the right one verifies
func TestVerifySignature_Key(t *testing.T) {

	publicKey, _ := testPrivateKey(t).Public().(ed25519.PublicKey)
	otherKey, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	signed := streams.NewDocument(map[string]any(testSigned(t)))

	require.NoError(t, VerifySignature(signed, publicKey, time.Now()))
	require.True(t, derp.IsForbidden(VerifySignature(signed, otherKey, time.Now())))

	// A key of the wrong length is the caller's mistake, and would make ed25519.Verify panic
	require.True(t, derp.IsInternalServerError(VerifySignature(signed, publicKey[:31], time.Now())))
	require.True(t, derp.IsInternalServerError(VerifySignature(signed, nil, time.Now())))
}

// TestFindEd25519PublicKey_Actor confirms that an actor with no id, or no keys, publishes none
func TestFindEd25519PublicKey_Actor(t *testing.T) {

	publicKey, _ := testPrivateKey(t).Public().(ed25519.PublicKey)

	found, err := FindEd25519PublicKey(streams.NewDocument(map[string]any(testActor(testActorID, testKeyID, publicKey))), testKeyID)
	require.NoError(t, err)
	require.Equal(t, publicKey, found)

	for name, actor := range map[string]streams.Document{
		"Nil":     streams.NilDocument(),
		"Zero":    {},
		"NoID":    streams.NewDocument(map[string]any{vocab.PropertyAssertionMethod: testMultikey("", testKeyID, publicKey)}),
		"NoKeys":  streams.NewDocument(map[string]any{vocab.PropertyID: testActorID}),
		"BareURL": streams.NewDocument(testActorID),
	} {
		t.Run(name, func(t *testing.T) {
			found, err := FindEd25519PublicKey(actor, testKeyID)
			require.True(t, derp.IsForbidden(err))
			require.Nil(t, found)
		})
	}
}

// FuzzVerify confirms that no document makes Verify panic or change its input, and that it
// returns a signer or an error, never both
func FuzzVerify(f *testing.F) {

	seed := make([]byte, ed25519.SeedSize)
	privateKey := ed25519.NewKeyFromSeed(seed)
	publicKey, _ := privateKey.Public().(ed25519.PublicKey)

	// Seed with a document that verifies, and with the shapes the readers branch on
	document := mapof.NewAny()
	require.NoError(f, json.Unmarshal([]byte(testDocument), &document))
	signed, err := Sign(document, testKeyID, privateKey, time.Unix(0, 0))
	require.NoError(f, err)
	valid, err := json.Marshal(signed)
	require.NoError(f, err)

	f.Add(valid)
	f.Add([]byte(testDocument))
	f.Add([]byte(`{"actor":[["x"]],"proof":[{"verificationMethod":"x#k","proofValue":"z"}]}`))
	f.Add([]byte(`{"attributedTo":{"id":7},"proof":{"@context":{},"expires":1,"type":[]}}`))
	f.Add([]byte(`{"actor":null,"proof":[[]],"@context":null}`))
	f.Add([]byte(`[{"actor":"https://example.com/users/alice","proof":{"verificationMethod":"https://example.com/k"}}]`))
	f.Add([]byte(`"https://example.com/users/alice"`))

	f.Fuzz(func(t *testing.T, body []byte) {

		// Each run gets its own actor, because a served Document shares its map with the client
		client := &testActors{actors: map[string]mapof.Any{testActorID: testActor(testActorID, testKeyID, publicKey)}}
		received, err := streams.ParseDocument(body, streams.WithClient(client))

		if err != nil {
			return
		}

		before, err := json.Marshal(received)
		require.NoError(t, err)

		signerID, err := Verify(received)

		after, marshalErr := json.Marshal(received)
		require.NoError(t, marshalErr)
		require.Equal(t, string(before), string(after))

		// A proof costs two requests at most
		require.LessOrEqual(t, len(client.calls), 2)

		if err != nil {
			require.Empty(t, signerID)
			return
		}

		// Nothing is ever asked of a server other than the signer's own
		for _, url := range client.calls {
			require.True(t, uri.IsSameOrigin(testActorID, url), url)
		}

		// Whatever verifies was signed by the one key these tests publish
		require.Equal(t, testActorID, signerID)
		require.NoError(t, VerifySignature(received, publicKey, time.Now()))

		// And a second reading of the algorithm, which shares none of Verify's code, agrees
		require.True(t, independentlyVerifies(t, received, publicKey))
	})
}

// TestVerify_NotASingleObject confirms that only one object is verified, and that anything
// else is refused before a request is made
func TestVerify_NotASingleObject(t *testing.T) {

	publicKey, _ := testPrivateKey(t).Public().(ed25519.PublicKey)
	signed := map[string]any(testSigned(t))
	unsigned := map[string]any{vocab.PropertyType: "Delete", vocab.PropertyActor: testActorID, vocab.PropertyObject: testActorID}

	cases := map[string]any{
		"SignedThenUnsigned": []any{signed, unsigned},
		"ListOfOne":          []any{signed},
		"EmptyList":          []any{},
		"BareURL":            testActorID,
		"Number":             7,
		"Nil":                nil,
	}

	for name, value := range cases {
		t.Run(name, func(t *testing.T) {

			actors := testClient(t)
			document := streams.NewDocument(value, streams.WithClient(actors))

			signerID, err := Verify(document)
			require.True(t, derp.IsValidationError(err), derp.Message(err))
			require.Empty(t, signerID)
			require.Empty(t, actors.calls)

			require.True(t, derp.IsValidationError(VerifySignature(document, publicKey, time.Now())))
			require.Empty(t, actors.calls)
		})
	}
}

// TestVerifySignature_Expires confirms that a proof is judged against the time it is given,
// and stops verifying at the moment it expires
func TestVerifySignature_Expires(t *testing.T) {

	publicKey, _ := testPrivateKey(t).Public().(ed25519.PublicKey)
	expires := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	options := testOptions()
	options[vocab.PropertyExpires] = "2026-12-01T05:00:00-07:00"
	signed := streams.NewDocument(map[string]any(signWith(t, parseDocument(t, testDocument), options, testPrivateKey(t))))

	require.NoError(t, VerifySignature(signed, publicKey, expires.Add(-time.Second)))
	require.NoError(t, VerifySignature(signed, publicKey, time.Time{}))
	require.True(t, derp.IsForbidden(VerifySignature(signed, publicKey, expires)))
	require.True(t, derp.IsForbidden(VerifySignature(signed, publicKey, expires.Add(time.Second))))

	// A proof with no `expires` verifies at any time
	unlimited := streams.NewDocument(map[string]any(testSigned(t)))
	require.NoError(t, VerifySignature(unlimited, publicKey, expires.AddDate(100, 0, 0)))
}

// TestVerifySignature_ExpiresMustBeATime confirms that a proof whose `expires` is present, and is
// anything but an RFC 3339 time, is refused, although its signature is genuine
func TestVerifySignature_ExpiresMustBeATime(t *testing.T) {

	publicKey, _ := testPrivateKey(t).Public().(ed25519.PublicKey)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	// signedWith returns the test document with a genuine proof that carries this `expires`
	signedWith := func(t *testing.T, expires any) streams.Document {
		t.Helper()
		options := testOptions()
		options[vocab.PropertyExpires] = expires
		return streams.NewDocument(map[string]any(signWith(t, parseDocument(t, testDocument), options, testPrivateKey(t))))
	}

	refused := map[string]any{
		"zero":           0,
		"one":            1,
		"false":          false,
		"true":           true,
		"empty string":   "",
		"not a time":     "garbage",
		"date only":      "2099-01-01",
		"empty list":     []any{},
		"empty object":   map[string]any{},
		"null":           nil,
		"list of a time": []any{"2099-01-01T00:00:00Z"},
		"time in object": map[string]any{vocab.PropertyID: "2099-01-01T00:00:00Z"},
	}

	for name, expires := range refused {
		t.Run(name, func(t *testing.T) {
			signed := signedWith(t, expires)
			require.True(t, independentlyVerifies(t, signed, publicKey), "the test must refuse a genuine signature")

			err := VerifySignature(signed, publicKey, now)
			require.True(t, derp.IsForbidden(err), "expected a 403, and received: %v", err)
		})
	}

	// A time that has not passed is accepted, and so is a proof with no `expires` at all
	require.NoError(t, VerifySignature(signedWith(t, "2099-01-01T00:00:00Z"), publicKey, now))

	signed := signWith(t, parseDocument(t, testDocument), testOptions(), testPrivateKey(t))
	require.NoError(t, VerifySignature(streams.NewDocument(map[string]any(signed)), publicKey, now))
}

// TestVerifySignature_UnhashableDocument confirms that a document which cannot be canonicalized
// is a refusal, which a caller does not retry
func TestVerifySignature_UnhashableDocument(t *testing.T) {

	publicKey, _ := testPrivateKey(t).Public().(ed25519.PublicKey)

	signed := testSigned(t)
	signed["tooLarge"] = json.Number("1e400")

	err := VerifySignature(streams.NewDocument(map[string]any(signed)), publicKey, vectorTime(t))
	require.Error(t, err)
	require.Equal(t, 403, derp.ErrorCode(err))
	require.True(t, derp.IsForbidden(err))
}

// TestFindEd25519PublicKey_Origin confirms that a key on any origin but the actor's is refused,
// even when the actor lists it and controls it, and that nothing is loaded to find that out
func TestFindEd25519PublicKey_Origin(t *testing.T) {

	publicKey, _ := testPrivateKey(t).Public().(ed25519.PublicKey)

	cases := map[string]string{
		"AnotherHost":      "https://evil.example.org/users/alice#ed25519-key",
		"AnotherScheme":    "http://example.com/users/alice#ed25519-key",
		"AnotherPort":      "https://example.com:8443/users/alice#ed25519-key",
		"ASubdomain":       "https://keys.example.com/users/alice#ed25519-key",
		"HostAsUserInfo":   "https://example.com@evil.example.org/users/alice#ed25519-key",
		"HostAsAPrefix":    "https://example.com.evil.example.org/users/alice#ed25519-key",
		"NoScheme":         "example.com/users/alice#ed25519-key",
		"NotAURL":          "ed25519-key",
		"AnotherSchemeURN": "urn:uuid:5d0c6a53-8f3b-4c1c-9e52-3a1c1f1f9d0e",
		"Empty":            "",
	}

	for name, keyID := range cases {

		// Embedded in the actor, and again listed by URL where the key document is served
		embedded := map[string]any{
			vocab.PropertyID:              testActorID,
			vocab.PropertyAssertionMethod: []any{testMultikey(testActorID, keyID, publicKey)},
		}

		listed := map[string]any{
			vocab.PropertyID:              testActorID,
			vocab.PropertyAssertionMethod: []any{keyID},
		}

		for form, actor := range map[string]map[string]any{"Embedded": embedded, "ListedByURL": listed} {
			t.Run(name+"/"+form, func(t *testing.T) {

				actors := &testActors{actors: map[string]mapof.Any{keyID: testMultikey(testActorID, keyID, publicKey)}}

				found, err := FindEd25519PublicKey(streams.NewDocument(actor, streams.WithClient(actors)), keyID)
				require.True(t, derp.IsForbidden(err), derp.Message(err))
				require.Nil(t, found)
				require.Empty(t, actors.calls)
			})
		}
	}

	// The same key on the actor's own origin is found, with the default port written out or not
	for name, keyID := range map[string]string{
		"Fragment":    testKeyID,
		"AnotherPath": "https://example.com/keys/1",
		"DefaultPort": "https://example.com:443/users/alice#ed25519-key",
	} {
		t.Run(name, func(t *testing.T) {

			actor := streams.NewDocument(map[string]any{
				vocab.PropertyID:              testActorID,
				vocab.PropertyAssertionMethod: []any{testMultikey(testActorID, keyID, publicKey)},
			})

			found, err := FindEd25519PublicKey(actor, keyID)
			require.NoError(t, err)
			require.Equal(t, publicKey, found)
		})
	}
}

/******************************************
 * Fuzz Helpers
 ******************************************/

// independentlyVerifies returns TRUE if the document's proof verifies by a second reading of
// eddsa-jcs-2022 that shares no code with VerifySignature
func independentlyVerifies(t *testing.T, document streams.Document, publicKey ed25519.PublicKey) bool {

	t.Helper()

	// Read the document as plain JSON, so that no Document reader takes part
	serialized, err := json.Marshal(document)
	require.NoError(t, err)

	value := map[string]any{}
	require.NoError(t, json.Unmarshal(serialized, &value))

	// A list that holds one proof reads as that proof
	proofValue := value[vocab.PropertyProof]

	if list, isList := proofValue.([]any); isList && len(list) == 1 {
		proofValue = list[0]
	}

	options, isMap := proofValue.(map[string]any)

	if !isMap {
		return false
	}

	encoded, _ := options[vocab.PropertyProofValue].(string)
	signature, err := decodeMultibase(encoded)

	if err != nil {
		return false
	}

	unsecured := withoutKey(value, vocab.PropertyProof)
	configuration := withoutKey(options, vocab.PropertyProofValue)

	// A proof's @context takes the place of the document's, unless it is empty
	if contexts := configuration[vocab.AtContext]; isPresent(contexts) {
		unsecured[vocab.AtContext] = contexts
	}

	optionsHash := sha256.Sum256(mustCanonicalize(configuration))
	documentHash := sha256.Sum256(mustCanonicalize(unsecured))

	return ed25519.Verify(publicKey, append(optionsHash[:], documentHash[:]...), signature)
}

// isPresent returns TRUE unless a JSON value is one that a Document reads as missing
func isPresent(value any) bool {

	switch typed := value.(type) {

	case nil:
		return false

	case string:
		return typed != ""

	case float64:
		return typed != 0

	case bool:
		return typed

	case []any:
		return len(typed) > 0

	case map[string]any:
		return len(typed) > 0
	}

	return true
}

// holdsString returns TRUE if a JSON value holds the string, at any depth, as a value
func holdsString(value any, target string) bool {

	switch typed := value.(type) {

	case string:
		return typed == target

	case []any:
		for _, item := range typed {
			if holdsString(item, target) {
				return true
			}
		}

	case map[string]any:
		for _, item := range typed {
			if holdsString(item, target) {
				return true
			}
		}
	}

	return false
}

// rawAnswers is a streams.Client that serves whatever JSON it holds for a URL, object or not,
// and records every URL it is asked for
type rawAnswers struct {
	bodies map[string][]byte
	calls  []string
}

// Load returns the JSON stored under the URL, parsed as another server's answer
func (client *rawAnswers) Load(url string, _ ...any) (streams.Document, error) {

	client.calls = append(client.calls, url)

	body, exists := client.bodies[url]

	if !exists {
		return streams.NilDocument(), derp.NotFound("test", "Document not found")
	}

	return streams.ParseDocument(body, streams.WithClient(client))
}

// SetRootClient implements streams.Client, and does nothing
func (client *rawAnswers) SetRootClient(streams.Client) {}

// Save implements streams.Client, and does nothing
func (client *rawAnswers) Save(streams.Document) error { return nil }

// Delete implements streams.Client, and does nothing
func (client *rawAnswers) Delete(string) error { return nil }

// FuzzVerify_Answers confirms that whatever another server answers for the actor and for the
// key, Verify asks only that server, a bounded number of times, and accepts a proof only when
// an answer really held the key
func FuzzVerify_Answers(f *testing.F) {

	const keyURL = "https://example.com/keys/1"

	seed := make([]byte, ed25519.SeedSize)
	privateKey := ed25519.NewKeyFromSeed(seed)
	publicKey, _ := privateKey.Public().(ed25519.PublicKey)
	multibase := EncodeEd25519PublicKey(publicKey)

	// One genuine document, whose proof names a key at a URL of its own
	document := mapof.NewAny()
	require.NoError(f, json.Unmarshal([]byte(testDocument), &document))
	signed, err := Sign(document, keyURL, privateKey, time.Unix(0, 0))
	require.NoError(f, err)
	body, err := json.Marshal(signed)
	require.NoError(f, err)

	key := `{"id":"` + keyURL + `","type":"Multikey","controller":"` + testActorID + `","publicKeyMultibase":"` + multibase + `"}`

	f.Add([]byte(`{"id":"`+testActorID+`","assertionMethod":[`+key+`]}`), []byte(`{}`))
	f.Add([]byte(`{"id":"`+testActorID+`","assertionMethod":["`+keyURL+`"]}`), []byte(key))
	f.Add([]byte(`{"id":"`+testActorID+`","assertionMethod":"`+keyURL+`"}`), []byte(`"`+keyURL+`"`))
	f.Add([]byte(`"`+testActorID+`"`), []byte(key))
	f.Add([]byte(`[{"id":"`+testActorID+`","assertionMethod":["`+keyURL+`"]},`+key+`]`), []byte(`[`+key+`]`))
	f.Add([]byte(`{"id":"`+testActorID+`","assertionMethod":[{"id":"`+keyURL+`"},"https://evil.example.org/k",7,null]}`), []byte(`null`))
	f.Add([]byte(`{"@id":"`+testActorID+`","assertionMethod":{"@id":"`+keyURL+`","type":["Multikey"],"controller":{"id":"`+testActorID+`"}}}`), []byte(`7`))

	f.Fuzz(func(t *testing.T, actorBody []byte, keyBody []byte) {

		client := &rawAnswers{bodies: map[string][]byte{testActorID: actorBody, keyURL: keyBody}}
		received, err := streams.ParseDocument(body, streams.WithClient(client))
		require.NoError(t, err)

		signerID, err := Verify(received)

		// RULE: Only the signer's own server is ever asked, and a bare URL in place of an
		// object can make Verify ask again, but never without end
		require.LessOrEqual(t, len(client.calls), 6)

		for _, url := range client.calls {
			require.True(t, uri.IsSameOrigin(testActorID, url), url)
		}

		if err != nil {
			require.Empty(t, signerID)
			return
		}

		require.Equal(t, testActorID, signerID)

		// RULE: No answer verifies the proof unless it held the key itself
		var actorValue, keyValue any
		_ = json.Unmarshal(actorBody, &actorValue) // an answer that is not JSON holds nothing
		_ = json.Unmarshal(keyBody, &keyValue)     // an answer that is not JSON holds nothing
		require.True(t, holdsString(actorValue, multibase) || holdsString(keyValue, multibase))
	})
}

// FuzzVerify_Tamper confirms that a signed document verifies only while every signed value
// is the one that was signed: any change to the document or to the proof's options breaks it
func FuzzVerify_Tamper(f *testing.F) {

	seed := make([]byte, ed25519.SeedSize)
	privateKey := ed25519.NewKeyFromSeed(seed)
	publicKey, _ := privateKey.Public().(ed25519.PublicKey)

	document := mapof.NewAny()
	require.NoError(f, json.Unmarshal([]byte(testDocument), &document))
	signed, err := Sign(document, testKeyID, privateKey, time.Unix(0, 0))
	require.NoError(f, err)
	body, err := json.Marshal(signed)
	require.NoError(f, err)

	f.Add("id", []byte(`"https://example.com/activities/2"`), false)
	f.Add("actor", []byte(`["https://example.com/users/alice"]`), false)
	f.Add("actor", []byte(`"https://example.com/users/alice"`), false)
	f.Add("attributedTo", []byte(`"https://evil.example.org/users/mallory"`), false)
	f.Add("object", []byte(`{"type":"Note","content":"Goodbye"}`), false)
	f.Add("to", []byte(`null`), false)
	f.Add("type", []byte(`"Create"`), false)
	f.Add("created", []byte(`"1970-01-01T00:00:00Z"`), true)
	f.Add("created", []byte(`"1970-01-01T00:00:01Z"`), true)
	f.Add("expires", []byte(`"2999-01-01T00:00:00Z"`), true)
	f.Add("verificationMethod", []byte(`"https://example.com/users/alice#other"`), true)
	f.Add("@context", []byte(`[]`), true)
	f.Add("proofValue", []byte(`"z1111"`), true)
	f.Add("nonce", []byte(`1`), true)

	f.Fuzz(func(t *testing.T, name string, value []byte, inProof bool) {

		var replacement any

		if err := json.Unmarshal(value, &replacement); err != nil {
			return
		}

		received := map[string]any{}
		require.NoError(t, json.Unmarshal(body, &received))
		before := mustCanonicalize(received)
		require.NotNil(t, before)

		// Change one value of the document, or one of the proof's options
		target := received

		if inProof {
			options, isMap := received[vocab.PropertyProof].(map[string]any)
			require.True(t, isMap)
			target = options
		}

		target[name] = replacement
		after := mustCanonicalize(received)

		if after == nil {
			return
		}

		client := &testActors{actors: map[string]mapof.Any{testActorID: testActor(testActorID, testKeyID, publicKey)}}
		signerID, err := Verify(streams.NewDocument(received, streams.WithClient(client)))

		// Two changes are outside this rule. A new `proof` is a different proof, and contexts
		// added after the proof's own are allowed (TestVerify_ContextAddedBehind).
		if !inProof && (name == vocab.PropertyProof || name == vocab.AtContext) {
			return
		}

		// RULE: The same canonical document verifies, and any other does not
		if string(before) == string(after) {
			require.NoError(t, err)
			require.Equal(t, testActorID, signerID)
			return
		}

		require.Error(t, err, "%s = %s", name, value)
		require.Empty(t, signerID)
	})
}

// TestSigner_ExactlyOne confirms that a document names a signer only when its actor is one
// string or one object with a string id, so that a nested list cannot hide a second actor
func TestSigner_ExactlyOne(t *testing.T) {

	const alice = "https://example.com/users/alice"
	const victim = "https://victim.example.org/users/bob"

	for name, test := range map[string]struct {
		actor    any
		expected string
	}{
		"String":             {alice, alice},
		"Object":             {map[string]any{"id": alice}, alice},
		"ListOfOne":          {[]any{alice}, alice},
		"ListOfOneObject":    {[]any{map[string]any{"id": alice}}, alice},
		"ListOfTwo":          {[]any{alice, victim}, ""},
		"NestedList":         {[]any{[]any{alice, victim}}, ""},
		"NestedListOfOne":    {[]any{[]any{alice}}, ""},
		"ObjectWithIDList":   {map[string]any{"id": []any{alice, victim}}, ""},
		"ObjectWithIDObject": {map[string]any{"id": map[string]any{"id": alice}}, ""},
		"ObjectWithNoID":     {map[string]any{"name": "Alice"}, ""},
		"Number":             {7, ""},
	} {
		t.Run(name, func(t *testing.T) {

			// As an activity's actor
			activity := streams.NewDocument(map[string]any{vocab.PropertyActor: test.actor})
			require.Equal(t, test.expected, signer(activity))

			// As an object's author
			object := streams.NewDocument(map[string]any{vocab.PropertyAttributedTo: test.actor})
			require.Equal(t, test.expected, signer(object))

			// Beside a plain actor, the author must be exactly that one too
			both := streams.NewDocument(map[string]any{vocab.PropertyActor: alice, vocab.PropertyAttributedTo: test.actor})
			require.Equal(t, test.expected, signer(both))
		})
	}
}
