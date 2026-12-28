package validator

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/stretchr/testify/assert"
)

// blankRequest returns a minimal request for validators that do not inspect it.
func blankRequest() *http.Request {
	return httptest.NewRequest(http.MethodPost, "https://example.com/inbox", nil)
}

// TestNone confirms the None validator always returns Valid (the request was
// authenticated by some external means).
func TestNone(t *testing.T) {

	v := NewNone()
	activity := streams.NewDocument(map[string]any{})

	assert.Equal(t, ResultValid, v.Validate(blankRequest(), &activity))
}

// actorDocument builds an activity whose actor is an embedded object with the
// given ID. (A bare-string actor reference would require a remote dereference,
// which the offline test environment cannot perform, so the actor is inlined.)
func actorDocument(actorID string) streams.Document {
	return streams.NewDocument(map[string]any{
		vocab.PropertyActor: map[string]any{
			vocab.PropertyID:   actorID,
			vocab.PropertyType: vocab.ActorTypePerson,
		},
	})
}

// TestMatchActor confirms the actor must match the configured actor ID.
func TestMatchActor(t *testing.T) {

	v := NewMatchActor("https://example.com/users/alice")

	t.Run("matching actor -> valid", func(t *testing.T) {
		activity := actorDocument("https://example.com/users/alice")
		assert.Equal(t, ResultValid, v.Validate(blankRequest(), &activity))
	})

	t.Run("different actor -> invalid", func(t *testing.T) {
		activity := actorDocument("https://example.com/users/eve")
		assert.Equal(t, ResultInvalid, v.Validate(blankRequest(), &activity))
	})

	t.Run("missing actor -> invalid", func(t *testing.T) {
		activity := streams.NewDocument(map[string]any{})
		assert.Equal(t, ResultInvalid, v.Validate(blankRequest(), &activity))
	})
}

// TestMatchActor_BareURL confirms that an actor written as a bare URL is compared as written,
// with or without a client, and is never loaded
func TestMatchActor_BareURL(t *testing.T) {

	const aliceID = "https://example.com/users/alice"
	const malloryID = "https://example.com/users/mallory"

	v := NewMatchActor(aliceID)

	t.Run("matching actor, no client -> valid", func(t *testing.T) {
		activity := streams.NewDocument(map[string]any{vocab.PropertyActor: aliceID})
		assert.Equal(t, ResultValid, v.Validate(blankRequest(), &activity))
	})

	t.Run("another actor whose document claims the expected id -> invalid", func(t *testing.T) {

		// Mallory's own server answers for her URL, with Alice's id
		client := &actorClient{actor: map[string]any{
			vocab.PropertyID:   aliceID,
			vocab.PropertyType: vocab.ActorTypePerson,
		}}

		activity := streams.NewDocument(map[string]any{vocab.PropertyActor: malloryID}, streams.WithClient(client))

		assert.Equal(t, ResultInvalid, v.Validate(blankRequest(), &activity))
		assert.Empty(t, client.loaded, "the actor must not be loaded")
	})

	t.Run("matching actor, with a client -> valid and not loaded", func(t *testing.T) {

		client := &actorClient{actor: map[string]any{vocab.PropertyID: malloryID}}
		activity := streams.NewDocument(map[string]any{vocab.PropertyActor: aliceID}, streams.WithClient(client))

		assert.Equal(t, ResultValid, v.Validate(blankRequest(), &activity))
		assert.Empty(t, client.loaded, "the actor must not be loaded")
	})
}

// TestSimpleValidators_MissingArguments confirms that MatchActor refuses a nil activity, and
// that None accepts one, as it accepts everything
func TestSimpleValidators_MissingArguments(t *testing.T) {
	assert.Equal(t, ResultInvalid, NewMatchActor("https://example.com/users/alice").Validate(blankRequest(), nil))
	assert.Equal(t, ResultInvalid, NewMatchActor("").Validate(nil, nil), "an empty actor ID matches no missing activity")
	assert.Equal(t, ResultValid, NewNone().Validate(nil, nil))
}

// TestMatchActor_EmptyActor confirms that a validator built with no actor ID matches no
// activity, including one that names no actor
func TestMatchActor_EmptyActor(t *testing.T) {

	v := NewMatchActor("")
	activity := streams.NewDocument(map[string]any{"type": "Create"})

	assert.Equal(t, ResultInvalid, v.Validate(blankRequest(), &activity))
}
