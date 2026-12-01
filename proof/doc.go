// Package proof signs and verifies FEP-8b32 object integrity proofs on ActivityPub documents.
//
// A proof is a signature over the document itself, not over the HTTP request that carries it,
// so it still verifies after another server stores the document or forwards it. Mastodon accepts
// a post that arrives through a relay only when it carries one.
//
// The package implements one cryptosuite, eddsa-jcs-2022: the document and the proof's options
// are each canonicalized with JCS (RFC 8785) and hashed with SHA-256, and the two hashes are
// signed together with an Ed25519 key. It also reads and writes an Ed25519 public key in the
// multibase form that an actor publishes it in (FEP-521a).
//
// Sign takes the private key and the URL that the matching public key is published at. Verify
// takes a streams.Document, loads its actor through the Document's own client, and accepts a
// proof only from a key that the actor lists, on the actor's own origin. The package stores nothing.
package proof
