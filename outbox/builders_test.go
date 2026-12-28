package outbox

import (
	"testing"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSendBuilders exercises every remaining SendXxx builder, confirming each
// produces a deliverable activity of the correct type with the correct actor.
func TestSendBuilders(t *testing.T) {

	const objectID = "https://remote.example.com/notes/1"

	t.Run("SendCreate", func(t *testing.T) {
		assertDelivered(t, func(a *Actor, r *inboxRecorder) {
			a.SendCreate(addressedDoc(objectID, vocab.ObjectTypeNote, r))
		}, vocab.ActivityTypeCreate)
	})

	t.Run("SendUpdate", func(t *testing.T) {
		assertDelivered(t, func(a *Actor, r *inboxRecorder) {
			a.SendUpdate(addressedDoc(objectID, vocab.ObjectTypeNote, r))
		}, vocab.ActivityTypeUpdate)
	})

	t.Run("SendDelete", func(t *testing.T) {
		assertDelivered(t, func(a *Actor, r *inboxRecorder) {
			a.SendDelete(addressedDoc(objectID, vocab.ObjectTypeNote, r))
		}, vocab.ActivityTypeDelete)
	})

	t.Run("SendLike", func(t *testing.T) {
		assertDelivered(t, func(a *Actor, r *inboxRecorder) {
			a.SendLike("https://example.com/activities/like-1", addressedDoc(objectID, vocab.ObjectTypeNote, r))
		}, vocab.ActivityTypeLike)
	})

	t.Run("SendDislike", func(t *testing.T) {
		assertDelivered(t, func(a *Actor, r *inboxRecorder) {
			a.SendDislike("https://example.com/activities/dislike-1", addressedDoc(objectID, vocab.ObjectTypeNote, r))
		}, vocab.ActivityTypeDislike)
	})

	t.Run("SendAnnounce", func(t *testing.T) {
		assertDelivered(t, func(a *Actor, r *inboxRecorder) {
			a.SendAnnounce("https://example.com/activities/announce-1", addressedDoc(objectID, vocab.ObjectTypeNote, r))
		}, vocab.ActivityTypeAnnounce)
	})

	t.Run("SendAccept", func(t *testing.T) {
		// Accept addresses the actor of the accepted activity.
		assertDelivered(t, func(a *Actor, r *inboxRecorder) {
			followActivity := streams.NewDocument(map[string]any{
				vocab.PropertyType: vocab.ActivityTypeFollow,
				vocab.PropertyActor: map[string]any{
					vocab.PropertyID: r.actor("bob"),
				},
			})
			a.SendAccept("https://example.com/activities/accept-1", followActivity)
		}, vocab.ActivityTypeAccept)
	})
}

// addressedDoc builds a document of the given type, addressed to an actor on the
// recorder's server (so the builder's Send fans out to the inbox recorder).
func addressedDoc(id string, objectType string, recorder *inboxRecorder) streams.Document {
	return streams.NewDocument(map[string]any{
		vocab.PropertyID:   id,
		vocab.PropertyType: objectType,
		vocab.PropertyTo:   recorder.actor("bob"),
	})
}

// assertDelivered runs the builder, then asserts exactly one activity was
// delivered with the expected type and the correct actor URL. Each builder is a
// near-identical message constructor; this guards every one against the kind of
// copy/paste slip that broke SendUndo.
func assertDelivered(t *testing.T, build func(actor *Actor, recorder *inboxRecorder), expectedType string) {
	t.Helper()

	recorder := newInboxRecorder(t)
	actor := newSendingActor(t, recorder)

	build(&actor, recorder)

	require.Equal(t, 1, recorder.count(), "%s must be delivered", expectedType)
	body := recorder.lastBody()
	assert.Equal(t, expectedType, body.GetString(vocab.PropertyType))
	assert.Equal(t, "https://example.com/users/alice", body.GetString(vocab.PropertyActor),
		"the actor field must be the actor URL string")
}

// builders returns a call to every SendXxx builder, each with a document that names no one, so
// that only the Actor's followers could receive it
func builders() map[string]func(actor *Actor) {

	note := streams.NewDocument(map[string]any{vocab.PropertyID: "https://example.com/notes/1", vocab.PropertyType: vocab.ObjectTypeNote})
	like := streams.NewDocument(map[string]any{vocab.PropertyID: "https://example.com/likes/1", vocab.PropertyType: vocab.ActivityTypeLike, vocab.PropertyObject: note.Map()})

	return map[string]func(actor *Actor){
		"SendCreate":   func(actor *Actor) { actor.SendCreate(note) },
		"SendUpdate":   func(actor *Actor) { actor.SendUpdate(note) },
		"SendDelete":   func(actor *Actor) { actor.SendDelete(note) },
		"SendLike":     func(actor *Actor) { actor.SendLike("https://example.com/likes/1", note) },
		"SendDislike":  func(actor *Actor) { actor.SendDislike("https://example.com/dislikes/1", note) },
		"SendAnnounce": func(actor *Actor) { actor.SendAnnounce("https://example.com/announces/1", note) },
		"SendAccept":   func(actor *Actor) { actor.SendAccept("https://example.com/accepts/1", note) },
		"SendFollow":   func(actor *Actor) { actor.SendFollow("https://example.com/follows/1", "") },
		"SendUndo":     func(actor *Actor) { actor.SendUndo(like) },
	}
}

// TestSendBuilders_NoFollowers verifies that every builder runs, and sends nothing, for an
// Actor whose followers iterator is nil
func TestSendBuilders_NoFollowers(t *testing.T) {

	for name, build := range builders() {
		t.Run(name, func(t *testing.T) {

			recorder := newInboxRecorder(t)

			zero := Actor{}
			build(&zero)

			withNil := newSendingActor(t, recorder)
			withNil.With(WithFollowers(nil))
			build(&withNil)

			require.Zero(t, recorder.count())
		})
	}
}

// TestSendBuilders_NilActor verifies that every builder does nothing on a nil Actor
func TestSendBuilders_NilActor(t *testing.T) {

	for name, build := range builders() {
		t.Run(name, func(t *testing.T) {
			var actor *Actor
			require.NotPanics(t, func() { build(actor) })
		})
	}
}
