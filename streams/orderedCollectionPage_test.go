package streams

import "testing"

// TestOrderedCollectionPage_UnmarshalJSON_OmitsBody confirms that a body that is not a collection is
// refused without repeating the body in the error
func TestOrderedCollectionPage_UnmarshalJSON_OmitsBody(t *testing.T) {
	for _, body := range unmarshalBodies {
		requireErrorOmitsBody(t, (&OrderedCollectionPage{}).UnmarshalJSON([]byte(body)), body)
	}
}
