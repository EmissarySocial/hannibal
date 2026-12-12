package streams

import "iter"

// Uniquer is a utility class that helps to identify unique values. Its zero value is ready to
// use. It is not safe for concurrent use, so each goroutine needs its own.
type Uniquer[T comparable] struct {
	seen map[T]struct{}
}

// NewUniquer returns a fully initialized Uniquer object
func NewUniquer[T comparable]() *Uniquer[T] {
	return &Uniquer[T]{
		seen: make(map[T]struct{}),
	}
}

// IsUnique returns TRUE if the value has not been seen before.
// Subsequent calls to IsUnique() with the same value will return FALSE.
func (u *Uniquer[T]) IsUnique(id T) bool {

	// RULE: A nil Uniquer cannot remember a value, so it reports none as unique
	if u == nil {
		return false
	}

	if _, seen := u.seen[id]; seen {
		return false
	}

	// A Uniquer made without NewUniquer has no map until its first value
	if u.seen == nil {
		u.seen = make(map[T]struct{})
	}

	u.seen[id] = struct{}{}
	return true
}

// IsDuplicate returns TRUE if the value has been seen before.
func (u *Uniquer[T]) IsDuplicate(id T) bool {
	return !u.IsUnique(id)
}

// Range returns an iterator that yields each item from the provided iterator exactly once, skipping duplicates.
func (u *Uniquer[T]) Range(iterator iter.Seq[T]) iter.Seq[T] {
	return func(yield func(T) bool) {

		// RULE: A nil iterator has nothing to yield
		if iterator == nil {
			return
		}

		for item := range iterator {
			if u.IsUnique(item) {
				if !yield(item) {
					return // Stop iterating if the yield function returns false
				}
			}
		}
	}
}
