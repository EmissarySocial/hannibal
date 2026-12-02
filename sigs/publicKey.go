package sigs

// PublicKey is the answer of a PublicKeyFinder: a PEM-encoded public key, and the actor that
// the finder has confirmed as its owner.
type PublicKey struct {
	PEM   string // PEM-encoded public key
	Owner string // ID of the actor that owns the key. Empty when the finder has confirmed none.
}
