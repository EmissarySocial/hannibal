package streams

import "github.com/EmissarySocial/hannibal/vocab"

// DocumentCategory returns the higher level category for the provided document type: [Activity, Actor, Collection, Object]
func DocumentCategory(documentType string) string {

	if IsActivity(documentType) {
		return vocab.DocumentCategoryActivity
	}

	if IsActor(documentType) {
		return vocab.DocumentCategoryActor
	}

	if IsCollection(documentType) {
		return vocab.DocumentCategoryCollection
	}

	return vocab.DocumentCategoryObject
}

// IsActivity returns TRUE if the provided document type is an ActivityStreams Activity type.
func IsActivity(documentType string) bool {
	return vocab.ValidateActivityType(documentType) != vocab.Unknown
}

// IsActor returns TRUE if the provided document type is an ActivityStreams Actor type.
func IsActor(documentType string) bool {

	switch documentType {

	case vocab.ActorTypeApplication,
		vocab.ActorTypeGroup,
		vocab.ActorTypePerson,
		vocab.ActorTypeOrganization,
		vocab.ActorTypeService:
		return true
	}

	return false
}

// IsCollection returns TRUE if the provided document type is an ActivityStreams Collection type.
func IsCollection(documentType string) bool {

	switch documentType {

	case vocab.CoreTypeCollection,
		vocab.CoreTypeCollectionPage,
		vocab.CoreTypeOrderedCollection,
		vocab.CoreTypeOrderedCollectionPage:

		return true
	}

	return false
}

// IsObject returns TRUE if the provided document type is an ActivityStreams Object type.
func IsObject(documentType string) bool {

	switch documentType {

	case vocab.ObjectTypeArticle,
		vocab.ObjectTypeAudio,
		vocab.ObjectTypeDocument,
		vocab.ObjectTypeEvent,
		vocab.ObjectTypeImage,
		vocab.ObjectTypeNote,
		vocab.ObjectTypePage,
		vocab.ObjectTypePlace,
		vocab.ObjectTypeProfile,
		vocab.ObjectTypeRelationship,
		vocab.ObjectTypeTombstone,
		vocab.ObjectTypeVideo,
		vocab.ObjectTypeChatMessage,
		vocab.ActivityTypeQuestion: // A poll is read as an object, as Mastodon sends it

		return true
	}

	return false
}
