package router

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/EmissarySocial/hannibal/property"
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/rs/zerolog/log"
)

// Router is a simple object that routes incoming ActivityPub activities to the appropriate handler
type Router[T any] struct {
	routes map[string]RouteHandler[T]
}

// New creates a new Router object
func New[T any]() Router[T] {
	result := Router[T]{
		routes: make(map[string]RouteHandler[T]),
	}

	return result
}

// Add registers a handler for an activity type and an object type; either may be "*". Handle tries
// activity/object, */object, activity/*, then */*. Add every route before serving: it is not thread-safe.
func (router *Router[T]) Add(activityType string, objectType string, routeHandler RouteHandler[T]) {

	// RULE: A nil Router has nowhere to keep the route
	if router == nil {
		return
	}

	// A Router declared without New makes its route table on the first Add
	if router.routes == nil {
		router.routes = make(map[string]RouteHandler[T])
	}

	router.routes[activityType+"/"+objectType] = routeHandler
}

// ReceiveAndHandle reads an incoming HTTP request, parses the ActivityPub activity,
// and routes it to the appropriate handler.  This is the easiest way to use the Router.
func (router *Router[T]) ReceiveAndHandle(context T, request *http.Request, client streams.Client, options ...Option) error {

	const location = "hannibal.router.ReceiveAndHandle"

	// Receive the activity from the request (with optional options)
	activity, status, err := ReceiveRequest(request, client, options...)

	if err != nil {
		return derp.Wrap(err, location, "Unable to receive ActivityPub request")
	}

	// A validator took the activity for later work, so there is nothing to route
	if status == StatusAccepted {
		return nil
	}

	// Route the activity to the appropriate handlers (based on activityType and objectType)
	if err := router.Handle(context, activity); err != nil {
		return derp.Wrap(err, location, "Unable to handle ActivityPub request")
	}

	// Success.
	return nil
}

// Handle takes an ActivityPub activity and routes it to the appropriate handler
func (router *Router[T]) Handle(context T, activity streams.Document) error {

	const location = "hannibal.router.Handle"

	// RULE: A nil Router has no routes to match
	if router == nil {
		return derp.Internal(location, "Router must not be nil")
	}

	activityType := activity.Type()

	// If this is a Document (not an Activity) then wrap it in
	// an implicit "Create" activity before routing.
	if activity.IsObject() {

		// RULE: The actor is the ID the object names, which is what the validators checked.
		// The ID inside the actor's own document is that server's claim, and is not used.
		newValue := property.Map{
			vocab.AtContext:      activity.AtContext().Value(),
			vocab.PropertyID:     activity.ID(),
			vocab.PropertyActor:  activity.ActorID(),
			vocab.PropertyType:   vocab.ActivityTypeCreate,
			vocab.PropertyObject: activity.Value(),
		}

		activity.SetValue(newValue)
		activityType = vocab.ActivityTypeCreate
	}

	// Resolve the object AFTER any implicit-Create wrapping, so that object-type
	// routing (e.g. Create/Note) sees the real wrapped object rather than the
	// pre-wrap value.
	activityObject := activity.Object().LoadLink()

	// Log all incoming activity... except delete messages because Mastodon is way too chatty
	if canDebug() && (activityType != vocab.ActivityTypeDelete) {
		log.Debug().Str("activity", activityType).Str("type", activityObject.Type()).Msg("Hannibal Router: Handle Message")

		if canTrace() {
			marshalled, _ := json.MarshalIndent(activity.Value(), "", "  ")
			fmt.Println(string(marshalled))
		}
	}

	// Loop through all object Type values (though there's usually just one) to find a matching route
	for _, objectType := range activityObject.Types() {

		if routeHandler, ok := router.routes[activityType+"/"+objectType]; ok {
			log.Trace().Str("type", activityType+"/"+objectType).Msg("Hannibal Router: route matched.")
			return runRoute(routeHandler, context, activity)
		}

		if routeHandler, ok := router.routes[vocab.Any+"/"+objectType]; ok {
			log.Trace().Str("type", "*/"+objectType).Msg("Hannibal Router: route matched.")
			return runRoute(routeHandler, context, activity)
		}
	}

	if routeHandler, ok := router.routes[activityType+"/"+vocab.Any]; ok {
		log.Trace().Str("type", activityType+"/*").Msg("Hannibal Router: route matched.")
		return runRoute(routeHandler, context, activity)
	}

	if routeHandler, ok := router.routes[vocab.Any+"/"+vocab.Any]; ok {
		log.Trace().Str("type", "*/*").Msg("Hannibal Router: route matched.")
		return runRoute(routeHandler, context, activity)
	}

	log.Trace().Str("activity", activity.Type()).Str("object", activityObject.Type()).Msg("No match found for activity")
	return nil
}

// runRoute calls the handler of the route that matched an activity
func runRoute[T any](routeHandler RouteHandler[T], context T, activity streams.Document) error {

	const location = "hannibal.router.runRoute"

	// RULE: A route added with a nil handler cannot handle the activity that matched it
	if routeHandler == nil {
		return derp.Internal(location, "Route handler must not be nil", activity.ID())
	}

	return routeHandler(context, activity)
}
