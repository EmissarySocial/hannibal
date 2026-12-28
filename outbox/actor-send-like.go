package outbox

import (
	"github.com/EmissarySocial/hannibal/datetime"
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/rosetta/mapof"
	"github.com/rs/zerolog/log"
)

// SendLike announces that the Actor has liked an object, to the Actor's
// followers and the object's addressees and authors.
func (actor *Actor) SendLike(likeID string, object streams.Document) {

	// RULE: A nil Actor sends nothing
	if actor == nil {
		return
	}

	if canDebug() {
		log.Debug().Msg("outbox.Actor.SendLike: " + likeID)
	}

	message := mapof.Any{
		vocab.AtContext:         vocab.ContextTypeActivityStreams,
		vocab.PropertyType:      vocab.ActivityTypeLike,
		vocab.PropertyID:        likeID,
		vocab.PropertyActor:     actor.actorID,
		vocab.PropertyObject:    object.Map(),
		vocab.PropertyPublished: datetime.Now(),
	}

	actor.Send(message, actor.followers, object.RangeAddressees(), rangeAuthors(object))
}
