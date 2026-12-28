package streams

import (
	"testing"

	"github.com/EmissarySocial/hannibal/corpus"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/stretchr/testify/require"
)

// TestIsActivity confirms that every activity type that vocab defines is an activity, and
// that IsActivity gives the answer that vocab.ValidateActivityType does
func TestIsActivity(t *testing.T) {

	activityTypes := []string{
		vocab.ActivityTypeAccept,
		vocab.ActivityTypeAdd,
		vocab.ActivityTypeAnnounce,
		vocab.ActivityTypeArrive,
		vocab.ActivityTypeBlock,
		vocab.ActivityTypeCreate,
		vocab.ActivityTypeDelete,
		vocab.ActivityTypeDislike,
		vocab.ActivityTypeFlag,
		vocab.ActivityTypeFollow,
		vocab.ActivityTypeIgnore,
		vocab.ActivityTypeInvite,
		vocab.ActivityTypeJoin,
		vocab.ActivityTypeLeave,
		vocab.ActivityTypeLike,
		vocab.ActivityTypeListen,
		vocab.ActivityTypeMove,
		vocab.ActivityTypeOffer,
		vocab.ActivityTypeReject,
		vocab.ActivityTypeRead,
		vocab.ActivityTypeRemove,
		vocab.ActivityTypeTentativeReject,
		vocab.ActivityTypeTentativeAccept,
		vocab.ActivityTypeTravel,
		vocab.ActivityTypeUndo,
		vocab.ActivityTypeUpdate,
		vocab.ActivityTypeView,
		vocab.ActivityTypeEmojiReact,
		vocab.ActivityTypeEmojiReactAlt,
		vocab.ActivityTypeQuoteRequest,
		vocab.CoreTypeActivity,
	}

	for _, activityType := range activityTypes {
		require.True(t, IsActivity(activityType), activityType)
		require.Equal(t, activityType, vocab.ValidateActivityType(activityType), activityType)
		require.Equal(t, vocab.DocumentCategoryActivity, DocumentCategory(activityType), activityType)
	}

	others := []string{
		"",
		"create",
		" Create ",
		"SomethingMadeUp",
		vocab.Unknown,
		vocab.ActorTypePerson,
		vocab.ObjectTypeNote,
		vocab.CoreTypeObject,
		vocab.CoreTypeCollection,
		vocab.LinkTypeMention,
		vocab.ActivityTypeQuestion,
		vocab.ObjectTypeChatMessage,
	}

	for _, other := range others {
		require.False(t, IsActivity(other), other)
		require.Equal(t, vocab.Unknown, vocab.ValidateActivityType(other), other)
	}
}

// TestDocument_EmojiReact confirms that an EmojiReact is categorized and unwrapped as an activity
func TestDocument_EmojiReact(t *testing.T) {

	for _, activityType := range []string{vocab.ActivityTypeEmojiReact, vocab.ActivityTypeEmojiReactAlt, vocab.ActivityTypeQuoteRequest, vocab.CoreTypeActivity} {

		document := NewDocument(map[string]any{
			vocab.PropertyType:  activityType,
			vocab.PropertyActor: "https://example.com/users/alice",
			vocab.PropertyObject: map[string]any{
				vocab.PropertyID:   "https://example.com/notes/1",
				vocab.PropertyType: vocab.ObjectTypeNote,
			},
		})

		require.True(t, document.IsActivity(), activityType)
		require.False(t, document.NotActivity(), activityType)
		require.Equal(t, vocab.DocumentCategoryActivity, document.DocumentCategory(), activityType)
		require.Equal(t, "https://example.com/notes/1", document.UnwrapActivity().ID(), activityType)
	}
}

// TestIsObject confirms that a poll and a chat message are objects, and that each object type
// is categorized as one
func TestIsObject(t *testing.T) {

	for _, objectType := range []string{vocab.ObjectTypeNote, vocab.ActivityTypeQuestion, vocab.ObjectTypeChatMessage} {
		require.True(t, IsObject(objectType), objectType)
		require.Equal(t, objectType, vocab.ValidateObjectType(objectType), objectType)
		require.Equal(t, vocab.DocumentCategoryObject, DocumentCategory(objectType), objectType)
	}

	for _, other := range []string{"", vocab.ActivityTypeCreate, vocab.ActorTypePerson, vocab.CoreTypeCollection} {
		require.False(t, IsObject(other), other)
	}
}

// TestDocument_UnwrapActivity_Question confirms that a Mastodon poll unwraps to its Question,
// read from the corpus
func TestDocument_UnwrapActivity_Question(t *testing.T) {

	examples, err := corpus.Fediverse(corpus.World{Actor: "https://example.com/users/alice", Followers: "https://example.com/users/alice/followers"})
	require.NoError(t, err)

	for _, example := range examples {

		if example.Name != "mastodon-create-question" {
			continue
		}

		value, err := example.Document()
		require.NoError(t, err)

		activity := NewDocument(value)
		require.True(t, activity.IsActivity())

		object := activity.UnwrapActivity()
		require.Equal(t, vocab.ActivityTypeQuestion, object.Type())
		require.True(t, object.IsObject())
		require.Equal(t, activity.Object().ID(), object.ID())
		return
	}

	require.Fail(t, "The corpus has no mastodon-create-question example")
}
