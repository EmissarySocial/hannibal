package validator

import (
	"net/http"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/benpate/remote"
)

// DeletedObject validates "delete" activities by trying to retrieve the original object.
type DeletedObject struct {
	allowPrivateIPs bool // Set only by this package's tests, so they can reach a loopback server
}

// NewDeletedObject returns a fully initialized DeletedObject validator.
func NewDeletedObject() DeletedObject {
	return DeletedObject{}
}

// Validate implements the Validator interface, which performs the actual validation.
func (v DeletedObject) Validate(_ *http.Request, activity *streams.Document) Result {

	const location = "hannibal.validator.DeletedObject.Validate"

	// RULE: A missing activity is refused, because there is nothing to validate
	if activity == nil {
		return ResultInvalid
	}

	// Only validate "Delete" activities
	if activity.Type() != vocab.ActivityTypeDelete {
		return ResultUnknown
	}

	// This check runs inline today; it may be moved onto a delayed queue in the future.

	// Retrieve the objectID from the document
	objectID := activity.Object().ID()

	if objectID == "" {
		return ResultInvalid
	}

	// Try to retrieve the original document, reading no more than any other ActivityStreams client
	var body []byte

	txn := remote.Get(objectID).
		Header("Accept", "application/activity+json").
		Result(&body).
		MaxResponseSize(streams.MaxResponseSize).
		AllowPrivateIPs(v.allowPrivateIPs)

	if err := txn.Send(); err != nil {

		// If the document is marked "gone" or "not found",
		// then this "delete" transaction is valid.
		switch derp.ErrorCode(err) {
		case http.StatusNotFound, http.StatusGone:
			return ResultValid
		}

		// We're not expecting this error, so perhaps there's something else going on here.
		derp.Report(derp.Wrap(err, location, "Error retrieving document, but it is not 'gone' or 'not found'"))
		return ResultUnknown
	}

	// RULE: A Tombstone in the object's place says that it was deleted, the same as "gone" does
	if isTombstone(body) {
		return ResultValid
	}

	// Fall through means that the document still exists, so the "delete" transaction is invalid.
	return ResultInvalid
}

// isTombstone returns TRUE if a response body is an ActivityStreams Tombstone
func isTombstone(body []byte) bool {

	document, err := streams.ParseDocument(body)

	// A body that is not JSON is some other document, which still exists
	if err != nil {
		return false
	}

	// RULE: Only a JSON object can be a Tombstone. A list that holds one is something else.
	if !document.IsMap() {
		return false
	}

	return document.Type() == vocab.ObjectTypeTombstone
}
