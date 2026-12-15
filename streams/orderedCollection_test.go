package streams

import "testing"

// TestOrderedCollection_UnmarshalJSON_OmitsBody confirms that a body that is not a collection is
// refused without repeating the body in the error
func TestOrderedCollection_UnmarshalJSON_OmitsBody(t *testing.T) {
	for _, body := range unmarshalBodies {
		requireErrorOmitsBody(t, (&OrderedCollection{}).UnmarshalJSON([]byte(body)), body)
	}
}
