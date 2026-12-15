package streams

import "testing"

// TestCollectionPage_UnmarshalJSON_OmitsBody confirms that a body that is not a collection is
// refused without repeating the body in the error
func TestCollectionPage_UnmarshalJSON_OmitsBody(t *testing.T) {
	for _, body := range unmarshalBodies {
		requireErrorOmitsBody(t, (&CollectionPage{}).UnmarshalJSON([]byte(body)), body)
	}
}
