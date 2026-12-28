package proof

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"time"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/benpate/uri"
)

// Verify confirms that the document carries a proof made with a key that its own actor
// publishes, and returns that actor's ID. It says nothing about objects inside the document.
func Verify(document streams.Document) (string, error) {

	const location = "hannibal.proof.Verify"

	// RULE: One object. A list reads as its first item, which would leave the others unverified.
	if !document.IsMap() {
		return "", derp.Validation("Document must be a single object")
	}

	// RULE: The document must name one actor, because that is whose key the proof must use
	signerID := signer(document)

	if signerID == "" {
		return "", derp.Validation("Document must name exactly one actor, and attribute itself to no other")
	}

	// RULE: An actor that cannot be loaded has no key to check, so there is no proof to judge
	if !uri.IsValidURL(signerID) {
		return "", derp.Validation("Document's actor must be a web address that can be loaded", signerID)
	}

	proof, err := proofOf(document)

	if err != nil {
		return "", derp.Wrap(err, location, "Reading proof")
	}

	// RULE: Check the key's origin before fetching anything, so a forged proof costs no request
	verificationMethod := proof.VerificationMethod().UnsafeStringStrict()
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

	if err := VerifySignature(document, publicKey, time.Now()); err != nil {
		return "", derp.Wrap(err, location, "Verifying proof", signerID)
	}

	// Trust, but verify
	return signerID, nil
}

// FindEd25519PublicKey returns the Multikey that an actor lists under `assertionMethod` with the
// given id, on the actor's own origin and under its control. A key listed by URL is loaded.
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

		// A key listed by URL is loaded, and only this one is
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
// private key, and has not expired by now. It does not check who the key belongs to, which Verify does.
func VerifySignature(document streams.Document, publicKey ed25519.PublicKey, now time.Time) error {

	const location = "hannibal.proof.VerifySignature"

	// RULE: ed25519.Verify panics on a key of any other length
	if len(publicKey) != ed25519.PublicKeySize {
		return derp.Internal(location, "Public key must be an Ed25519 key")
	}

	// RULE: One object. A list reads as its first item, which would leave the others unverified.
	if !document.IsMap() {
		return derp.Validation("Document must be a single object")
	}

	proof, err := proofOf(document)

	if err != nil {
		return derp.Wrap(err, location, "Reading proof")
	}

	// RULE: Only the one cryptosuite, used to assert authorship, and not yet expired. Each name is
	// compared as written, because a sanitized value would let two spellings pass as one.
	if proof.Get(vocab.PropertyType).UnsafeStringStrict() != vocab.SecurityTypeDataIntegrityProof {
		return derp.Forbidden(location, "Proof must be a DataIntegrityProof")
	}

	if proof.Cryptosuite().UnsafeStringStrict() != CryptosuiteEdDSAJCS2022 {
		return derp.Forbidden(location, "Proof must use the eddsa-jcs-2022 cryptosuite")
	}

	if proof.ProofPurpose().UnsafeStringStrict() != vocab.PropertyAssertionMethod {
		return derp.Forbidden(location, "Proof purpose must be assertionMethod")
	}

	if isExpired(proof, now) {
		return derp.Forbidden(location, "Proof has expired")
	}

	signature, err := decodeMultibase(proof.ProofValue().UnsafeStringStrict())

	if err != nil {
		return derp.Wrap(err, location, "Decoding proof value")
	}

	if len(signature) != ed25519.SignatureSize {
		return derp.Forbidden(location, "Proof value must be an Ed25519 signature")
	}

	// Split a copy of the document into the part that was signed and the options it was signed with
	unsecured, err := document.Head().Clone()

	if err != nil {
		return derp.Wrap(err, location, "Copying document")
	}

	unsecured.RemoveProperty(vocab.PropertyProof)

	configuration, err := proof.Clone()

	if err != nil {
		return derp.Wrap(err, location, "Copying proof")
	}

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
		return derp.Wrap(err, location, "Hashing document", derp.WithForbidden())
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

	result := oneID(signerOf(document))

	// RULE: An `attributedTo` beside an `actor` must name the same one, or the proof of
	// either could pass as the word of the other
	attributedTo := document.Get(vocab.PropertyAttributedTo)

	if attributedTo.IsNil() {
		return result
	}

	if oneID(attributedTo) != result {
		return ""
	}

	return result
}

// oneID returns the ID that a value names, and an empty string unless it names exactly one: a
// string, or an object whose `id` is a string, alone or as the only item of a list
func oneID(value streams.Document) string {

	// RULE: Exactly one. A list reads as its first item, which would hide a second actor.
	if value.Len() != 1 {
		return ""
	}

	item := value.Head()

	if item.IsString() {
		return item.ID()
	}

	// RULE: A nested list, or an `id` that is itself a list, also reads as its first item
	if !item.IsMap() {
		return ""
	}

	if !item.Get(vocab.PropertyID).IsString() {
		return ""
	}

	return item.ID()
}

// signerOf returns the `actor` of an activity, or the `attributedTo` of an object. A document
// with an `actor` property never falls back, whatever that property holds.
func signerOf(document streams.Document) streams.Document {

	// Get, and not Actor, which loads the actor that a bare URL names.  The map is read because
	// no accessor tells a null `actor` from a missing one.
	if _, exists := document.Map()[vocab.PropertyActor]; exists {
		return document.Get(vocab.PropertyActor)
	}

	return document.Get(vocab.PropertyAttributedTo)
}

// proofOf returns the one proof that a document carries
func proofOf(document streams.Document) (streams.Document, error) {

	result := document.Proof()

	if result.IsNil() {
		return streams.NilDocument(), derp.Validation("Document carries no proof")
	}

	// A list that holds one proof reads as that proof
	if result.Len() != 1 {
		return streams.NilDocument(), derp.Validation("Document must carry exactly one proof")
	}

	result = result.Head()

	if !result.IsMap() {
		return streams.NilDocument(), derp.Validation("Document must carry exactly one proof")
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
	if method.Get(vocab.PropertyType).UnsafeStringStrict() != vocab.SecurityTypeMultikey {
		return nil, derp.Forbidden(location, "Key must be a Multikey", verificationMethod)
	}

	if method.Controller().UnsafeStringStrict() != actorID {
		return nil, derp.Forbidden(location, "Key must be controlled by its actor", verificationMethod)
	}

	publicKey, err := DecodeEd25519PublicKey(method.PublicKeyMultibase().UnsafeStringStrict())

	if err != nil {
		return nil, derp.Wrap(err, location, "Decoding key", verificationMethod)
	}

	return publicKey, nil
}

// isExpired returns TRUE if a proof's `expires` value has passed, or is not an RFC 3339 time.
// A proof with no `expires` property never expires.
func isExpired(proof streams.Document, now time.Time) bool {

	// The map is read because no accessor tells an empty `expires`, such as `0`, `""`, or
	// `null`, from a missing one.
	if _, exists := proof.Map()[vocab.PropertyExpires]; !exists {
		return false
	}

	// RULE: Only a written time. Document.Time would read a bare number as a Unix time.
	expires := proof.Expires()

	if !expires.IsString() {
		return true
	}

	value, err := time.Parse(time.RFC3339, expires.UnsafeStringStrict())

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
