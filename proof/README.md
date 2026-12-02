# proof

Signs and verifies [FEP-8b32](https://w3id.org/fep/8b32) object integrity proofs on ActivityPub documents. A proof is a signature over the document itself, so it still verifies after another server stores the document or forwards it. Mastodon 4.7 and later accept a post that arrives through a relay only when it carries one.

## Signing

```go
signed, err := proof.Sign(activity, actorID+"#ed25519-key", privateKey, time.Now())
```

`Sign` returns a copy of the document with a `proof` property, and never changes the document it is given. It implements one cryptosuite, `eddsa-jcs-2022`:

1. **Copy** the document, and drop any proof it already carries.
2. **Set `@context`** to a list that begins with the ActivityStreams and data-integrity contexts, followed by the document's other contexts.
3. **Build the options:** that same `@context`, `type`, `cryptosuite`, `verificationMethod`, `proofPurpose` (`assertionMethod`) and `created`, in UTC.
4. **Hash** the canonical options and then the canonical document, each with SHA-256. Canonical means JCS ([RFC 8785](https://www.rfc-editor.org/rfc/rfc8785)), from [gowebpki/jcs](https://github.com/gowebpki/jcs).
5. **Sign** the two hashes together with the Ed25519 key, and write the signature as `proofValue`, in base58btc.

`Sign` returns an error for a document that holds an integer JCS would round, which is any integer a float64 cannot hold exactly (most of those past 2^53). JCS writes the rounded value, Mastodon hashes the exact digits, and the proof would fail there. Send such a value as a string.

The `verificationMethod` is the URL that the actor publishes the matching public key at. Mastodon reads that key only when its `id` is the actor's `id` plus a fragment, and its `controller` is the actor's `id`.

## Publishing the key

```go
multikey := map[string]any{
    "id":                 actorID + "#ed25519-key",
    "type":               "Multikey",
    "controller":         actorID,
    "publicKeyMultibase": proof.EncodeEd25519PublicKey(publicKey),
}
```

`EncodeEd25519PublicKey` writes a key in the form that an actor lists under `assertionMethod` ([FEP-521a](https://w3id.org/fep/521a)). A key of the wrong length encodes to an empty string.

`DecodeEd25519PublicKey` reads the same value back, and refuses anything that is not a whole Ed25519 key.

## Verifying

```go
document := streams.NewDocument(activity, streams.WithClient(client))

signerID, err := proof.Verify(document)
```

`Verify` returns the ID of the actor that made the proof, or an error. It loads through the Document's own client, and accepts a proof only when all of these hold:

1. **The document is one object,** not a list of them, and not a bare URL.
2. **It names exactly one actor:** the `actor` of an activity, or the `attributedTo` of an object, written as one address or one object with an `id`. A document that carries both must name the same actor in each.
3. **The proof's `verificationMethod` is on that actor's origin.** A key on any other origin is refused before anything is fetched.
4. **The actor document, loaded by that ID, lists the key under `assertionMethod`.** An actor that the document embeds is never read. The key is either embedded there, or listed by URL and loaded.
5. **The key is a `Multikey` whose `controller` is the actor,** and a loaded key carries the `id` that was asked for.
6. **The proof is an `eddsa-jcs-2022` `DataIntegrityProof`** with the purpose `assertionMethod`, and its `expires` time, if it has one, has not passed. An `expires` that is present and is not an RFC 3339 time is refused, including `null`, `0`, and an empty string. Each of those names is compared exactly as it was written.
7. **The proof's `@context` begins the document's**, and the signature verifies over the document with the proof's `@context` in its place.

One proof normally costs two requests at most: the actor, and the key when the actor lists it by URL. A server that answers with a bare URL where an object belongs is asked for that URL again when its properties are read, so a hostile answer can raise the count to six. Every one of those requests goes to the actor's own origin.

`Verify` answers with one of three kinds of error, so a caller can tell them apart:

- **A 422 (`derp.IsValidationError`)** is a document that cannot be judged at all: it is not one object, it names no single actor, its `actor` and `attributedTo` disagree, its actor is not an address that can be loaded, or it does not carry exactly one proof.
- **A 403 (`derp.IsForbidden`)** is a proof that was judged and refused: the wrong key, the wrong origin, the wrong cryptosuite, an expired proof, a document that cannot be canonicalized, or a signature that does not match.
- **Any other code** is the client's own, from a load that failed. Retry an unreachable actor, and drop the other two.

The client receives URLs that the sender chose, so it must refuse unsafe addresses, as an HTTP-signature key lookup does. A Document with no client loads nothing, and verifies nothing.

Two smaller functions are public for callers that need one step:

- **`FindEd25519PublicKey`** reads a key from an actor document that the caller already holds.
- **`VerifySignature`** checks a proof against a key, at a time the caller gives, and says nothing about who owns the key.

`streams.Document` has the readers: `HasProof` reports whether a document carries a proof at all, so a caller can fall back to the HTTP signature when it does not.

## What it does not do

- **It does not verify objects inside a document.** A verified `Create` says its actor sent it. Whether that actor may speak for the object inside is the caller's check.
- **It does not read a key that the actor does not list,** or one on another origin, and it reads no cryptosuite but `eddsa-jcs-2022`.
- **It does not judge `created`.** A proof has no age limit, so a verified document may be a replay of an old one.
- **It stores nothing and caches nothing.**

The tests hold a second verifier, written from Mastodon's `object_integrity_proof.rb`, and check `Sign` and `VerifySignature` against the signed document that FEP-8b32 publishes.
