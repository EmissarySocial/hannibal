package router

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httputil"
	"reflect"
	"slices"

	"github.com/EmissarySocial/hannibal/sigs"
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/validator"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/benpate/re"
	"github.com/rs/zerolog/log"
)

// StatusContinue means that ReceiveRequest validated the activity, and the caller handles it
const StatusContinue = "CONTINUE"

// StatusAccepted means that a validator took the activity for later work, so the caller answers
// 202 Accepted and does not handle it
const StatusAccepted = "ACCEPTED"

// ReceiveRequest reads an incoming HTTP request and returns a parsed and validated ActivityPub
// activity, with StatusContinue or StatusAccepted. On error, the Document and status are empty.
func ReceiveRequest(request *http.Request, client streams.Client, options ...Option) (streams.Document, string, error) {

	const location = "hannibal.router.ReceiveRequest"

	config := NewReceiveConfig(options...)

	// RULE: A nil validator is a broken chain, so the request is refused rather than skipping it
	if hasNilValidator(config.Validators) {
		return streams.Document{}, "", derp.Internal(location, "Validator chain must not contain a nil validator")
	}

	activity, err := readActivity(request, client, config)

	if err != nil {
		return streams.Document{}, "", derp.Wrap(err, location, "Reading activity")
	}

	// Validate the activity using injected Validators
	switch validateRequest(request, &activity, config.Validators) {

	// A validator has taken the activity, so the caller gets nothing to handle
	case validator.ResultAccepted:
		return streams.Document{}, StatusAccepted, nil

	// Return the parsed activity to the caller (vöïlä!)
	case validator.ResultValid:
		return activity, StatusContinue, nil
	}

	log.Trace().Msg("Hannibal Router: Received activity is not valid")
	return streams.Document{}, "", derp.Unauthorized(location, "Cannot validate received activity", activity.ID(), activity.ActorID())
}

// ReceiveSigned reads an incoming HTTP request and returns its activity with the HTTP signature
// that delivered it. The signer need not be the activity's actor: the caller compares the two.
func ReceiveSigned(request *http.Request, client streams.Client, options ...Option) (streams.Document, sigs.Signature, error) {

	const location = "hannibal.router.ReceiveSigned"

	config := NewReceiveConfig(options...)

	// RULE: A nil validator is a broken chain, so the request is refused rather than skipping it
	if hasNilValidator(config.Validators) {
		return streams.NilDocument(), sigs.Signature{}, derp.Internal(location, "Validator chain must not contain a nil validator")
	}

	activity, err := readActivity(request, client, config)

	if err != nil {
		return streams.NilDocument(), sigs.Signature{}, derp.Wrap(err, location, "Reading activity")
	}

	// RULE: The caller says how keys are found. The default finder reads the activity's actor,
	// who is not the signer here, so it could be made to name any signer.
	if missingKeyFinder(config.Validators) {
		return streams.NilDocument(), sigs.Signature{}, derp.Internal(location, "ReceiveSigned requires WithPublicKeyFinder, or an HTTPSig validator that has a key finder")
	}

	// RULE: Only a verified signature. An unsigned request, and one whose key cannot be found,
	// are refused, because nothing else here says who delivered the activity.
	signature, isSigned := verifySignature(request, &activity, config.Validators)

	if !isSigned {
		log.Trace().Msg("Hannibal Router: Received activity is not signed")
		return streams.NilDocument(), sigs.Signature{}, derp.Unauthorized(location, "Cannot verify the signature of the received activity")
	}

	// Signed, sealed, delivered
	return activity, signature, nil
}

// hasNilValidator returns TRUE if any validator in the chain is nil
func hasNilValidator(validators []Validator) bool {
	return slices.ContainsFunc(validators, isNilValidator)
}

// readActivity reads the request body, within the configured limit, and parses it as an activity
func readActivity(request *http.Request, client streams.Client, config ReceiveConfig) (streams.Document, error) {

	const location = "hannibal.router.readActivity"

	// Read the body, capped at config.MaxBodySize so a hostile peer cannot force an
	// unbounded allocation. An oversized body returns an error rather than truncating.
	body, err := re.ReadRequestBody(request, config.MaxBodySize)

	if err != nil {

		// A body over the limit is the sender's mistake, which `re` reports as a 500
		var tooLarge *http.MaxBytesError

		if errors.As(err, &tooLarge) {
			return streams.NilDocument(), derp.Wrap(err, location, "Request body is too large", derp.WithCode(http.StatusRequestEntityTooLarge))
		}

		return streams.NilDocument(), derp.Wrap(err, location, "Unable to read body from request")
	}

	// Try to retrieve the object from the buffer
	activity := streams.NilDocument(streams.WithClient(client))

	// A body that will not parse is a malformed request from the peer, not a server fault, so it
	// returns 400 Bad Request. json.Unmarshal errors are otherwise codeless and would surface as a
	// generic 500 -- turning any empty/junk POST from a crawler or fuzzer into an internal error.
	if err := json.Unmarshal(body, &activity); err != nil {
		return streams.NilDocument(), derp.Wrap(err, location, "Error unmarshalling JSON body into ActivityPub activity", derp.WithBadRequest())
	}

	// RULE: An activity is a JSON object. Every read of a bare URL loads it again, so the
	// document that is validated need not be the one that is handled.
	if !activity.IsMap() {
		return streams.NilDocument(), derp.BadRequest(location, "Activity must be a JSON object")
	}

	// RULE: The dump includes headers and a body that may be private, so only Trace prints it
	if canTrace() && activity.Type() != vocab.ActivityTypeDelete {
		requestBytes, _ := httputil.DumpRequest(request, true)

		fmt.Println("")
		fmt.Println("Begin: Hannibal ReceiveRequest -----------")
		fmt.Println(string(requestBytes))
		fmt.Println("------------------------------------------")
		fmt.Println("")
	}

	return activity, nil
}

// validateRequest runs the validator chain, and returns the first ResultValid, ResultAccepted, or
// ResultInvalid. A chain in which no validator decides returns ResultInvalid.
func validateRequest(request *http.Request, document *streams.Document, validators []Validator) validator.Result {

	// Run each validator
	for _, v := range validators {

		// RULE: A nil validator cannot be asked, so the chain fails closed
		if isNilValidator(v) {
			return validator.ResultInvalid
		}

		switch result := v.Validate(request, document); result {

		case validator.ResultInvalid, validator.ResultValid, validator.ResultAccepted:
			return result

		}

		// Fall through "ResultUnknown"
		// means continue the loop.
	}

	// If no validators can actually validate the document, then validation fails
	return validator.ResultInvalid
}

// missingKeyFinder returns TRUE if the chain's HTTPSig validator has no key finder of its own
func missingKeyFinder(validators []Validator) bool {

	for _, item := range validators {
		if signatureValidator, isSignatureValidator := asHTTPSig(item); isSignatureValidator {
			return !signatureValidator.HasKeyFinder()
		}
	}

	// A chain with no HTTPSig validator is refused by verifySignature
	return false
}

// verifySignature runs the validator chain up to its HTTPSig validator, and returns the
// signature that validator verifies. Validators after it are not consulted.
func verifySignature(request *http.Request, activity *streams.Document, validators []Validator) (sigs.Signature, bool) {

	for _, item := range validators {

		// The HTTPSig validator decides. It carries the key finder and the verifier options.
		if signatureValidator, isSignatureValidator := asHTTPSig(item); isSignatureValidator {
			signature, result := signatureValidator.Signature(request)
			return signature, result == validator.ResultValid
		}

		// RULE: A nil validator cannot be asked, so the chain fails closed
		if isNilValidator(item) {
			return sigs.Signature{}, false
		}

		// RULE: A validator ahead of it may refuse the request, but cannot stand in for a
		// signature, so its ResultValid or ResultAccepted is not an answer here
		if item.Validate(request, activity) == validator.ResultInvalid {
			return sigs.Signature{}, false
		}
	}

	// A chain with no HTTPSig validator can verify no signature
	return sigs.Signature{}, false
}

// isNilValidator returns TRUE if a validator is a nil interface, or an interface that holds
// a nil pointer or a nil func
func isNilValidator(item Validator) bool {

	if item == nil {
		return true
	}

	switch value := reflect.ValueOf(item); value.Kind() {
	case reflect.Pointer, reflect.Func:
		return value.IsNil()
	}

	return false
}
