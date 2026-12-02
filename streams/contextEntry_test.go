package streams

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestContextEntry_WithExtension_ZeroValue confirms WithExtension works on an entry built without
// NewContextEntry, whose Extensions map is nil
func TestContextEntry_WithExtension_ZeroValue(t *testing.T) {

	entry := ContextEntry{Vocabulary: "https://test.com"}
	require.Nil(t, entry.Extensions)

	result := entry.WithExtension("dog", "https://dog.com/ns/activitystreams")

	require.Same(t, &entry, result)
	require.Equal(t, map[string]string{"dog": "https://dog.com/ns/activitystreams"}, entry.Extensions)
}

// TestContextEntry_RoundTrip_NoVocabulary confirms that an object entry with no @vocab is
// written back without one
func TestContextEntry_RoundTrip_NoVocabulary(t *testing.T) {

	roundTrip := func(original string) string {
		t.Helper()

		var entry ContextEntry
		require.NoError(t, json.Unmarshal([]byte(original), &entry))

		result, err := json.Marshal(entry)
		require.NoError(t, err)

		return string(result)
	}

	// Mastodon's own entry names terms, and no vocabulary
	original := `{"toot":"http://joinmastodon.org/ns#","discoverable":"toot:discoverable"}`
	require.JSONEq(t, original, roundTrip(original))

	original = `{"@language":"en"}`
	require.JSONEq(t, original, roundTrip(original))

	// An entry that has a vocabulary keeps it
	original = `{"@vocab":"https://www.w3.org/ns/activitystreams","@language":"en"}`
	require.JSONEq(t, original, roundTrip(original))

	// A whole context, as a list of both forms
	original = `["https://www.w3.org/ns/activitystreams",{"toot":"http://joinmastodon.org/ns#"}]`

	var context Context
	require.NoError(t, json.Unmarshal([]byte(original), &context))

	result, err := json.Marshal(context)
	require.NoError(t, err)
	require.JSONEq(t, original, string(result))
}
