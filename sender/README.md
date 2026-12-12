# Hannibal / sender

Sender delivers outbound ActivityPub activities from an outbox to each recipient's inbox URL.
It signs every activity with the sending actor's private key and delivers asynchronously through a
[turbine](https://github.com/benpate/turbine) queue, so a slow or failing recipient never blocks the caller.

```go
// A Locator tells the Sender how to find Actors and their followers/recipients
sender := sender.New(myLocator, myQueue)

// Send an activity. The Sender looks up the actor, fans out to every recipient
// in `to`, `cc`, `bto`, and `bcc`, signs each request, and enqueues delivery.
activity := mapof.Any{
	"@context": vocab.ContextTypeActivityStreams,
	"type":     vocab.ActivityTypeCreate,
	"actor":    "https://example.com/@me",
	"object":   mapof.Any{"type": "Note", "content": "Hello, Fediverse"},
	"to":       []string{"https://remote.example/@you"},
}

if err := sender.Send(activity); err != nil {
	derp.Report(err)
}
```

## Interfaces

The Sender depends on two interfaces that you implement for your application:

- **`Locator`** resolves an address into an `Actor` (the signer) and expands a recipient URL into the
  individual inbox URLs that should receive a copy.
- **`Actor`** exposes the actor's ID and its private key, used to sign each outbound request.

## Queue Consumer

`Consumer(sender)` returns a `queue.Consumer` that processes the delivery tasks the Sender enqueues.
It MUST be connected to a live turbine queue so that `SendToAllRecipients` and `SendToSingleRecipient`
are actually executed.

`New` makes no queue of its own. A Sender given a nil queue returns an error from `Send`, and a
retryable error from `SendToAllRecipients`. A Sender given a nil locator fails each task for good.
A Locator that answers no Actor and no error has found none, so the task fails for good, and one
that answers no recipients names no one.

Each single-recipient task has a queue signature made of the activity's `id` and the inbox URL, or
a hash of the body when the activity has no `id`. A fan-out that is retried therefore queues no
second task for an inbox whose first task is still waiting. turbine drops the duplicate without an
error, and runs a signed task from storage on the next poll, never straight from memory.

## Delivery rules

- The `actor` and each recipient may be a URL, an object with an `id`, or a list of either.
- A redirect is followed only to the inbox's own host and port. Any other redirect fails the task
  for good, and the signed body is not sent again.
- A delivery that `remote` refuses because the address is private fails for good. A delivery that
  reached no server is retried.
- No more than `streams.MaxResponseSize` bytes of an inbox's answer are read. A longer answer is cut
  off and is not an error, so the status code still decides the result.

> **Note:** Outbound deliveries refuse to connect to private/loopback IP addresses (SSRF protection
> provided by [remote](https://github.com/benpate/remote)). Production keeps this guard active.
