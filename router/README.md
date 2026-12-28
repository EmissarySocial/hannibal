# Hannibal / router

The router package gives you two things: 1) `ReceiveRequest`, which parses and validates an incoming ActivityPub HTTP request, and 2) a `Router` that identifies an activity by its type and object type, then dispatches it to the matching handler in your application.

```go
// Create a Router whose handlers receive your own context type
activityRouter := router.New[CustomContextType]()

// Handle Create/Note messages
activityRouter.Add(vocab.ActivityTypeCreate, vocab.ObjectTypeNote, func(context CustomContextType, activity streams.Document) error {
	// do something with the activity
	return nil
})

// Wildcards work too. Handle Follow/Any messages
activityRouter.Add(vocab.ActivityTypeFollow, vocab.Any, func(context CustomContextType, activity streams.Document) error {
	// handle the follow request (remember to send an "Accept" back)
	return nil
})

// A catch-all handler for anything not matched above
activityRouter.Add(vocab.Any, vocab.Any, func(context CustomContextType, activity streams.Document) error {
	// do something with this activity
	return nil
})

// Wire it into your web server
myAppRouter.POST("/my/inbox", func(w http.ResponseWriter, r *http.Request) {

	// Parse and validate the inbound activity (verifies the HTTP Signature, etc.)
	activity, status, err := router.ReceiveRequest(r, myClient)
	if err != nil {
		// handle the error however you like
		return
	}

	// A validator took the activity for later work, so answer now and handle nothing
	if status == router.StatusAccepted {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	// Build whatever context value this request needs
	context := makeContext(r)

	// Dispatch to the handler registered for this activity/object type
	if err := activityRouter.Handle(context, activity); err != nil {
		// handle the error
	}
})
```

## Matching

`Add(activityType, objectType, handler)` registers a handler for a specific activity type and object type. `Handle` looks for the most specific match first, falling back to wildcards (`vocab.Any`) for the object type, the activity type, or both — so a single `(vocab.Any, vocab.Any)` handler acts as a catch-all. A `Router` declared without `New` works, and a route added with a nil handler returns a 500 error when an activity matches it.

## Receiving Requests

`ReceiveRequest(request, client, options...)` reads the request body, parses it into a `streams.Document`, and runs the validator chain before returning. Options let you tune it:

- `WithValidators(...)` — replace the validator chain (defaults to HTTP Signature verification). See [validator](../validator/) for the available checks. An `HTTPSig` validator may be passed as a value or as a pointer, and the one you pass is never changed.
- `WithPublicKeyFinder(...)` — supply the key finder used to verify signatures.
- `WithMaxBodySize(bytes)` — cap the request body size.

It returns the activity, a status, and an error:

- **`StatusContinue`** — the activity is valid, and your application handles it.
- **`StatusAccepted`** — a validator returned `ResultAccepted` because it took the activity for later work, such as a queue. The Document is empty. Answer 202 Accepted and handle nothing.
- On an error, the Document and the status are both empty.

`ReceiveAndHandle` routes only a `StatusContinue` activity, and returns nil for a `StatusAccepted` one.

A nil option is skipped. A nil validator in the chain, including a typed nil pointer such as `(*validator.MatchActor)(nil)`, refuses every request with a 500, because a chain that skipped it would be weaker than the one its author wrote. A nil `*validator.HTTPSig` is the exception: it reads as the default `HTTPSig` validator.

The activity must be a JSON object. A body that is a string, a list, or any other JSON value answers a 400, and so does a body that is not JSON. A body over the size limit answers a 413, and an activity that no validator accepts answers a 401.

### When the sender is not the author

`ReceiveRequest` accepts a request only when the actor that signed it is the actor the activity names. A relay breaks that rule on purpose: it signs another actor's post with its own key. For an inbox that expects this, use `ReceiveSigned`:

```go
activity, signature, err := router.ReceiveSigned(request, client, options...)

if signature.ActorID() == activity.ActorID() {
	// The sender speaks for itself
} else {
	// The sender forwarded someone else's activity
}
```

`ReceiveSigned` takes the same options, and requires one of them to name a key finder: `WithPublicKeyFinder`, or an `HTTPSig` validator built with one. The default finder reads a key from the activity's actor, who is not the signer here, so without a finder of your own it answers a 500. `ResultAccepted` from a validator ahead of the signature is not an answer here, because only a signature is. It returns the activity with the verified HTTP signature that delivered it, and refuses an unsigned request, and one whose key cannot be found. The signature says who delivered the activity and nothing about who wrote it, so a forwarded activity is unproven until its author is verified another way, such as an integrity proof ([proof](../proof/)) or a fetch from its origin.
