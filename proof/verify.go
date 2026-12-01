package proof

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"time"

	"github.com/benpate/derp"
	"github.com/benpate/hannibal/streams"
	"github.com/benpate/hannibal/vocab"
)

// Verify confirms that the document carries a proof made with a key that its own actor
// publishes, and returns that actor's ID. It says nothing about objects inside the document.
func Verify(document streams.Document) (string, error) {

	const location = "hannibal.proof.Verify"

	// RULE: The document must name one actor, because that is whose key the proof must use
	signerID := signer(document)

	if signerID == "" {
		return "", derp.Forbidden(location, "Document must name exactly one actor")
	}

	proof, err := proofOf(document)

	if err != nil {
		return "", derp.Wrap(err, location, "Reading proof")
	}

	// RULE: Check the key's origin before fetching anything, so a forged proof costs no request
	verificationMethod := proof.VerificationMethod().UnsafeString()
	signerDocument := signerOf(document)

	if !signerDocument.IsSameOrigin(verificationMethod) {
		return "", derp.Forbidden(location, "Proof must use a key on its actor's own origin", signerID)
	}

	// Load the actor by ID, even when the document embeds one, and read the key it publishes
	actor, err := signerDocument.Load()

	if err != nil {
		return "", derp.Wrap(err, location, "Loading actor", signerID)
	}

	// RULE: The answer must be the actor that was asked for, whatever the other server sent
	if actor.ID() != signerID {
		return "", derp.Forbidden(location, "Actor document must carry its own id", signerID)
	}

	publicKey, err := FindEd25519PublicKey(actor, verificationMethod)

	if err != nil {
		return "", derp.Wrap(err, location, "Finding key", signerID)
	}

	if err := VerifySignature(document, publicKey); err != nil {
		return "", derp.Wrap(err, location, "Verifying proof", signerID)
	}

	// Trust, but verify
	return signerID, nil
}

// FindEd25519PublicKey returns the key that an actor publishes under `assertionMethod` with the
// given id. The key must be a Multikey that the actor controls, on the actor's own origin.
// A key that the actor lists by URL is loaded.
func FindEd25519PublicKey(actor streams.Document, verificationMethod string) (ed25519.PublicKey, error) {

	const location = "hannibal.proof.FindEd25519PublicKey"

	// RULE: Same origin, and listed by the actor itself. The origin alone is not enough, because
	// one server hosts many actors, and each of them can publish a key there.
	actorID := actor.ID()

	if actorID == "" {
		return nil, derp.Forbidden(location, "Actor must have an id")
	}

	if !actor.IsSameOrigin(verificationMethod) {
		return nil, derp.Forbidden(location, "Key must be on its actor's own origin", verificationMethod)
	}

	for method := range actor.AssertionMethod().Range() {

		if method.ID() != verificationMethod {
			continue
		}

		// A key listed by URL is loaded. Only this one is, so a proof costs two requests at most.
		if method.IsString() {

			loaded, err := method.Load()

			if err != nil {
				return nil, derp.Wrap(err, location, "Loading key", verificationMethod)
			}

			method = loaded
		}

		return multikey(method, actorID, verificationMethod)
	}

	return nil, derp.Forbidden(location, "Actor does not publish this key", verificationMethod)
}

// VerifySignature confirms that the document's eddsa-jcs-2022 proof was made with the matching
// private key. It does not check who the key belongs to, which Verify does.
func VerifySignature(document streams.Document, publicKey ed25519.PublicKey) error {

	const location = "hannibal.proof.VerifySignature"

	// RULE: ed25519.Verify panics on a key of any other length
	if len(publicKey) != ed25519.PublicKeySize {
		return derp.Internal(location, "Public key must be an Ed25519 key")
	}

	proof, err := proofOf(document)

	if err != nil {
		return derp.Wrap(err, location, "Reading proof")
	}

	// RULE: Only the one cryptosuite, used to assert authorship, and not yet expired
	if proof.Type() != vocab.SecurityTypeDataIntegrityProof {
		return derp.Forbidden(location, "Proof must be a DataIntegrityProof")
	}

	if proof.Cryptosuite() != CryptosuiteEdDSAJCS2022 {
		return derp.Forbidden(location, "Proof must use the eddsa-jcs-2022 cryptosuite")
	}

	if proof.ProofPurpose() != vocab.PropertyAssertionMethod {
		return derp.Forbidden(location, "Proof purpose must be assertionMethod")
	}

	if isExpired(proof.Get(vocab.PropertyExpires), time.Now()) {
		return derp.Forbidden(location, "Proof has expired")
	}

	signature, err := decodeMultibase(proof.Get(vocab.PropertyProofValue).UnsafeString())

	if err != nil {
		return derp.Wrap(err, location, "Decoding proof value")
	}

	if len(signature) != ed25519.SignatureSize {
		return derp.Forbidden(location, "Proof value must be an Ed25519 signature")
	}

	// Split a copy of the document into the part that was signed and the options it was signed with
	unsecured := document.Head().Clone()
	unsecured.RemoveProperty(vocab.PropertyProof)

	configuration := proof.Clone()
	configuration.RemoveProperty(vocab.PropertyProofValue)

	// RULE: The proof's @context must begin the document's, and is the one that was hashed
	if contexts := proof.AtContext(); contexts.NotNil() {

		if !beginsWith(unsecured.AtContext().Slice(), contexts.Slice()) {
			return derp.Forbidden(location, "Document @context must begin with the proof's @context")
		}

		unsecured.SetProperty(vocab.AtContext, configuration.AtContext().Value())
	}

	hash, err := hashData(configuration.Map(), unsecured.Map())

	if err != nil {
		return derp.Wrap(err, location, "Hashing document")
	}

	if !ed25519.Verify(publicKey, hash, signature) {
		return derp.Forbidden(location, "Proof does not match the document")
	}

	// These are the droids we were looking for
	return nil
}

// signer returns the ID of the one actor that must have made a document's proof, and an empty
// string unless there is exactly one
func signer(document streams.Document) string {

	result := signerOf(document)

	// RULE: Exactly one. A list reads as its first item, which would hide a second actor.
	if result.Len() != 1 {
		return ""
	}

	return result.ID()
}

// signerOf returns the `actor` of an activity, or the `attributedTo` of an object. A document
// with an `actor` property never falls back, whatever that property holds.
func signerOf(document streams.Document) streams.Document {

	// Get, and not Actor, which loads the actor that a bare URL names
	if _, exists := document.Map()[vocab.PropertyActor]; exists {
		return document.Get(vocab.PropertyActor)
	}

	return document.Get(vocab.PropertyAttributedTo)
}

// proofOf returns the one proof that a document carries
func proofOf(document streams.Document) (streams.Document, error) {

	const location = "hannibal.proof.proofOf"

	result := document.Proof()

	if result.IsNil() {
		return streams.NilDocument(), derp.Forbidden(location, "Document carries no proof")
	}

	// A list that holds one proof reads as that proof
	if result.Len() != 1 {
		return streams.NilDocument(), derp.Forbidden(location, "Document must carry exactly one proof")
	}

	result = result.Head()

	if !result.IsMap() {
		return streams.NilDocument(), derp.Forbidden(location, "Document must carry exactly one proof")
	}

	return result, nil
}

// multikey returns the Ed25519 key that a Multikey document holds, once it is confirmed to be
// the key that was asked for and to belong to the actor
func multikey(method streams.Document, actorID string, verificationMethod string) (ed25519.PublicKey, error) {

	const location = "hannibal.proof.multikey"

	// RULE: A loaded key must be the one that was asked for, whatever the other server answered
	if method.ID() != verificationMethod {
		return nil, derp.Forbidden(location, "Key document must carry its own id", verificationMethod)
	}

	// RULE: Only a Multikey that names this actor as its controller
	if method.Get(vocab.PropertyType).UnsafeString() != vocab.SecurityTypeMultikey {
		return nil, derp.Forbidden(location, "Key must be a Multikey", verificationMethod)
	}

	if method.Controller().UnsafeString() != actorID {
		return nil, derp.Forbidden(location, "Key must be controlled by its actor", verificationMethod)
	}

	publicKey, err := DecodeEd25519PublicKey(method.Get(vocab.PropertyPublicKeyMultibase).UnsafeString())

	if err != nil {
		return nil, derp.Wrap(err, location, "Decoding key", verificationMethod)
	}

	return publicKey, nil
}

// isExpired returns TRUE if a proof's `expires` value has passed, or is not an RFC 3339 time.
// A proof with no such value never expires.
func isExpired(expires streams.Document, now time.Time) bool {

	if expires.IsNil() {
		return false
	}

	// RULE: Only a written time. Document.Time would read a bare number as a Unix time.
	if !expires.IsString() {
		return true
	}

	value, err := time.Parse(time.RFC3339, expires.UnsafeString())

	if err != nil {
		return true
	}

	return !now.Before(value)
}

// beginsWith returns TRUE if the list starts with every item of the prefix, in the same order
func beginsWith(list []any, prefix []any) bool {

	if len(list) < len(prefix) {
		return false
	}

	// Compare as JSON, so that a map matches whichever Go type holds it
	expected, err := json.Marshal(prefix)

	if err != nil {
		return false
	}

	actual, err := json.Marshal(list[:len(prefix)])

	if err != nil {
		return false
	}

	return bytes.Equal(expected, actual)
}
