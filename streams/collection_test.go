package streams

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// unmarshalBodies are remote bodies that fail to decode as a collection
var unmarshalBodies = []string{
	`"secret-token-in-body"`,
	`["secret-token-in-body"]`,
	`{"id":"secret-token-in-body",`,
}

// requireErrorOmitsBody fails unless an error was returned whose text and details do not
// repeat the body that caused it
func requireErrorOmitsBody(t *testing.T, err error, body string) {
	t.Helper()

	require.Error(t, err, body)

	encoded, encodeError := json.Marshal(err)
	require.NoError(t, encodeError)

	require.NotContains(t, err.Error(), "secret-token-in-body", body)
	require.NotContains(t, string(encoded), "secret-token-in-body", body)
}

// TestCollection_UnmarshalJSON_OmitsBody confirms that a body that is not a collection is
// refused without repeating the body in the error
func TestCollection_UnmarshalJSON_OmitsBody(t *testing.T) {
	for _, body := range unmarshalBodies {
		requireErrorOmitsBody(t, (&Collection{}).UnmarshalJSON([]byte(body)), body)
	}
}
