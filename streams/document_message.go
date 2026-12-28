package streams

import (
	"slices"

	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/rosetta/mapof"
)

/******************************************
 * Messages
 ******************************************/

// IsMLSMessage returns TRUE if this document is an object in hand whose media type is MLS
// ciphertext. It does not load a bare URL.
func (document Document) IsMLSMessage() bool {
	return document.IsMap() && (document.MediaType() == vocab.MediaTypeMLS)
}

// IsMLSCreate returns TRUE if this document is a Create whose object is an MLS message in hand,
// and that is not addressed to the public.
func (document Document) IsMLSCreate() bool {

	if document.Type() != vocab.ActivityTypeCreate {
		return false
	}

	// RULE: An object that is only a link is not loaded to learn its media type
	if !document.Object().IsMLSMessage() {
		return false
	}

	// RULE: Group ciphertext is not public, so a public "MLS" message is treated as any other post
	return document.NotPublic()
}

// IsMessageObject returns TRUE if this document is an object in hand of a type that can be a
// message between people: a Note, an Article, a Page, or a ChatMessage.
func (document Document) IsMessageObject() bool {

	if !document.IsMap() {
		return false
	}

	switch document.Type() {

	case vocab.ObjectTypeNote, vocab.ObjectTypeArticle, vocab.ObjectTypePage, vocab.ObjectTypeChatMessage:
		return true
	}

	return false
}

// VisibleRecipients returns the ID of every recipient that the document names in its to and cc
// properties, without duplicates. It loads nothing.
func (document Document) VisibleRecipients() []string {

	result := make([]string, 0)

	// RULE: A bare URL is not loaded to find its recipients
	if !document.IsMap() {
		return result
	}

	// RULE: The sender chooses the length of these lists, so duplicates are found with a set
	seen := make(map[string]struct{})

	for _, property := range []string{vocab.PropertyTo, vocab.PropertyCC} {
		for id := range document.Get(property).RangeIDs() {

			if _, exists := seen[id]; exists {
				continue
			}

			seen[id] = struct{}{}
			result = append(result, id)
		}
	}

	return result
}

// MentionsAll returns TRUE if this document is an object in hand with a Mention tag for each of
// the provided IDs.
func (document Document) MentionsAll(ids ...string) bool {

	if !document.IsMap() {
		return false
	}

	// RULE: The sender chooses the number of mentions, so they are found with a set
	mentions := make(map[string]struct{})

	for mention := range document.RangeMentions() {
		mentions[mention] = struct{}{}
	}

	for _, id := range ids {
		if _, exists := mentions[id]; !exists {
			return false
		}
	}

	return true
}

// TagsWithMentions returns the document's tags that are objects, followed by a new Mention for
// each of the provided IDs that has none. It does not change the document.
func (document Document) TagsWithMentions(ids ...string) []any {

	// RULE: A bare URL is not loaded to find its tags, so it reads as a document with none
	if !document.IsMap() {
		document = NilDocument()
	}

	result := make([]any, 0)

	for tag := range document.Tag().Range() {

		// RULE: A tag written as a bare URL is dropped, because reading it would load it
		if tag.IsMap() {
			result = append(result, tag.Map())
		}
	}

	mentioned := slices.Collect(document.RangeMentions())

	for _, id := range ids {

		if slices.Contains(mentioned, id) {
			continue
		}

		mentioned = append(mentioned, id)
		result = append(result, mapof.Any{
			vocab.PropertyType: vocab.LinkTypeMention,
			vocab.PropertyHref: id,
		})
	}

	return result
}

// DirectAudience returns the visible recipients of a message: those of its object, or those of
// the activity when the object is not in hand or names no one.
func DirectAudience(activity Document, object Document) []string {

	if object.IsMap() {
		if result := object.VisibleRecipients(); len(result) > 0 {
			return result
		}
	}

	return activity.VisibleRecipients()
}

// IsDirectMessage returns TRUE if a Create or Update is a direct message to the actor at
// `actorID`, and FALSE if it is an ordinary post. `followersURL` is the followers collection
// of the activity's author, or "" when it is not known.
func IsDirectMessage(activity Document, object Document, actorID string, followersURL string) bool {

	audience := DirectAudience(activity, object)

	// RULE: A post addressed to the public is an ordinary post, even when it is MLS-encrypted
	if slices.ContainsFunc(audience, IsPublicIRI) {
		return false
	}

	// RULE: Anything else that is MLS-encrypted is a private message, with no further test
	if object.IsMLSMessage() {
		return true
	}

	// RULE: A post addressed to the author's followers is an ordinary post
	if (followersURL != "") && slices.Contains(audience, followersURL) {
		return false
	}

	// RULE: A post that does not name the actor, and that they did not write, was not sent to them directly
	if actorID == "" {
		return false
	}

	if isNamed, isAuthor := slices.Contains(audience, actorID), activity.ActorID() == actorID; !isNamed && !isAuthor {
		return false
	}

	// RULE: A message that names only the actor is direct, as Lemmy's private messages are
	others := slices.DeleteFunc(slices.Clone(audience), func(id string) bool { return id == actorID })

	if len(others) == 0 {
		return len(audience) > 0
	}

	if object.IsMap() && object.Get(vocab.PropertyDirectMessage).Bool() {
		return true
	}

	// RULE: Otherwise every other recipient must be mentioned, which a collection is not
	return object.MentionsAll(others...)
}
