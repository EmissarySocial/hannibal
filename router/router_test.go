package router

import (
	"errors"
	"testing"

	"github.com/EmissarySocial/hannibal"
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/validator"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// capture is a test context that records which route handler fired.
type capture struct {
	hit string
}

// TestRouter_New confirms a new router starts with an empty route table.
func TestRouter_New(t *testing.T) {
	router := New[*capture]()
	require.NotNil(t, router.routes)
	assert.Empty(t, router.routes)
}

// TestRouter_Add confirms routes are keyed by "activityType/objectType".
func TestRouter_Add(t *testing.T) {

	router := New[*capture]()
	router.Add(vocab.ActivityTypeCreate, vocab.ObjectTypeNote, handler("create-note"))

	_, ok := router.routes[vocab.ActivityTypeCreate+"/"+vocab.ObjectTypeNote]
	assert.True(t, ok)
}

// TestRouter_Handle_ExactMatch confirms the most specific route is chosen.
func TestRouter_Handle_ExactMatch(t *testing.T) {

	router := New[*capture]()
	router.Add(vocab.ActivityTypeCreate, vocab.ObjectTypeNote, handler("exact"))
	router.Add(vocab.ActivityTypeCreate, vocab.Any, handler("activity-wildcard"))
	router.Add(vocab.Any, vocab.Any, handler("catch-all"))

	context := &capture{}
	err := router.Handle(context, activityDoc(vocab.ActivityTypeCreate, vocab.ObjectTypeNote))

	require.NoError(t, err)
	assert.Equal(t, "exact", context.hit, "the most specific route must win")
}

// TestRouter_Handle_ObjectWildcard confirms "*/object" matches when there is no
// exact activity/object route.
func TestRouter_Handle_ObjectWildcard(t *testing.T) {

	router := New[*capture]()
	router.Add(vocab.Any, vocab.ObjectTypeNote, handler("object-wildcard"))
	router.Add(vocab.Any, vocab.Any, handler("catch-all"))

	context := &capture{}
	err := router.Handle(context, activityDoc(vocab.ActivityTypeLike, vocab.ObjectTypeNote))

	require.NoError(t, err)
	assert.Equal(t, "object-wildcard", context.hit)
}

// TestRouter_Handle_ActivityWildcard confirms "activity/*" matches when no more
// specific route exists.
func TestRouter_Handle_ActivityWildcard(t *testing.T) {

	router := New[*capture]()
	router.Add(vocab.ActivityTypeCreate, vocab.Any, handler("activity-wildcard"))
	router.Add(vocab.Any, vocab.Any, handler("catch-all"))

	context := &capture{}
	err := router.Handle(context, activityDoc(vocab.ActivityTypeCreate, vocab.ObjectTypeImage))

	require.NoError(t, err)
	assert.Equal(t, "activity-wildcard", context.hit)
}

// TestRouter_Handle_CatchAll confirms "*/*" matches when nothing else does.
func TestRouter_Handle_CatchAll(t *testing.T) {

	router := New[*capture]()
	router.Add(vocab.Any, vocab.Any, handler("catch-all"))

	context := &capture{}
	err := router.Handle(context, activityDoc(vocab.ActivityTypeAnnounce, vocab.ObjectTypeVideo))

	require.NoError(t, err)
	assert.Equal(t, "catch-all", context.hit)
}

// TestRouter_Handle_NoMatch confirms an unmatched activity is a silent no-op
// (no error, no handler fired).
func TestRouter_Handle_NoMatch(t *testing.T) {

	router := New[*capture]()
	router.Add(vocab.ActivityTypeCreate, vocab.ObjectTypeNote, handler("create-note"))

	context := &capture{}
	err := router.Handle(context, activityDoc(vocab.ActivityTypeLike, vocab.ObjectTypeImage))

	require.NoError(t, err)
	assert.Equal(t, "", context.hit, "no handler should fire for an unmatched activity")
}

// TestRouter_Handle_PropagatesError confirms a handler's error is returned.
func TestRouter_Handle_PropagatesError(t *testing.T) {

	sentinel := errors.New("handler failed")

	router := New[*capture]()
	router.Add(vocab.ActivityTypeCreate, vocab.ObjectTypeNote,
		func(_ *capture, _ streams.Document) error {
			return sentinel
		})

	err := router.Handle(&capture{}, activityDoc(vocab.ActivityTypeCreate, vocab.ObjectTypeNote))
	assert.ErrorIs(t, err, sentinel)
}

// TestRouter_Handle_ImplicitCreate confirms that a bare object (not wrapped in an
// activity) is routed as an implicit "Create" activity.
func TestRouter_Handle_ImplicitCreate(t *testing.T) {

	router := New[*capture]()
	router.Add(vocab.ActivityTypeCreate, vocab.ObjectTypeNote, handler("implicit-create"))

	// A bare Note object -- no surrounding activity.
	bareObject := streams.NewDocument(map[string]any{
		vocab.AtContext:     vocab.ContextTypeActivityStreams,
		vocab.PropertyID:    "https://example.com/note/1",
		vocab.PropertyType:  vocab.ObjectTypeNote,
		vocab.PropertyActor: "https://example.com/actor",
	})

	context := &capture{}
	err := router.Handle(context, bareObject)

	require.NoError(t, err)
	assert.Equal(t, "implicit-create", context.hit, "a bare object must be routed as an implicit Create")
}

// TestRouter_ZeroValue confirms that a Router declared without New accepts routes and handles them
func TestRouter_ZeroValue(t *testing.T) {

	var router Router[*capture]
	router.Add(vocab.ActivityTypeCreate, vocab.ObjectTypeNote, handler("create-note"))

	context := &capture{}
	require.NoError(t, router.Handle(context, activityDoc(vocab.ActivityTypeCreate, vocab.ObjectTypeNote)))
	assert.Equal(t, "create-note", context.hit)
}

// TestRouter_NilRouter confirms that a nil *Router adds nothing and refuses to handle
func TestRouter_NilRouter(t *testing.T) {

	var router *Router[*capture]
	router.Add(vocab.ActivityTypeCreate, vocab.ObjectTypeNote, handler("create-note"))

	err := router.Handle(&capture{}, activityDoc(vocab.ActivityTypeCreate, vocab.ObjectTypeNote))
	require.True(t, derp.IsInternal(err), "Handle")

	err = router.ReceiveAndHandle(&capture{}, newActivityRequest(followActivityJSON), streams.NewDefaultClient(), WithValidators(stubValidator{validator.ResultValid}))
	require.True(t, derp.IsInternal(err), "ReceiveAndHandle")
}

// TestRouter_NilHandler confirms that a route registered with a nil handler is a 500 when it
// matches, in each of the four places that a route can match
func TestRouter_NilHandler(t *testing.T) {

	routes := map[string][2]string{
		"exact":             {vocab.ActivityTypeCreate, vocab.ObjectTypeNote},
		"any activity":      {vocab.Any, vocab.ObjectTypeNote},
		"any object":        {vocab.ActivityTypeCreate, vocab.Any},
		"any activity type": {vocab.Any, vocab.Any},
	}

	for name, route := range routes {
		t.Run(name, func(t *testing.T) {

			router := New[*capture]()
			router.Add(route[0], route[1], nil)

			err := router.Handle(&capture{}, activityDoc(vocab.ActivityTypeCreate, vocab.ObjectTypeNote))
			require.True(t, derp.IsInternal(err))
		})
	}
}

// handler returns a RouteHandler that records the given label into the capture
// context when invoked.
func handler(label string) RouteHandler[*capture] {
	return func(context *capture, _ streams.Document) error {
		context.hit = label
		return nil
	}
}

// activityDoc builds an in-memory activity document with the given activity type
// and a single embedded object of the given object type.
func activityDoc(activityType string, objectType string) streams.Document {
	return streams.NewDocument(map[string]any{
		vocab.PropertyType: activityType,
		vocab.PropertyObject: map[string]any{
			vocab.PropertyID:   "https://example.com/object",
			vocab.PropertyType: objectType,
		},
	})
}

// TestRouter_Handle_ImplicitCreate_Actor confirms that the implicit Create names the actor the
// bare object names, and not the ID that the actor's own document claims.
func TestRouter_Handle_ImplicitCreate_Actor(t *testing.T) {

	const sender = "https://sender.com/actor"
	const claimed = "https://other.com/actor"

	client := &claimingClient{claimedID: claimed}

	bareObject := streams.NewDocument(map[string]any{
		vocab.PropertyID:    "https://sender.com/note/1",
		vocab.PropertyType:  vocab.ObjectTypeNote,
		vocab.PropertyActor: sender,
	}, streams.WithClient(client))

	var received streams.Document

	router := New[*capture]()
	router.Add(vocab.ActivityTypeCreate, vocab.Any, func(_ *capture, activity streams.Document) error {
		received = activity
		return nil
	})

	require.NoError(t, router.Handle(&capture{}, bareObject))
	assert.Equal(t, sender, received.ActorID())
	assert.Zero(t, client.loads, "naming the actor must not load its document")
}

// TestRouter_Handle_ImplicitCreate_Clone confirms that the implicit Create can be copied, which
// stripping its blind recipients depends on.
func TestRouter_Handle_ImplicitCreate_Clone(t *testing.T) {

	bareObject := streams.NewDocument(map[string]any{
		vocab.AtContext:     vocab.ContextTypeActivityStreams,
		vocab.PropertyID:    "https://example.com/note/1",
		vocab.PropertyType:  vocab.ObjectTypeNote,
		vocab.PropertyActor: "https://example.com/actor",
	})

	var received streams.Document

	router := New[*capture]()
	router.Add(vocab.ActivityTypeCreate, vocab.Any, func(_ *capture, activity streams.Document) error {
		received = activity
		return nil
	})

	require.NoError(t, router.Handle(&capture{}, bareObject))

	stripped, err := hannibal.StripBlindRecipients(received.Map())
	require.NoError(t, err)
	assert.Equal(t, vocab.ContextTypeActivityStreams, stripped[vocab.AtContext])
}

// TestRouter_Handle_ObjectBeforeActivityWildcard confirms that a route for any activity on one
// object type is tried before a route for one activity on any object type.
func TestRouter_Handle_ObjectBeforeActivityWildcard(t *testing.T) {

	router := New[*capture]()
	router.Add(vocab.ActivityTypeCreate, vocab.Any, handler("create-any"))
	router.Add(vocab.Any, vocab.ObjectTypeNote, handler("any-note"))

	context := &capture{}
	require.NoError(t, router.Handle(context, activityDoc(vocab.ActivityTypeCreate, vocab.ObjectTypeNote)))
	assert.Equal(t, "any-note", context.hit)
}

// claimingClient is a streams.Client that answers every load with an actor whose ID is
// `claimedID`, whatever URL was asked for, and counts the loads.
type claimingClient struct {
	claimedID string
	loads     int
}

// Load returns an actor document that claims `claimedID` as its own
func (client *claimingClient) Load(string, ...any) (streams.Document, error) {
	client.loads++

	return streams.NewDocument(map[string]any{
		vocab.PropertyID:   client.claimedID,
		vocab.PropertyType: vocab.ActorTypePerson,
	}), nil
}

// Save does not store the document
func (client *claimingClient) Save(streams.Document) error { return nil }

// Delete does not remove a document
func (client *claimingClient) Delete(string) error { return nil }

// SetRootClient ignores the root client
func (client *claimingClient) SetRootClient(streams.Client) {}
