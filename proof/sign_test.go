package proof

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/benpate/rosetta/mapof"
	"github.com/stretchr/testify/require"
)

/******************************************
 * FEP-8b32 Test Vector
 * https://codeberg.org/fediverse/fep/src/branch/main/fep/8b32/fep-8b32.feature
 ******************************************/

// vectorSecretKey is the vector's Ed25519 secret key, which FEP-8b32 publishes
const vectorSecretKey = "z3u2en7t5LR2WtQH5PfFqMqwVHBeXouLzo6haApm8XHqvjxq" // gitleaks:allow

// vectorPublicKey is the matching key, as the vector's actor publishes it
const vectorPublicKey = "z6MkrJVnaZkeFzdQyMZu1cgjg7k1pZZ6pvBQ7XJPt4swbTQ2"

// vectorKeyID is the URL the vector signs for
const vectorKeyID = "https://server.example/users/alice#ed25519-key"

// vectorCreated is the vector's "current time"
const vectorCreated = "2023-02-24T23:36:38Z"

// vectorDocument is the vector's unsigned document
const vectorDocument = `{
	"@context": [
		"https://www.w3.org/ns/activitystreams",
		"https://w3id.org/security/data-integrity/v2"
	],
	"id": "https://server.example/activities/1",
	"type": "Create",
	"actor": "https://server.example/users/alice",
	"object": {
		"id": "https://server.example/objects/1",
		"type": "Note",
		"attributedTo": "https://server.example/users/alice",
		"content": "Hello world",
		"location": {
			"type": "Place",
			"longitude": -71.184902,
			"latitude": 25.273962
		}
	}
}`

// vectorCanonicalDocument is the vector's canonicalized document
const vectorCanonicalDocument = `{"@context":["https://www.w3.org/ns/activitystreams","https://w3id.org/security/data-integrity/v2"],"actor":"https://server.example/users/alice","id":"https://server.example/activities/1","object":{"attributedTo":"https://server.example/users/alice","content":"Hello world","id":"https://server.example/objects/1","location":{"latitude":25.273962,"longitude":-71.184902,"type":"Place"},"type":"Note"},"type":"Create"}`

// vectorCanonicalOptions is the vector's canonicalized proof configuration
const vectorCanonicalOptions = `{"@context":["https://www.w3.org/ns/activitystreams","https://w3id.org/security/data-integrity/v2"],"created":"2023-02-24T23:36:38Z","cryptosuite":"eddsa-jcs-2022","proofPurpose":"assertionMethod","type":"DataIntegrityProof","verificationMethod":"https://server.example/users/alice#ed25519-key"}`

// vectorCombinedHash is the vector's combined hash
const vectorCombinedHash = "cf63e2308ce7d1137667192c5c5e751ba7b1c6e3d5e746a7b717d309654ad1980793e8d97e2de4b989b2b2d7a5fae8cf941f102a03c0ecab00f03eaa2330c650"

// vectorProofValue is the signature of the vector's signed document
const vectorProofValue = "z42ffGu6AUKPCFcFPiabmUvnGLPJzC7e4DGWC52NUasSSH37UMa9c58tdgVszUcZfytxa4fQ5TYHaJENCxUDe9SdL"

// vectorTime returns the vector's "current time"
func vectorTime(t *testing.T) time.Time {

	t.Helper()

	result, err := time.Parse(time.RFC3339, vectorCreated)
	require.NoError(t, err)

	return result
}

// TestSign_FEP8b32Vector confirms that Sign reproduces every value of FEP-8b32's signing scenario
func TestSign_FEP8b32Vector(t *testing.T) {

	privateKey := testPrivateKey(t)
	document := parseDocument(t, vectorDocument)

	// The key is the one the vector's actor publishes
	publicKey, isEd25519 := privateKey.Public().(ed25519.PublicKey)
	require.True(t, isEd25519)
	require.Equal(t, vectorPublicKey, EncodeEd25519PublicKey(publicKey))

	signed, err := Sign(document, vectorKeyID, privateKey, vectorTime(t))
	require.NoError(t, err)

	// The proof is the vector's, field for field
	proof, isMap := signed[vocab.PropertyProof].(mapof.Any)
	require.True(t, isMap)
	require.Equal(t, vectorProofValue, proof[vocab.PropertyProofValue])
	require.Equal(t, "DataIntegrityProof", proof[vocab.PropertyType])
	require.Equal(t, "eddsa-jcs-2022", proof[vocab.PropertyCryptosuite])
	require.Equal(t, "assertionMethod", proof[vocab.PropertyProofPurpose])
	require.Equal(t, vectorKeyID, proof[vocab.PropertyVerificationMethod])
	require.Equal(t, vectorCreated, proof[vocab.PropertyCreated])
	require.Equal(t, []any{vocab.ContextTypeActivityStreams, vocab.ContextTypeDataIntegrity}, proof[vocab.AtContext])
	require.Len(t, proof, 7)

	// Everything but the proof is the document that went in
	require.Equal(t, document, roundTrip(t, mapof.Any(withoutKey(signed, vocab.PropertyProof))))

	// A receiving server verifies it
	require.True(t, verifyProof(roundTrip(t, signed), publicKey))
}

// TestSign_FEP8b32Vector_Steps confirms each intermediate value the vector publishes
func TestSign_FEP8b32Vector_Steps(t *testing.T) {

	document := parseDocument(t, vectorDocument)

	options := mapof.Any{
		vocab.AtContext:                  []any{vocab.ContextTypeActivityStreams, vocab.ContextTypeDataIntegrity},
		vocab.PropertyType:               vocab.SecurityTypeDataIntegrityProof,
		vocab.PropertyCryptosuite:        CryptosuiteEdDSAJCS2022,
		vocab.PropertyVerificationMethod: vectorKeyID,
		vocab.PropertyProofPurpose:       vocab.PropertyAssertionMethod,
		vocab.PropertyCreated:            vectorCreated,
	}

	canonicalDocument, err := canonicalize(document)
	require.NoError(t, err)
	require.Equal(t, vectorCanonicalDocument, string(canonicalDocument))

	canonicalOptions, err := canonicalize(options)
	require.NoError(t, err)
	require.Equal(t, vectorCanonicalOptions, string(canonicalOptions))

	hash, err := hashData(options, document)
	require.NoError(t, err)
	require.Equal(t, vectorCombinedHash, hex.EncodeToString(hash))
}

// TestVerifyProof_FEP8b32Vector confirms that the test verifier accepts the vector's own signed
// document, so it is a check on Sign and not a mirror of it
func TestVerifyProof_FEP8b32Vector(t *testing.T) {

	publicKey, isEd25519 := testPrivateKey(t).Public().(ed25519.PublicKey)
	require.True(t, isEd25519)

	signed := parseDocument(t, vectorDocument)
	signed[vocab.PropertyProof] = map[string]any{
		vocab.AtContext:                  []any{vocab.ContextTypeActivityStreams, vocab.ContextTypeDataIntegrity},
		vocab.PropertyType:               "DataIntegrityProof",
		vocab.PropertyCryptosuite:        "eddsa-jcs-2022",
		vocab.PropertyVerificationMethod: vectorKeyID,
		vocab.PropertyProofPurpose:       "assertionMethod",
		vocab.PropertyProofValue:         vectorProofValue,
		vocab.PropertyCreated:            vectorCreated,
	}

	require.True(t, verifyProof(signed, publicKey))

	// Any change to the document breaks it
	signed[vocab.PropertyID] = "https://server.example/activities/2"
	require.False(t, verifyProof(signed, publicKey))
}

// TestSign_LeavesTheDocumentUnchanged confirms that the caller's map, and every map inside it, is untouched
func TestSign_LeavesTheDocumentUnchanged(t *testing.T) {

	object := map[string]any{vocab.PropertyType: "Note", vocab.PropertyContent: "Hello"}
	document := mapof.Any{
		vocab.AtContext:      vocab.ContextTypeActivityStreams,
		vocab.PropertyType:   "Create",
		vocab.PropertyObject: object,
	}

	signed, err := Sign(document, vectorKeyID, testPrivateKey(t), time.Now())
	require.NoError(t, err)

	// The original still has its bare-string context and no proof
	require.Equal(t, vocab.ContextTypeActivityStreams, document[vocab.AtContext])
	require.NotContains(t, document, vocab.PropertyProof)
	require.Len(t, document, 3)

	// A change to the copy does not reach the original
	signedObject, isMap := signed[vocab.PropertyObject].(map[string]any)
	require.True(t, isMap)
	signedObject[vocab.PropertyContent] = "Changed"
	require.Equal(t, "Hello", object[vocab.PropertyContent])
}

// TestSign_Context confirms that the signed copy's @context always begins with the two contexts
// that Mastodon requires, keeps the document's others, and still verifies
func TestSign_Context(t *testing.T) {

	extension := map[string]any{"toot": "http://joinmastodon.org/ns#"}
	leading := []any{vocab.ContextTypeActivityStreams, vocab.ContextTypeDataIntegrity}

	cases := map[string]struct {
		context  any
		expected []any
	}{
		"Missing":         {nil, leading},
		"BareString":      {vocab.ContextTypeActivityStreams, leading},
		"ListOfOne":       {[]any{vocab.ContextTypeActivityStreams}, leading},
		"AlreadyComplete": {leading, leading},
		"WrongOrder":      {[]any{vocab.ContextTypeDataIntegrity, vocab.ContextTypeActivityStreams}, leading},
		"WithExtensions":  {[]any{vocab.ContextTypeActivityStreams, vocab.ContextTypeSecurity, extension}, append(leading[:2:2], vocab.ContextTypeSecurity, extension)},
		"OnlyAnExtension": {extension, append(leading[:2:2], extension)},
		"TypedStrings":    {[]string{vocab.ContextTypeActivityStreams, vocab.ContextTypeSecurity}, append(leading[:2:2], vocab.ContextTypeSecurity)},
	}

	privateKey := testPrivateKey(t)
	publicKey, _ := privateKey.Public().(ed25519.PublicKey)

	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {

			document := mapof.Any{vocab.PropertyType: "Create", vocab.PropertyID: "https://server.example/1"}

			if testCase.context != nil {
				document[vocab.AtContext] = testCase.context
			}

			signed, err := Sign(document, vectorKeyID, privateKey, time.Now())
			require.NoError(t, err)

			received := roundTrip(t, signed)
			require.Equal(t, testCase.expected, received[vocab.AtContext])
			require.Equal(t, testCase.expected, received.GetMap(vocab.PropertyProof)[vocab.AtContext])
			require.True(t, verifyProof(received, publicKey))
		})
	}
}

// TestSign_ReplacesAnExistingProof confirms that an old proof is dropped, not signed over
func TestSign_ReplacesAnExistingProof(t *testing.T) {

	privateKey := testPrivateKey(t)
	publicKey, _ := privateKey.Public().(ed25519.PublicKey)

	document := parseDocument(t, vectorDocument)
	document[vocab.PropertyProof] = map[string]any{vocab.PropertyProofValue: "zStale"}

	signed, err := Sign(document, vectorKeyID, privateKey, vectorTime(t))
	require.NoError(t, err)
	require.Equal(t, vectorProofValue, signed.GetMap(vocab.PropertyProof)[vocab.PropertyProofValue])
	require.True(t, verifyProof(roundTrip(t, signed), publicKey))
}

// TestSign_SurvivesReserialization confirms that a proof over hard values still verifies after a
// receiving server parses the document and writes it out again
func TestSign_SurvivesReserialization(t *testing.T) {

	privateKey := testPrivateKey(t)
	publicKey, _ := privateKey.Public().(ed25519.PublicKey)

	// JCS implementations disagree most on numbers and on text outside ASCII
	document := mapof.Any{
		vocab.AtContext:    vocab.ContextTypeActivityStreams,
		vocab.PropertyType: "Create",
		"content":          "Grüße, 世界 🌍 <b>&amp;</b>   \"quoted\" \\ \x7f",
		"naïve":            "ключ",
		"integer":          42,
		"negative":         -7,
		"safeInteger":      int64(9007199254740991),
		"decimal":          25.273962,
		"small":            1e-7,
		"large":            1.5e21,
		"zero":             0.0,
		"nothing":          nil,
		"flags":            []any{true, false, nil},
		"empty":            map[string]any{},
		"nested":           map[string]any{"b": []any{3, 2, 1}, "a": map[string]any{"z": 1, "y": 2}},
	}

	signed, err := Sign(document, vectorKeyID, privateKey, time.Now())
	require.NoError(t, err)

	// Once through the wire, and once more through a server that stores and forwards it
	received := roundTrip(t, signed)
	require.True(t, verifyProof(received, publicKey))
	require.True(t, verifyProof(roundTrip(t, received), publicKey))

	// The copy keeps each number as it was written
	serialized, err := json.Marshal(signed)
	require.NoError(t, err)
	require.Contains(t, string(serialized), `"safeInteger":9007199254740991`)
}

// TestSign_TamperedDocumentFails confirms that a change to any signed value breaks the proof
func TestSign_TamperedDocumentFails(t *testing.T) {

	privateKey := testPrivateKey(t)
	publicKey, _ := privateKey.Public().(ed25519.PublicKey)

	signed, err := Sign(parseDocument(t, vectorDocument), vectorKeyID, privateKey, vectorTime(t))
	require.NoError(t, err)

	changes := map[string]func(mapof.Any){
		"Content":  func(document mapof.Any) { document.GetMap(vocab.PropertyObject)[vocab.PropertyContent] = "Goodbye" },
		"Actor":    func(document mapof.Any) { document[vocab.PropertyActor] = "https://evil.example/users/mallory" },
		"NewField": func(document mapof.Any) { document["to"] = "https://www.w3.org/ns/activitystreams#Public" },
		"Created": func(document mapof.Any) {
			document.GetMap(vocab.PropertyProof)[vocab.PropertyCreated] = "2024-01-01T00:00:00Z"
		},
		"KeyID":     func(document mapof.Any) { document.GetMap(vocab.PropertyProof)[vocab.PropertyVerificationMethod] = "x" },
		"Signature": func(document mapof.Any) { document.GetMap(vocab.PropertyProof)[vocab.PropertyProofValue] = "z1111" },
	}

	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			received := roundTrip(t, signed)
			require.True(t, verifyProof(received, publicKey))

			change(received)
			require.False(t, verifyProof(received, publicKey))
		})
	}

	// And another actor's key verifies nothing
	otherKey, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	require.False(t, verifyProof(roundTrip(t, signed), otherKey))
}

// TestSign_Errors confirms that a request Sign cannot honor returns an error and no document
func TestSign_Errors(t *testing.T) {

	privateKey := testPrivateKey(t)
	document := parseDocument(t, vectorDocument)

	cases := map[string]struct {
		document           mapof.Any
		verificationMethod string
		privateKey         ed25519.PrivateKey
	}{
		"NoKey":          {document, vectorKeyID, nil},
		"ShortKey":       {document, vectorKeyID, privateKey[:ed25519.SeedSize]},
		"NoKeyID":        {document, "", privateKey},
		"NilDocument":    {nil, vectorKeyID, privateKey},
		"EmptyDocument":  {mapof.Any{}, vectorKeyID, privateKey},
		"Unserializable": {mapof.Any{"type": "Create", "bad": make(chan int)}, vectorKeyID, privateKey},
	}

	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			signed, err := Sign(testCase.document, testCase.verificationMethod, testCase.privateKey, time.Now())
			require.Error(t, err)
			require.Nil(t, signed)

			// RULE: An error never carries the key
			require.NotContains(t, err.Error(), string(privateKey))
		})
	}
}

// TestSign_UnsafeIntegers confirms that Sign refuses an integer that JCS would round, wherever
// it sits, because Mastodon hashes its exact digits and would refuse the proof
func TestSign_UnsafeIntegers(t *testing.T) {

	privateKey := testPrivateKey(t)
	publicKey, _ := privateKey.Public().(ed25519.PublicKey)

	refused := map[string]any{
		"JustPast":       int64(9007199254740993),
		"JustPastBelow":  int64(-9007199254740993),
		"NineteenDigits": int64(1234567890123456789),
		"MaxInt64":       int64(9223372036854775807),
		"MinInt64":       int64(-9223372036854775808),
		"MaxUint64":      uint64(18446744073709551615),
		"AsWritten":      json.Number("12345678901234567890"),
		"PastEveryFloat": json.Number("1" + strings.Repeat("0", 400)),
		"InsideAnObject": map[string]any{"a": map[string]any{"b": int64(9007199254740993)}},
		"InsideAList":    []any{1, []any{2, int64(9007199254740993)}},
	}

	for name, value := range refused {
		t.Run("Refused/"+name, func(t *testing.T) {
			signed, err := Sign(mapof.Any{vocab.PropertyType: "Create", "value": value}, vectorKeyID, privateKey, time.Now())
			require.True(t, derp.IsInternal(err))
			require.Nil(t, signed)
		})
	}

	accepted := map[string]any{
		"Largest":          int64(9007199254740991),
		"Smallest":         int64(-9007199254740991),
		"TwoToThe53":       int64(9007199254740992),
		"TwoToThe60":       int64(1152921504606847000),
		"FloatOfSixtyBits": float64(1 << 60),
		"Zero":             0,
		"NegativeZero":     json.Number("-0"),
		"LargeFloat":       1.5e300,
		"FloatPastTheEdge": 9007199254740993.0,
		"WrittenAsAFloat":  json.Number("12345678901234567890.0"),
		"WrittenWithAnE":   json.Number("1E30"),
		"AsAString":        "12345678901234567890",
		"InAnOldProofOnly": "see below",
	}

	for name, value := range accepted {
		t.Run("Accepted/"+name, func(t *testing.T) {

			document := mapof.Any{vocab.PropertyType: "Create", "value": value}

			// An old proof is dropped before anything is checked, so its numbers do not count
			if name == "InAnOldProofOnly" {
				document[vocab.PropertyProof] = map[string]any{"nonce": int64(9007199254740993)}
			}

			signed, err := Sign(document, vectorKeyID, privateKey, time.Now())
			require.NoError(t, err)
			require.True(t, verifyProof(roundTrip(t, signed), publicKey))
		})
	}
}

// TestSign_CreatedIsUTC confirms that the proof's time is written in UTC, whatever zone it arrived in
func TestSign_CreatedIsUTC(t *testing.T) {

	zone := time.FixedZone("UTC-8", -8*60*60)
	created := time.Date(2026, 11, 30, 16, 5, 9, 123456789, zone)

	signed, err := Sign(parseDocument(t, vectorDocument), vectorKeyID, testPrivateKey(t), created)
	require.NoError(t, err)
	require.Equal(t, "2026-12-01T00:05:09Z", signed.GetMap(vocab.PropertyProof)[vocab.PropertyCreated])
}

// FuzzSign confirms that no document makes Sign panic, and that it returns a document or an
// error, never both. Every document it does sign must verify.
func FuzzSign(f *testing.F) {

	f.Add([]byte(vectorDocument), vectorKeyID)
	f.Add([]byte(`{"@context":{"a":"b"},"n":1e400}`), "k")
	f.Add([]byte(`{"@context":[[],null,1],"proof":"x","\u0000":"\ud800"}`), "k")
	f.Add([]byte(`{"n":12345678901234567890,"m":-0,"f":0.1e-999}`), "")
	f.Add([]byte(`{}`), vectorKeyID)

	seed := make([]byte, ed25519.SeedSize)
	privateKey := ed25519.NewKeyFromSeed(seed)
	publicKey, _ := privateKey.Public().(ed25519.PublicKey)

	f.Fuzz(func(t *testing.T, body []byte, verificationMethod string) {

		document := mapof.NewAny()

		if err := json.Unmarshal(body, &document); err != nil {
			return
		}

		signed, err := Sign(document, verificationMethod, privateKey, time.Unix(0, 0))

		if err != nil {
			require.Nil(t, signed)
			return
		}

		require.NotNil(t, signed)

		received := mapof.NewAny()
		serialized, err := json.Marshal(signed)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(serialized, &received))
		require.True(t, verifyProof(received, publicKey))

		// The package's own verifier accepts it too, as Sign returned it and as it is received
		require.NoError(t, VerifySignature(streams.NewDocument(map[string]any(signed)), publicKey, time.Unix(0, 0)))
		require.NoError(t, VerifySignature(streams.NewDocument(map[string]any(received)), publicKey, time.Unix(0, 0)))

		// RULE: Nothing Sign accepts holds an integer that another verifier would read differently
		require.False(t, hasUnsafeInteger(map[string]any(signed)))
	})
}
