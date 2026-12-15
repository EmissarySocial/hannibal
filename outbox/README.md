# Hannibal / outbox

Outbox mimics an ActivityPub outbox. You create an `Actor` from an ID and a private key, then call one of its `Send*` methods to deliver an activity. The Actor signs each outbound request with its private key and delivers it to every recipient addressed in the activity's `to`, `cc`, `bto`, and `bcc` fields.

```go
// Create an Actor from its ID and private key, plus optional settings
actor := outbox.NewActor(
	"https://example.com/@me",
	privateKey,
	outbox.WithPublicKey("https://example.com/@me#main-key"),
	outbox.WithClient(myClient),
	outbox.WithFollowers(myFollowersIterator),
)

// Send a Create activity for a new Note. The Actor signs the request and
// delivers it to the recipients addressed in the document.
note := streams.NewDocument(mapof.Any{
	"@context": vocab.ContextTypeActivityStreams,
	"type":     vocab.ObjectTypeNote,
	"attributedTo": actor.ActorID(),
	"content":  "A new note",
	"to":       vocab.NamespaceActivityStreamsPublic,
})

actor.SendCreate(note)
```

## Sending Activities

The typed helpers build the wrapping activity for you: `SendCreate`, `SendUpdate`, `SendDelete`, `SendFollow`, `SendAccept`, `SendLike`, `SendDislike`, `SendAnnounce`, and `SendUndo`. For anything they don't cover, `Send(message, recipients...)` delivers a raw activity, and `SendOne(recipientID, message)` delivers to a single recipient.

- `SendDelete(document)` takes the deleted document and sends its `id` as the `object`. A document with no `id` is reported and nothing is sent.
- `SendLike`, `SendDislike` and `SendAnnounce` go to the followers, the object's addressees, and the authors in its `attributedTo`. The authors of an object passed as a bare URL are not read.
- `SendAccept(acceptID, activity)` goes to the `actor` of the accepted activity, read by id, so the activity needs no client.
- `SendUndo(activity)` goes to the activity's own addressees and to whoever the builder of its type sends to: the followed actor for a `Follow`, and the followers plus the object's addressees and authors for a `Like`, `Dislike` or `Announce`.

A recipient whose document claims an `id` or names an `inbox` on an origin other than that of the URL it was loaded from is not sent the activity: `Send` reports the failure, and `SendOne` returns it. `Send` skips a collection that the activity names, such as a followers collection in `cc`, without a report; `SendOne` returns an error for one.

Every delivery follows a redirect only to the inbox's own host and port, and reads no more than `streams.MaxResponseSize` bytes of the answer.

## Options

`NewActor` takes the actor ID and private key as required arguments, plus optional `ActorOption` settings:

- `WithPublicKey(id)` — the public-key ID advertised in signatures.
- `WithClient(client)` — the `streams.Client` used to resolve recipients (defaults to a standard client).
- `WithFollowers(iterator)` — an iterator over the actor's followers, used to expand the special "followers" recipient.

> **Note:** Outbound deliveries refuse to connect to private/loopback IP addresses (SSRF protection inherited from [remote](https://github.com/benpate/remote)). Production keeps this guard active; only tests that deliver to a loopback server opt out.
