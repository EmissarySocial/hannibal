# Hannibal / validator

Validator provides pluggable checks that confirm an inbound ActivityPub activity is authentic before the [router](../router) hands it to your application. The router runs a chain of validators; each one returns a `Result` of `ResultValid`, `ResultAccepted`, `ResultInvalid`, or `ResultUnknown`.

```go
// Build a chain of validators (this is what router uses by default)
validators := []router.Validator{
	validator.NewHTTPSig(nil),       // verify the HTTP Signature
	validator.NewDeletedObject(),    // confirm Delete activities really are deleted
}
```

## Results

A validator returns one of these results, and the router walks the chain accordingly:

- **`ResultValid`** — the activity is authentic; stop and accept it.
- **`ResultAccepted`** — the validator has taken the activity for later work, such as a queue; stop, and have the application answer 202 Accepted without handling it. The validator must not trust the activity: it was not verified, so the later work proves what it needs on its own. `ReceiveSigned` ignores this result.
- **`ResultInvalid`** — the activity is forged or malformed; stop and reject it.
- **`ResultUnknown`** — this validator can't decide; continue to the next validator. If every validator returns `ResultUnknown`, validation fails closed. `ResultError` is read the same way.

## Included Validators

- **`HTTPSig`** verifies the request's HTTP Signature against the actor's public key. It returns `ResultUnknown` when the key cannot be found, so that the next validator decides, and `ResultInvalid` when the signature does not match. Without a key finder of its own, it reads the key from the actor's document, and finds only a key that the document embeds: a key listed by its URL is not loaded.
- **`MatchActor`** confirms the activity's actor matches an expected actor ID. It compares the `actor` as the activity writes it, and loads nothing. An empty actor ID matches no activity.
- **`DeletedObject`** confirms a `Delete` activity refers to an object that is actually gone. It fetches the object's URL, and the `Delete` is valid when the answer is 404, 410, or a `Tombstone`. Any other document means the object still exists, and the `Delete` is invalid.
- **`None`** accepts every activity without checking it (always `ResultValid`). Use it only on routes that authenticate requests some other way, such as with a cookie or an API key.

`HTTPSig`, `MatchActor`, and `DeletedObject` return `ResultInvalid` for a nil activity, and `HTTPSig` does the same for a nil request.
