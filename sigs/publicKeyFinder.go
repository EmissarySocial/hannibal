package sigs

// PublicKeyFinder is a function that can look up a public key, and the actor that owns it.
// This is injected into the Verify function by the inbox.
type PublicKeyFinder func(keyID string) (PublicKey, error)
