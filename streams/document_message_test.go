package streams

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/rosetta/mapof"
	"github.com/stretchr/testify/require"
)

const (
	testMe       = "https://example.com/@me"
	testFriend   = "https://example.org/@friend"
	testAuthor   = "https://example.org/@author"
	testAudience = "https://example.org/@author/followers"
)

// testMention returns a Mention tag for an actor
func testMention(actorID string) map[string]any {
	return map[string]any{vocab.PropertyType: vocab.LinkTypeMention, vocab.PropertyHref: actorID}
}

// testMLSCreate returns a Create of an MLS message that is in hand and is not public
func testMLSCreate() map[string]any {
	return map[string]any{
		vocab.PropertyType:  vocab.ActivityTypeCreate,
		vocab.PropertyActor: testAuthor,
		vocab.PropertyTo:    []any{testMe},
		vocab.PropertyObject: map[string]any{
			vocab.PropertyType:      vocab.ObjectTypeNote,
			vocab.PropertyMediaType: vocab.MediaTypeMLS,
			vocab.PropertyContent:   "SGVsbG8sIGNpcGhlcnRleHQh",
		},
	}
}

// TestIsPublicIRI confirms that each spelling of the Public collection is recognized
func TestIsPublicIRI(t *testing.T) {
	require.True(t, IsPublicIRI(vocab.NamespaceActivityStreamsPublic))
	require.True(t, IsPublicIRI(vocab.NamespaceASPublic))
	require.True(t, IsPublicIRI(vocab.NamespacePublic))
	require.False(t, IsPublicIRI(testAudience))
	require.False(t, IsPublicIRI(""))
}

// TestDocument_IsMLSMessage confirms that only an object in hand with the MLS media type qualifies
func TestDocument_IsMLSMessage(t *testing.T) {

	require.True(t, NewDocument(map[string]any{vocab.PropertyMediaType: vocab.MediaTypeMLS}).IsMLSMessage())
	require.False(t, NewDocument(map[string]any{vocab.PropertyMediaType: "text/html"}).IsMLSMessage())
	require.False(t, NewDocument(map[string]any{}).IsMLSMessage())
	require.False(t, NilDocument().IsMLSMessage())

	client := &countingClient{}
	require.False(t, NewDocument("https://example.com/notes/1", WithClient(client)).IsMLSMessage())
	require.Zero(t, client.loads, "a bare URL is not loaded")
}

// TestDocument_IsMLSCreate confirms each condition of an MLS Create by removing one at a time
func TestDocument_IsMLSCreate(t *testing.T) {

	require.True(t, NewDocument(testMLSCreate()).IsMLSCreate())

	update := testMLSCreate()
	update[vocab.PropertyType] = vocab.ActivityTypeUpdate
	require.False(t, NewDocument(update).IsMLSCreate(), "an Update")

	client := &countingClient{}
	linked := testMLSCreate()
	linked[vocab.PropertyObject] = "https://example.com/notes/1"
	require.False(t, NewDocument(linked, WithClient(client)).IsMLSCreate(), "a linked object")
	require.Zero(t, client.loads, "a linked object is not loaded")

	plaintext := testMLSCreate()
	plaintext[vocab.PropertyObject].(map[string]any)[vocab.PropertyMediaType] = "text/html"
	require.False(t, NewDocument(plaintext).IsMLSCreate(), "another media type")

	untyped := testMLSCreate()
	delete(untyped[vocab.PropertyObject].(map[string]any), vocab.PropertyMediaType)
	require.False(t, NewDocument(untyped).IsMLSCreate(), "no media type")

	public := testMLSCreate()
	public[vocab.PropertyTo] = []any{vocab.NamespaceActivityStreamsPublic}
	require.False(t, NewDocument(public).IsMLSCreate(), "public addressing")
}

// TestDocument_IsMessageObject confirms the object types that can be a message between people
func TestDocument_IsMessageObject(t *testing.T) {

	for _, objectType := range []string{vocab.ObjectTypeNote, vocab.ObjectTypeArticle, vocab.ObjectTypePage, vocab.ObjectTypeChatMessage} {
		require.True(t, NewDocument(map[string]any{vocab.PropertyType: objectType}).IsMessageObject(), objectType)
	}

	for _, objectType := range []string{vocab.ObjectTypeKeyPackage, vocab.CoreTypeOrderedCollection, vocab.ActivityTypeCreate, ""} {
		require.False(t, NewDocument(map[string]any{vocab.PropertyType: objectType}).IsMessageObject(), objectType)
	}

	client := &countingClient{}
	require.False(t, NewDocument("https://example.com/notes/1", WithClient(client)).IsMessageObject())
	require.Zero(t, client.loads, "a bare URL is not loaded")
}

// TestDocument_VisibleRecipients confirms that to and cc are read in order, by ID, once each,
// and that blind recipients are left out
func TestDocument_VisibleRecipients(t *testing.T) {

	document := NewDocument(map[string]any{
		vocab.PropertyTo:  []any{testMe, map[string]any{vocab.PropertyID: testFriend}, ""},
		vocab.PropertyCC:  []any{testFriend, testAudience},
		vocab.PropertyBTo: []any{"https://example.org/@hidden"},
		vocab.PropertyBCC: "https://example.org/@hidden2",
	})

	require.Equal(t, []string{testMe, testFriend, testAudience}, document.VisibleRecipients())
	require.Empty(t, NewDocument(map[string]any{}).VisibleRecipients())
	require.Empty(t, NilDocument().VisibleRecipients())
}

// TestDocument_MentionsAll confirms that every ID needs its own Mention tag
func TestDocument_MentionsAll(t *testing.T) {

	object := NewDocument(map[string]any{
		vocab.PropertyTag: []any{
			testMention(testMe),
			map[string]any{vocab.PropertyType: "Hashtag", vocab.PropertyHref: testFriend},
		},
	})

	require.True(t, object.MentionsAll(testMe))
	require.True(t, object.MentionsAll(), "no one is left unmentioned")
	require.False(t, object.MentionsAll(testMe, testFriend), "a Hashtag is not a Mention")
	require.False(t, NilDocument().MentionsAll())

	client := &countingClient{}
	require.False(t, NewDocument("https://example.com/notes/1", WithClient(client)).MentionsAll(testMe))
	require.Zero(t, client.loads, "a bare URL is not loaded")
}

// TestDocument_TagsWithMentions confirms that existing tags are kept, that a missing Mention is
// added once, and that the document is not changed
func TestDocument_TagsWithMentions(t *testing.T) {

	hashtag := map[string]any{vocab.PropertyType: "Hashtag", vocab.PropertyName: "#go"}
	value := map[string]any{
		vocab.PropertyTag: []any{hashtag, testMention(testMe), "https://example.com/tags/bare"},
	}

	result := NewDocument(value).TagsWithMentions(testMe, testFriend, testFriend)

	require.Equal(t, []any{mapof.Any(hashtag), mapof.Any(testMention(testMe)), mapof.Any(testMention(testFriend))}, result)
	require.Len(t, value[vocab.PropertyTag], 3, "the document keeps its own tags")

	require.Equal(t, []any{mapof.Any(testMention(testMe))}, NewDocument(map[string]any{}).TagsWithMentions(testMe))
	require.Empty(t, NewDocument(map[string]any{}).TagsWithMentions())
}

// TestDirectAudience confirms that the object's recipients are read before the activity's
func TestDirectAudience(t *testing.T) {

	activity := NewDocument(map[string]any{vocab.PropertyTo: []any{testMe}})
	object := NewDocument(map[string]any{vocab.PropertyTo: []any{testFriend}})

	require.Equal(t, []string{testFriend}, DirectAudience(activity, object))
	require.Equal(t, []string{testMe}, DirectAudience(activity, NewDocument(map[string]any{})), "an object that names no one")
	require.Equal(t, []string{testMe}, DirectAudience(activity, NilDocument()))

	client := &countingClient{}
	require.Equal(t, []string{testMe}, DirectAudience(activity, NewDocument("https://example.com/notes/1", WithClient(client))))
	require.Zero(t, client.loads, "a linked object is not loaded")
}

// TestIsDirectMessage confirms that a message is direct when it names the actor and mentions
// everyone else it names, and that a public, followers-only, or limited post is not
func TestIsDirectMessage(t *testing.T) {

	create := func(activity map[string]any, object map[string]any) Document {
		activity[vocab.PropertyType] = vocab.ActivityTypeCreate

		if _, hasActor := activity[vocab.PropertyActor]; !hasActor {
			activity[vocab.PropertyActor] = testAuthor
		}

		if object != nil {
			activity[vocab.PropertyObject] = object
		}

		return NewDocument(activity)
	}

	tests := []struct {
		name         string
		activity     Document
		followersURL string
		expected     bool
	}{
		{"addressed to me alone", create(map[string]any{vocab.PropertyTo: []any{testMe}}, nil), "", true},
		{"addressed to me by cc", create(map[string]any{vocab.PropertyCC: []any{testMe}}, nil), "", true},
		{"addressed on the object only", create(map[string]any{}, map[string]any{vocab.PropertyTo: []any{testMe}}), "", true},
		{"everyone else is mentioned", create(map[string]any{}, map[string]any{
			vocab.PropertyTo:  []any{testMe, testFriend},
			vocab.PropertyTag: []any{testMention(testFriend)},
		}), "", true},
		{"someone else is not mentioned", create(map[string]any{}, map[string]any{vocab.PropertyTo: []any{testMe, testFriend}}), "", false},
		{"limited post on the activity", create(map[string]any{vocab.PropertyTo: []any{testMe, testFriend}}, nil), "", false},
		{"directMessage property", create(map[string]any{}, map[string]any{
			vocab.PropertyTo:            []any{testMe, testFriend},
			vocab.PropertyDirectMessage: true,
		}), "", true},
		{"MLS message", create(map[string]any{}, map[string]any{
			vocab.PropertyTo:        []any{testMe, testFriend},
			vocab.PropertyMediaType: vocab.MediaTypeMLS,
		}), "", true},
		{"followers-only reply that mentions me", create(map[string]any{}, map[string]any{
			vocab.PropertyTo:  []any{testAudience},
			vocab.PropertyCC:  []any{testMe},
			vocab.PropertyTag: []any{testMention(testMe)},
		}), "", false},
		{"known followers collection", create(map[string]any{}, map[string]any{
			vocab.PropertyTo:            []any{testMe, testAudience},
			vocab.PropertyDirectMessage: true,
		}), testAudience, false},
		{"followers-only post", create(map[string]any{vocab.PropertyTo: []any{testAudience}}, nil), "", false},
		{"public post that names me", create(map[string]any{vocab.PropertyTo: []any{vocab.NamespaceActivityStreamsPublic}, vocab.PropertyCC: []any{testMe}}, nil), "", false},
		{"quiet public post that names me", create(map[string]any{vocab.PropertyTo: []any{testMe}, vocab.PropertyCC: []any{vocab.NamespaceASPublic}}, nil), "", false},
		{"addressed to someone else", create(map[string]any{vocab.PropertyTo: []any{testFriend}}, nil), "", false},
		{"my own message to someone else", create(map[string]any{vocab.PropertyActor: testMe}, map[string]any{
			vocab.PropertyTo:  []any{testFriend},
			vocab.PropertyTag: []any{testMention(testFriend)},
		}), "", true},
		{"no addressing", create(map[string]any{}, nil), "", false},
		{"my own message to no one", create(map[string]any{vocab.PropertyActor: testMe}, nil), "", false},
		{"addressed to me alone, with a known followers collection", create(map[string]any{vocab.PropertyTo: []any{testMe}}, nil), testAudience, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.expected, IsDirectMessage(test.activity, test.activity.Object(), testMe, test.followersURL))
		})
	}

	// RULE: With no actor to compare, only an MLS message is direct
	plain := create(map[string]any{vocab.PropertyTo: []any{testMe}}, nil)
	require.False(t, IsDirectMessage(plain, plain.Object(), "", ""))

	encrypted := NewDocument(testMLSCreate())
	require.True(t, IsDirectMessage(encrypted, encrypted.Object(), "", ""))
}

// TestDocument_VisibleRecipients_ManyRecipients confirms that a long list of recipients, whose
// length the sender chooses, is read in linear time
func TestDocument_VisibleRecipients_ManyRecipients(t *testing.T) {

	const count = 100_000

	to := make([]any, count)

	for index := range to {
		to[index] = "https://example.com/@" + strconv.Itoa(index)
	}

	document := NewDocument(map[string]any{vocab.PropertyTo: to, vocab.PropertyCC: to})

	start := time.Now()
	result := document.VisibleRecipients()
	elapsed := time.Since(start)

	require.Len(t, result, count)
	require.Equal(t, to[0], result[0], "the first recipient keeps its place")
	require.Equal(t, to[count-1], result[count-1], "the last recipient keeps its place")
	require.Less(t, elapsed, 3*time.Second, "reading %d recipients took %s", count, elapsed)
}

// TestDocument_MentionsAll_ManyIDs confirms that a long list of IDs is compared with the
// mentions in linear time
func TestDocument_MentionsAll_ManyIDs(t *testing.T) {

	const mentionCount = 5_000
	const idCount = 400_000

	tags := make([]any, mentionCount)

	for index := range tags {
		tags[index] = testMention("https://example.com/@" + strconv.Itoa(index))
	}

	// Every ID is the last mention, so a search through the list reads all of it
	last := "https://example.com/@" + strconv.Itoa(mentionCount-1)
	ids := slices.Repeat([]string{last}, idCount)

	object := NewDocument(map[string]any{vocab.PropertyTag: tags})

	start := time.Now()
	result := object.MentionsAll(ids...)
	elapsed := time.Since(start)

	require.True(t, result)
	require.Less(t, elapsed, 3*time.Second, "comparing %d IDs took %s", idCount, elapsed)
}

// TestDocument_VisibleRecipients_BareURL confirms that a bare URL is not loaded to find its recipients
func TestDocument_VisibleRecipients_BareURL(t *testing.T) {

	client := &countingClient{}
	document := NewDocument("https://example.com/notes/1", WithClient(client))

	require.Empty(t, document.VisibleRecipients())
	require.Zero(t, client.loads, "a bare URL is not loaded")
}

// TestDocument_TagsWithMentions_BareURL confirms that a bare URL is not loaded to find its tags,
// so only the new Mentions are returned
func TestDocument_TagsWithMentions_BareURL(t *testing.T) {

	client := &countingClient{}
	document := NewDocument("https://example.com/notes/1", WithClient(client))

	require.Equal(t, []any{mapof.Any(testMention(testFriend))}, document.TagsWithMentions(testFriend))
	require.Zero(t, client.loads, "a bare URL is not loaded")
}

// TestIsDirectMessage_MLS confirms that an MLS message is direct only when it is not public
func TestIsDirectMessage_MLS(t *testing.T) {

	// A private MLS message is direct, even to an actor it does not name
	private := NewDocument(testMLSCreate())
	require.True(t, IsDirectMessage(private, private.Object(), testFriend, ""))
	require.True(t, IsDirectMessage(private, private.Object(), "", ""))

	// A private MLS message is direct when it is addressed to the author's followers
	followers := testMLSCreate()
	followers[vocab.PropertyTo] = []any{testAudience}
	followersDocument := NewDocument(followers)
	require.True(t, IsDirectMessage(followersDocument, followersDocument.Object(), testMe, testAudience))

	// A public MLS message is an ordinary post, wherever Public is named
	for _, publicIRI := range []string{vocab.NamespaceActivityStreamsPublic, vocab.NamespaceASPublic, vocab.NamespacePublic} {

		onActivity := testMLSCreate()
		onActivity[vocab.PropertyTo] = []any{testMe, publicIRI}
		activity := NewDocument(onActivity)
		require.False(t, IsDirectMessage(activity, activity.Object(), testMe, ""), publicIRI)
		require.False(t, IsDirectMessage(activity, activity.Object(), "", ""), publicIRI)

		onObject := testMLSCreate()
		onObject[vocab.PropertyObject].(map[string]any)[vocab.PropertyCC] = []any{testMe, publicIRI}
		object := NewDocument(onObject)
		require.False(t, IsDirectMessage(object, object.Object(), testMe, ""), publicIRI)
	}
}
