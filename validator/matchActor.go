package validator

import (
	"net/http"

	"github.com/EmissarySocial/hannibal/streams"
)

// MatchActor is a Validator that verifies that the activity
// actor value matches an already authenticated Actor URL
type MatchActor struct {
	actorID string
}

// NewMatchActor returns a Validator that confirms the activity's actor matches the expected actor ID.
func NewMatchActor(actorID string) MatchActor {
	return MatchActor{
		actorID: actorID,
	}
}

// Validate implements the Validator interface. It returns ResultValid when the activity's
// actor is the expected actor, and ResultInvalid otherwise.
func (validator MatchActor) Validate(_ *http.Request, activity *streams.Document) Result {

	// RULE: A missing activity names no actor, so it cannot match
	if activity == nil {
		return ResultInvalid
	}

	// RULE: A validator with no expected actor matches no activity, including one with no actor
	if validator.actorID == "" {
		return ResultInvalid
	}

	// The actor is read as an ID, which loads nothing. `Actor()` would compare the id that
	// the actor's own server answers with.
	if activity.ActorID() == validator.actorID {
		return ResultValid
	}
	return ResultInvalid
}
