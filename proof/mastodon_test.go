package proof

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/rosetta/mapof"
	"github.com/gowebpki/jcs"
	"github.com/stretchr/testify/require"
)

/******************************************
 * Test Verifier
 *
 * A second implementation of eddsa-jcs-2022, written as Mastodon
 * verifies it (object_integrity_proof.rb, read 2026-11-30), so the
 * tests check Sign against something other than itself.
 ******************************************/

// verifyProof returns TRUE if the document carries a proof that the public key verifies, by Mastodon's rules
func verifyProof(document map[string]any, publicKey ed25519.PublicKey) bool {

	proofValue, isMap := document[vocab.PropertyProof].(map[string]any)

	if !isMap {
		return false
	}

	// Split the document into the part that was signed, the options, and the signature
	unsecured := withoutKey(document, vocab.PropertyProof)
	options := withoutKey(proofValue, vocab.PropertyProofValue)
	encoded, _ := proofValue[vocab.PropertyProofValue].(string)
	signature, err := decodeMultibase(encoded)

	if err != nil {
		return false
	}

	// Mastodon requires the proof's @context to begin the document's, then hashes the proof's own
	if proofContexts, exists := options[vocab.AtContext]; exists {

		prefix, prefixIsList := proofContexts.([]any)
		contexts, isList := unsecured[vocab.AtContext].([]any)

		if !prefixIsList || !isList || len(contexts) < len(prefix) {
			return false
		}

		if !reflect.DeepEqual(contexts[:len(prefix)], prefix) {
			return false
		}

		unsecured[vocab.AtContext] = proofContexts
	}

	optionsHash := sha256.Sum256(mustCanonicalize(options))
	documentHash := sha256.Sum256(mustCanonicalize(unsecured))

	return ed25519.Verify(publicKey, append(optionsHash[:], documentHash[:]...), signature)
}

// withoutKey returns a shallow copy of the map that leaves out one key
func withoutKey(value map[string]any, key string) map[string]any {

	result := make(map[string]any, len(value))

	for name, item := range value {
		if name != key {
			result[name] = item
		}
	}

	return result
}

// mustCanonicalize returns the canonical JSON of a value, and nil if it has none
func mustCanonicalize(value map[string]any) []byte {

	serialized, err := json.Marshal(value)

	if err != nil {
		return nil
	}

	canonical, err := jcs.Transform(serialized)

	if err != nil {
		return nil
	}

	return canonical
}

// parseDocument reads JSON as a receiving server would, with every number as a float64
func parseDocument(t *testing.T, value string) mapof.Any {

	t.Helper()

	result := mapof.NewAny()
	require.NoError(t, json.Unmarshal([]byte(value), &result))

	return result
}

// roundTrip returns the document as a receiving server reads it from the wire
func roundTrip(t *testing.T, document mapof.Any) mapof.Any {

	t.Helper()

	serialized, err := json.Marshal(document)
	require.NoError(t, err)

	return parseDocument(t, string(serialized))
}

// testPrivateKey returns the Ed25519 key that FEP-8b32's test vector signs with
func testPrivateKey(t *testing.T) ed25519.PrivateKey {

	t.Helper()

	// The vector writes the seed as a multibase value with the ed25519-priv multicodec prefix
	decoded, err := decodeMultibase(vectorSecretKey)
	require.NoError(t, err)
	require.True(t, bytes.HasPrefix(decoded, []byte{0x80, 0x26}))
	require.Len(t, decoded, 2+ed25519.SeedSize)

	return ed25519.NewKeyFromSeed(decoded[2:])
}
