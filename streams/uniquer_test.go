package streams

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestUniquer confirms IsUnique returns TRUE the first time it sees a value and
// FALSE on every subsequent sighting.
func TestUniquer(t *testing.T) {

	u := NewUniquer[string]()

	// First sighting is unique; all later sightings are not.
	assert.True(t, u.IsUnique("a"))
	assert.False(t, u.IsUnique("a"))
	assert.False(t, u.IsUnique("a"))

	// A different value is unique on its own first sighting.
	assert.True(t, u.IsUnique("b"))
	assert.False(t, u.IsUnique("b"))
}

// TestUniquer_IsDuplicate confirms IsDuplicate is the complement of a value's
// first sighting: false the first time, true thereafter. (IsDuplicate consumes
// the value, since it delegates to IsUnique.)
func TestUniquer_IsDuplicate(t *testing.T) {

	u := NewUniquer[string]()

	// First sighting: not a duplicate (but now recorded as seen).
	assert.False(t, u.IsDuplicate("a"))

	// Every sighting after that is a duplicate.
	assert.True(t, u.IsDuplicate("a"))
	assert.True(t, u.IsDuplicate("a"))
}

// TestUniquer_Int confirms the Uniquer works for any comparable type.
func TestUniquer_Int(t *testing.T) {

	u := NewUniquer[int]()
	assert.True(t, u.IsUnique(1))
	assert.True(t, u.IsUnique(2))
	assert.False(t, u.IsUnique(1))
}

// TestUniquer_Range confirms Range filters a sequence down to its first
// occurrences, preserving order.
func TestUniquer_Range(t *testing.T) {

	u := NewUniquer[string]()
	input := slices.Values([]string{"a", "b", "a", "c", "b", "a"})

	result := slices.Collect(u.Range(input))

	assert.Equal(t, []string{"a", "b", "c"}, result)
}

// TestUniquer_Range_EarlyStop confirms Range honors an early break from the
// consumer without seeing the rest of the sequence.
func TestUniquer_Range_EarlyStop(t *testing.T) {

	u := NewUniquer[int]()

	// Count how many values Range pulls from the sequence
	pulled := 0
	input := func(yield func(int) bool) {
		for _, value := range []int{1, 2, 3, 4, 5} {
			pulled++
			if !yield(value) {
				return
			}
		}
	}

	var collected []int
	for value := range u.Range(input) {
		collected = append(collected, value)
		if value == 2 {
			break
		}
	}

	assert.Equal(t, []int{1, 2}, collected)
	assert.Equal(t, 2, pulled)
}

// TestUniquer_ZeroValue confirms that a Uniquer made without NewUniquer works as one made with it
func TestUniquer_ZeroValue(t *testing.T) {

	t.Run("IsUnique", func(t *testing.T) {
		var u Uniquer[string]
		require.True(t, u.IsUnique("a"))
		require.False(t, u.IsUnique("a"))
	})

	t.Run("IsDuplicate", func(t *testing.T) {
		var u Uniquer[string]
		require.False(t, u.IsDuplicate("a"))
		require.True(t, u.IsDuplicate("a"))
	})

	t.Run("Range", func(t *testing.T) {
		var u Uniquer[string]
		require.Equal(t, []string{"a", "b"}, slices.Collect(u.Range(slices.Values([]string{"a", "b", "a"}))))
	})
}

// TestUniquer_NilPointer confirms that a nil Uniquer records nothing, and reports no value as unique
func TestUniquer_NilPointer(t *testing.T) {

	var u *Uniquer[string]

	require.False(t, u.IsUnique("a"))
	require.True(t, u.IsDuplicate("a"))
	require.Empty(t, slices.Collect(u.Range(slices.Values([]string{"a", "b"}))))
}

// TestUniquer_Range_NilIterator confirms that a nil iterator yields nothing
func TestUniquer_Range_NilIterator(t *testing.T) {
	require.Empty(t, slices.Collect(NewUniquer[string]().Range(nil)))
}
