package outbox

import (
	"github.com/EmissarySocial/hannibal/datetime"
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/benpate/rosetta/mapof"
	"github.com/rs/zerolog/log"
)

// SendDelete announces that a document has been deleted, to the Actor's followers and the
// document's addressees. The Delete names the document by its id.
func (actor *Actor) SendDelete(document streams.Document) {

	const location = "hannibal.outbox.Actor.SendDelete"

	// RULE: A nil Actor sends nothing
	if actor == nil {
		return
	}

	documentID := document.ID()

	if canDebug() {
		log.Debug().Msg("outbox.Actor.SendDelete: " + documentID)
	}

	// RULE: A Delete must name what was deleted
	if documentID == "" {
		derp.Report(derp.BadRequest(location, "Deleted document has no id. Nothing was sent.", "actorID: "+actor.actorID))
		return
	}

	message := mapof.Any{
		vocab.AtContext:         vocab.ContextTypeActivityStreams,
		vocab.PropertyType:      vocab.ActivityTypeDelete,
		vocab.PropertyActor:     actor.actorID,
		vocab.PropertyObject:    documentID,
		vocab.PropertyPublished: datetime.Now(),
	}

	actor.Send(message, document.RangeAddressees(), actor.followers)
}
