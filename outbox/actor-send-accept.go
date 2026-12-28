package outbox

import (
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/rosetta/mapof"
	"github.com/rs/zerolog/log"
)

// SendAccept tells the actor of an activity, such as a Follow, that the activity is accepted.
// The Accept has the id acceptID, and embeds the activity as its object.
func (actor *Actor) SendAccept(acceptID string, activity streams.Document) {

	// RULE: A nil Actor sends nothing
	if actor == nil {
		return
	}

	if canDebug() {
		log.Debug().Msg("outbox.Actor.SendAccept: " + acceptID)
	}

	message := mapof.Any{
		vocab.AtContext:      vocab.ContextTypeActivityStreams,
		vocab.PropertyID:     acceptID,
		vocab.PropertyType:   vocab.ActivityTypeAccept,
		vocab.PropertyActor:  actor.actorID,
		vocab.PropertyObject: activity.Map(),
	}

	// RULE: The actor is read by its id, which loads nothing. `Actor` would load a URL, and
	// would return nobody when the activity has no client.
	recipients := activity.Get(vocab.PropertyActor).RangeIDs()

	actor.Send(message, recipients)
}
