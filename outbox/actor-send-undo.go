package outbox

import (
	"iter"

	"github.com/EmissarySocial/hannibal/datetime"
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/rosetta/mapof"
	"github.com/rs/zerolog/log"
)

// SendUndo announces that a previously sent activity has been undone, to that activity's
// addressees and to everyone that the builder of its type sends it to.
func (actor *Actor) SendUndo(activity streams.Document) {

	// RULE: A nil Actor sends nothing
	if actor == nil {
		return
	}

	if canDebug() {
		log.Debug().Msg("outbox.Actor.SendUndo: " + activity.ID())
	}

	// Build the ActivityPub Message
	message := mapof.Any{
		vocab.AtContext:         vocab.ContextTypeActivityStreams,
		vocab.PropertyType:      vocab.ActivityTypeUndo,
		vocab.PropertyActor:     actor.actorID,
		vocab.PropertyObject:    activity.Map(),
		vocab.PropertyPublished: datetime.Now(),
	}

	recipients := append([]iter.Seq[string]{activity.RangeAddressees()}, actor.undoRecipients(activity)...)

	actor.Send(message, recipients...)
}

// undoRecipients returns who the builder of an activity's type sends it to. An activity that
// a builder made names no recipients of its own, so its Undo would otherwise reach nobody.
func (actor *Actor) undoRecipients(activity streams.Document) []iter.Seq[string] {

	switch activity.Type() {

	// SendFollow sends to the actor being followed, whose id is read without a load
	case vocab.ActivityTypeFollow:
		return []iter.Seq[string]{activity.Get(vocab.PropertyObject).RangeIDs()}

	// SendLike, SendDislike and SendAnnounce send to the followers, and the object's addressees and authors
	case vocab.ActivityTypeLike, vocab.ActivityTypeDislike, vocab.ActivityTypeAnnounce:
		object := activity.Object()
		return []iter.Seq[string]{actor.followers, object.RangeAddressees(), rangeAuthors(object)}
	}

	// Any other activity is undone for the recipients that it names
	return nil
}
