package vocab

// ValidateActivityType validates the ActivityPub "type" of the given activity.
// It returns "Unknown" if the type is not recognized.
func ValidateActivityType(activityType string) string {

	switch activityType {

	case ActivityTypeAccept,
		ActivityTypeAdd,
		ActivityTypeAnnounce,
		ActivityTypeArrive,
		ActivityTypeBlock,
		ActivityTypeCreate,
		ActivityTypeDelete,
		ActivityTypeDislike,
		ActivityTypeFlag,
		ActivityTypeFollow,
		ActivityTypeIgnore,
		ActivityTypeInvite,
		ActivityTypeJoin,
		ActivityTypeLeave,
		ActivityTypeLike,
		ActivityTypeListen,
		ActivityTypeMove,
		ActivityTypeOffer,
		ActivityTypeReject,
		ActivityTypeRead,
		ActivityTypeRemove,
		ActivityTypeTentativeReject,
		ActivityTypeTentativeAccept,
		ActivityTypeTravel,
		ActivityTypeUndo,
		ActivityTypeUpdate,
		ActivityTypeView,
		ActivityTypeEmojiReact,
		ActivityTypeEmojiReactAlt,
		ActivityTypeQuoteRequest,
		CoreTypeActivity:

		return activityType
	}

	return Unknown
}

// ValidateActorType validates the ActivityPub "type" of the given actor.
// It returns "Unknown" if the type is not recognized.
func ValidateActorType(actorType string) string {

	switch actorType {

	case ActorTypeApplication,
		ActorTypeGroup,
		ActorTypeOrganization,
		ActorTypePerson,
		ActorTypeService:

		return actorType
	}

	return Unknown
}

// ValidateObjectType validates the ActivityPub "type" of the given object or link.
// It returns "Unknown" if the type is not recognized.
func ValidateObjectType(objectType string) string {

	switch objectType {

	case ObjectTypeArticle,
		ObjectTypeAudio,
		ObjectTypeDocument,
		ObjectTypeEvent,
		ObjectTypeImage,
		ObjectTypeNote,
		ObjectTypePage,
		ObjectTypePlace,
		ObjectTypeProfile,
		ObjectTypeRelationship,
		ObjectTypeTombstone,
		ObjectTypeVideo,
		ObjectTypeKey,
		ObjectTypeQuoteAuthorization,
		ObjectTypeGroupInfo,
		ObjectTypeKeyPackage,
		ObjectTypePublicMessage,
		ObjectTypePrivateMessage,
		ObjectTypeWelcome,
		ObjectTypeChatMessage,
		ActivityTypeQuestion, // A poll is read as an object, as Mastodon sends it
		LinkTypeMention,
		LinkTypeHashtag,
		CoreTypeObject,
		CoreTypeLink:

		return objectType
	}

	return Unknown
}
