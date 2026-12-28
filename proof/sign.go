package proof

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/benpate/rosetta/mapof"
	"github.com/gowebpki/jcs"
)

// Sign returns a copy of the document that carries an eddsa-jcs-2022 integrity proof, made with
// the private key whose public half is published at verificationMethod. The document is not changed.
func Sign(document mapof.Any, verificationMethod string, privateKey ed25519.PrivateKey, created time.Time) (mapof.Any, error) {

	const location = "hannibal.proof.Sign"

	// RULE: ed25519.Sign panics on a key of any other length
	if len(privateKey) != ed25519.PrivateKeySize {
		return nil, derp.Internal(location, "Private key must be an Ed25519 key")
	}

	// RULE: A proof that names no key can never be verified
	if verificationMethod == "" {
		return nil, derp.Internal(location, "Verification method is required")
	}

	if len(document) == 0 {
		return nil, derp.Internal(location, "Document is required")
	}

	// Copy the document, because other deliveries may share the caller's map
	signed, err := clone(document)

	if err != nil {
		return nil, derp.Wrap(err, location, "Copying document")
	}

	// A proof the document already carries is replaced, never signed over
	delete(signed, vocab.PropertyProof)

	// RULE: No integer that JCS would round. Other verifiers hash its exact digits, so the
	// proof would fail there.
	if hasUnsafeInteger(map[string]any(signed)) {
		return nil, derp.Internal(location, "Document holds an integer that JCS cannot write exactly. Send it as a string.")
	}

	contexts := proofContext(signed[vocab.AtContext])
	signed[vocab.AtContext] = contexts

	// RULE: The proof repeats the document's whole @context, as the cryptosuite's algorithm says,
	// so a verifier that swaps one for the other hashes the same bytes
	options := mapof.Any{
		vocab.AtContext:                  slices.Clone(contexts),
		vocab.PropertyType:               vocab.SecurityTypeDataIntegrityProof,
		vocab.PropertyCryptosuite:        CryptosuiteEdDSAJCS2022,
		vocab.PropertyVerificationMethod: verificationMethod,
		vocab.PropertyProofPurpose:       vocab.PropertyAssertionMethod,
		vocab.PropertyCreated:            created.UTC().Format(time.RFC3339),
	}

	// Sign the hash of the options followed by the hash of the document
	hash, err := hashData(options, signed)

	if err != nil {
		return nil, derp.Wrap(err, location, "Hashing document")
	}

	options[vocab.PropertyProofValue] = encodeMultibase(ed25519.Sign(privateKey, hash))
	signed[vocab.PropertyProof] = options

	// Signed, sealed, delivered
	return signed, nil
}

// clone returns a deep copy of the document, made through JSON, with every number kept as written
func clone(document mapof.Any) (mapof.Any, error) {

	const location = "hannibal.proof.clone"

	serialized, err := json.Marshal(document)

	if err != nil {
		return nil, derp.Wrap(err, location, "Serializing document")
	}

	// RULE: UseNumber, so that an integer above 2^53 is seen as written, and not already rounded
	decoder := json.NewDecoder(bytes.NewReader(serialized))
	decoder.UseNumber()

	result := mapof.NewAny()

	if err := decoder.Decode(&result); err != nil {
		return nil, derp.Wrap(err, location, "Reading document")
	}

	return result, nil
}

// hasUnsafeInteger returns TRUE if a cloned value holds, at any depth, an integer that a
// float64 cannot hold exactly
func hasUnsafeInteger(value any) bool {

	switch typed := value.(type) {

	case map[string]any:
		for _, item := range typed {
			if hasUnsafeInteger(item) {
				return true
			}
		}

	case []any:
		for _, item := range typed {
			if hasUnsafeInteger(item) {
				return true
			}
		}

	case json.Number:
		return isUnsafeInteger(typed.String())
	}

	return false
}

// proofContext returns a document's @context as a list that begins with the ActivityStreams and
// data-integrity contexts, followed by every other context the document already named
func proofContext(context any) []any {

	result := []any{vocab.ContextTypeActivityStreams, vocab.ContextTypeDataIntegrity}

	// A document names one context, or a list of them
	existing, isList := context.([]any)

	if !isList && context != nil {
		existing = []any{context}
	}

	for _, item := range existing {

		// The two leading contexts are already in place
		if item == vocab.ContextTypeActivityStreams || item == vocab.ContextTypeDataIntegrity {
			continue
		}

		result = append(result, item)
	}

	return result
}

// isUnsafeInteger returns TRUE if a JSON number is written as an integer whose digits JCS
// would change, which is every integer that a float64 cannot hold exactly
func isUnsafeInteger(number string) bool {

	// A number with a fraction or an exponent is a float to every reader, and rounds the same way
	if strings.ContainsAny(number, ".eE") {
		return false
	}

	value, err := strconv.ParseFloat(number, 64)

	if err != nil {
		return true
	}

	// Zero is written as `0`, whatever its sign
	if value == 0 {
		return false
	}

	canonical, err := jcs.NumberToJSON(value)

	if err != nil {
		return true
	}

	return canonical != number
}

// hashData returns the SHA-256 hash of the canonical options, followed by that of the canonical document
func hashData(options mapof.Any, document mapof.Any) ([]byte, error) {

	const location = "hannibal.proof.hashData"

	optionsHash, err := canonicalHash(options)

	if err != nil {
		return nil, derp.Wrap(err, location, "Hashing proof options")
	}

	documentHash, err := canonicalHash(document)

	if err != nil {
		return nil, derp.Wrap(err, location, "Hashing document")
	}

	return slices.Concat(optionsHash, documentHash), nil
}

// canonicalHash returns the SHA-256 hash of a value's canonical JSON
func canonicalHash(value mapof.Any) ([]byte, error) {

	canonical, err := canonicalize(value)

	if err != nil {
		return nil, err
	}

	hash := sha256.Sum256(canonical)
	return hash[:], nil
}

// canonicalize returns a value as canonical JSON (JCS, RFC 8785)
func canonicalize(value mapof.Any) ([]byte, error) {

	const location = "hannibal.proof.canonicalize"

	serialized, err := json.Marshal(value)

	if err != nil {
		return nil, derp.Wrap(err, location, "Serializing value")
	}

	canonical, err := jcs.Transform(serialized)

	if err != nil {
		return nil, derp.Wrap(err, location, "Canonicalizing value")
	}

	return canonical, nil
}
