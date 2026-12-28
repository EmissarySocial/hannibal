package streams

import (
	"github.com/EmissarySocial/hannibal/property"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/rosetta/convert"
	"github.com/benpate/rosetta/mapof"
	"github.com/benpate/rosetta/sliceof"
)

// Image represents an ActivityStreams Image object (a string, map, or slice value).
// https://www.w3.org/ns/activitystreams#Image
type Image struct {
	value any
}

// NewImage creates a new Image object from a JSON-LD value (string, map[string]any, or []any)
func NewImage(value any) Image {

	// RULE: A wrapper whose Raw value wraps itself makes an empty Image, instead of looping forever
	for range maxDepth {

		// NILCHECK: allow `nil` values to become empty images
		if value == nil {
			return Image{}
		}

		switch typed := value.(type) {

		// Unwrap a Document or a property.Value, and look again
		case Document:
			value = typed.getValue().Raw()
			continue

		// NewValue reads a nil pointer as Nil, so no method is ever called on one
		case property.Value:
			value = property.NewValue(typed).Raw()
			continue

		case Image:
			return typed

		case string:
			return Image{value: typed}

		case map[string]any:
			return Image{value: typed}

		case []any:
			return Image{value: typed}

		case mapof.Any:
			return Image{value: map[string]any(typed)}

		case sliceof.Any:
			return Image{value: []any(typed)}
		}

		return Image{""}
	}

	return Image{}
}

// URL returns the Image's URL property.
// https://www.w3.org/TR/activitystreams-vocabulary/#dfn-href
// Note: URL is an alias for Href, which is the proper name to use
func (image Image) URL() string {
	return image.Href()
}

// Href returns the Image's address when it is an absolute http or https URL, and an empty
// string otherwise. https://www.w3.org/TR/activitystreams-vocabulary/#dfn-href
func (image Image) Href() string {

	// RULE: The address comes from another server and is written into pages, so any other
	// scheme, such as `javascript:`, is never returned
	if href := image.rawHref(); isWebAddress(href) {
		return href
	}

	return ""
}

// rawHref returns the Image's address as the document wrote it, from "href" and then "url"
func (image Image) rawHref() string {

	switch typed := image.head().value.(type) {

	case string:
		return typed

	case map[string]any:

		if href := convert.String(typed[vocab.PropertyHref]); href != "" {
			return href
		}

		if url := convert.String(typed[vocab.PropertyURL]); url != "" {

			return url
		}
	}

	return ""
}

// head returns the Image itself, or the first item of a list, looking through nested lists
func (image Image) head() Image {

	// RULE: A list that contains itself reads as an empty Image, instead of overflowing the stack
	for range maxDepth {

		list, isList := image.value.([]any)

		if !isList {
			return image
		}

		if len(list) == 0 {
			return Image{}
		}

		image = NewImage(list[0])
	}

	return Image{}
}

// Summary returns the Image's Summary property.
// https://www.w3.org/TR/activitystreams-vocabulary/#dfn-summary
func (image Image) Summary() string {

	if object, isObject := image.head().value.(map[string]any); isObject {
		return plainText(convert.String(object[vocab.PropertySummary]))
	}

	return ""
}

// AltText returns the Image's description as plain text, for readers who cannot see it:
// its Name, which Mastodon and Emissary send, or else its Summary.
func (image Image) AltText() string {

	object, isObject := image.head().value.(map[string]any)

	if !isObject {
		return ""
	}

	if name := plainText(convert.String(object[vocab.PropertyName])); name != "" {
		return name
	}

	return plainText(convert.String(object[vocab.PropertySummary]))
}

// MediaType returns the Image's MediaType property.
// https://www.w3.org/TR/activitystreams-vocabulary/#dfn-mediatype
func (image Image) MediaType() string {

	if object, isObject := image.head().value.(map[string]any); isObject {
		return plainText(convert.String(object[vocab.PropertyMediaType]))
	}

	return ""
}

// Height returns the Image's Height property.
// https://www.w3.org/TR/activitystreams-vocabulary/#dfn-height
func (image Image) Height() int {

	if object, isObject := image.head().value.(map[string]any); isObject {
		return convert.Int(object[vocab.PropertyHeight])
	}

	return 0
}

// Width returns the Image's Width property.
// https://www.w3.org/TR/activitystreams-vocabulary/#dfn-width
func (image Image) Width() int {

	if object, isObject := image.head().value.(map[string]any); isObject {
		return convert.Int(object[vocab.PropertyWidth])
	}

	return 0
}

// IsNil returns TRUE if this image is nil (having no URL)
func (image Image) IsNil() bool {
	return image.URL() == ""
}

// NotNil returns TRUE if this image has a URL
func (image Image) NotNil() bool {
	return !image.IsNil()
}

// HasHeight returns TRUE if this image has a height defined
func (image Image) HasHeight() bool {
	return image.Height() > 0
}

// HasWidth returns TRUE if this image has a width defined
func (image Image) HasWidth() bool {
	return image.Width() > 0
}

// HasDimensions returns TRUE if this image has both a height and width defined
func (image Image) HasDimensions() bool {
	return image.HasHeight() && image.HasWidth()
}

// AspectRatio calculates the aspect ratio of the image (width / height)
// If height and width are not available, then 0 is returned
func (image Image) AspectRatio() float64 {
	if image.HasDimensions() {
		return float64(image.Width()) / float64(image.Height())
	}

	return 0
}
