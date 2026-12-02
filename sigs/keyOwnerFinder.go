package sigs

// KeyOwnerFinder returns the ID of the actor that owns the public key with the provided ID,
// as the key's own document names it.
type KeyOwnerFinder func(keyID string) (string, error)
