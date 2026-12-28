package validator

import (
	"net/http"
	"slices"

	"github.com/EmissarySocial/hannibal/sigs"
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/benpate/derp"
	"github.com/rs/zerolog/log"
)

// HTTPSig is a Validator that checks incoming HTTP requests
// using the HTTP signatures algorithm.
// https://docs.joinmastodon.org/spec/security/
type HTTPSig struct {
	keyFinder sigs.PublicKeyFinder
	client    streams.Client
	options   []sigs.VerifierOption
}

// NewHTTPSig returns a fully initialized HTTPSig validator. The provided
// keyFinder is OPTIONAL: if it is nil, the validator uses its default behavior
// of loading the signing Actor's public key from the inbound document. Any
// options are passed through to sigs.Verify on every request.
func NewHTTPSig(keyFinder sigs.PublicKeyFinder, options ...sigs.VerifierOption) HTTPSig {

	return HTTPSig{
		keyFinder: keyFinder,
		options:   options,
	}
}

// WithKeyFinder returns a copy of this validator that uses another key finder, and keeps its options
func (validator HTTPSig) WithKeyFinder(keyFinder sigs.PublicKeyFinder) HTTPSig {
	validator.keyFinder = keyFinder
	return validator
}

// WithClient returns a copy of this validator whose default key finder loads the activity's
// actor with the provided client. A validator with a key finder of its own never uses it.
func (validator HTTPSig) WithClient(client streams.Client) HTTPSig {
	validator.client = client
	return validator
}

// WithOptions returns a copy of this validator with more verifier options, applied after its own
func (validator HTTPSig) WithOptions(options ...sigs.VerifierOption) HTTPSig {
	validator.options = append(slices.Clone(validator.options), options...)
	return validator
}

// Validate uses the hannibal/sigs library to verify that the HTTP
// request is signed with a valid key, by the actor that the activity names.
func (validator HTTPSig) Validate(request *http.Request, activity *streams.Document) Result {

	// RULE: A missing activity names no actor for the signature to match
	if activity == nil {
		return ResultInvalid
	}

	// Try to use the KeyFinder configured in this Validator.
	keyFinder := validator.keyFinder

	// If none is provided, then use the default KeyFinder, which reads the key from the
	// activity's Actor.
	if keyFinder == nil {
		keyFinder = defaultKeyFinder(activity, validator.actorClient())
	}

	signature, result := validator.verify(request, keyFinder)

	if result != ResultValid {
		return result
	}

	// Actor who owns the signature must match the Actor in the Activity. The actor is read as
	// an ID, which loads nothing: `Actor()` is empty for a bare URL when the activity has no client.
	activityActorID := activity.ActorID()

	// RULE: An activity with no actor is refused. A key ID with no actor part would equal it.
	if activityActorID == "" {
		log.Trace().Msg("Hannibal Inbox: Activity names no Actor")
		return ResultInvalid
	}

	if signature.ActorID() != activityActorID {
		log.Trace().Str("signatureActor", signature.ActorID()).Str("activityActor", activityActorID).Msg("Hannibal Inbox: HTTP Signature Actor does not match Activity Actor")
		return ResultInvalid
	}

	log.Trace().Msg("Hannibal Inbox: HTTP Signature Verified")
	return ResultValid
}

// actorClient returns the client that the default key finder loads actors with. Without
// WithClient it is a new default client, because the activity may carry none.
func (validator HTTPSig) actorClient() streams.Client {

	if validator.client != nil {
		return validator.client
	}

	return streams.NewDefaultClient()
}

// HasKeyFinder returns TRUE if this validator was given a key finder of its own
func (validator HTTPSig) HasKeyFinder() bool {
	return validator.keyFinder != nil
}

// Signature verifies the request's HTTP signature and returns it. It says who signed the
// request, compares the signer to no one, and refuses every request unless it has a key finder.
func (validator HTTPSig) Signature(request *http.Request) (sigs.Signature, Result) {

	// RULE: Only a key finder the caller chose. The default finder reads the key from the
	// activity's actor, so that actor could name any key ID, and with it any signer.
	if validator.keyFinder == nil {
		return sigs.Signature{}, ResultInvalid
	}

	return validator.verify(request, validator.keyFinder)
}

// verify checks the request's HTTP signature against the key that the finder returns
func (validator HTTPSig) verify(request *http.Request, keyFinder sigs.PublicKeyFinder) (sigs.Signature, Result) {

	// RULE: A missing request carries no signature to verify, and is refused
	if request == nil {
		return sigs.Signature{}, ResultInvalid
	}

	if !sigs.HasSignature(request) {
		return sigs.Signature{}, ResultUnknown
	}

	// Note whether the key could be found, which is not the same as a signature that is wrong
	keyNotFound := false

	findKey := func(keyID string) (sigs.PublicKey, error) {

		key, err := keyFinder(keyID)

		if err != nil {
			keyNotFound = true
		}

		return key, err
	}

	// Verify the request using the signer's public key
	signature, err := sigs.Verify(request, findKey, validator.options...)

	// RULE: A signature whose key cannot be found proves nothing either way, so the next
	// validator decides. A deleted account signs its last Delete with a key that is already gone.
	if (err != nil) && keyNotFound {
		log.Trace().Err(err).Msg("Hannibal Inbox: Signing key could not be found")
		return sigs.Signature{}, ResultUnknown
	}

	if err != nil {
		log.Trace().Err(err).Msg("Hannibal Inbox: Error verifying HTTP Signature")
		return sigs.Signature{}, ResultInvalid
	}

	return signature, ResultValid
}

// defaultKeyFinder looks up a public key in the document of the activity's actor, who is then
// its owner. It loads the actor with the client it is given, and not with the activity's own.
func defaultKeyFinder(activity *streams.Document, client streams.Client) sigs.PublicKeyFinder {

	const location = "hannibal.validator.defaultKeyFinder"

	return func(keyID string) (sigs.PublicKey, error) {

		// RULE: The actor is read as an ID, which loads nothing. `Actor()` is empty for a bare
		// URL when the activity has no client, and then no key could ever be found.
		actorID := activity.ActorID()
		actor, err := client.Load(actorID)

		if err != nil {
			return sigs.PublicKey{}, derp.Wrap(err, location, "Retrieving Actor from ActivityPub activity", actorID)
		}

		// RULE: The document must be the actor that was asked for. A redirect, or a server that
		// answers with another actor's document, would otherwise supply that actor's keys.
		if actor.ID() != actorID {
			return sigs.PublicKey{}, derp.BadRequest(location, "Actor document must have the ID it was loaded from", actorID, actor.ID())
		}

		// Search the Actor's public keys for the one that matches the provided keyID
		for key := range actor.PublicKey().Range() {

			// RULE: Only a key that the actor's document embeds. A key listed by its URL
			// would be loaded from that URL, and a key document proves no owner.
			if !key.IsMap() {
				continue
			}

			// Verify that the key ID retrieved from the Actor matches the key ID provided in the Signature
			// Without this step, it is possible for an attacker to sign a request with a key that does not belong to the Actor.
			if key.ID() == keyID {

				// The actor's own document lists this key, so the actor is its owner
				return sigs.PublicKey{PEM: key.PublicKeyPEM(), Owner: actorID}, nil
			}
		}

		// If none match, then return a (hopefully informative) error.
		log.Trace().Str("keyId", keyID).Msg("Hannibal Inbox: Could not find remote actor's public key")
		return sigs.PublicKey{}, derp.BadRequest(location, "Actor must publish the key used to sign this request", actor.ID(), keyID)
	}
}
