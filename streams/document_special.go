package streams

import (
	"html"
	"mime"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/rosetta/sliceof"
)

/******************************************
 * Type Detection
 ******************************************/

// DocumentCategory returns the high-level category (Actor, Activity, Object, or Collection) of the Document.
func (document Document) DocumentCategory() string {
	return DocumentCategory(document.Type())
}

// IsActivity returns TRUE if this document represents an Activity
func (document Document) IsActivity() bool {
	return IsActivity(document.Type())
}

// NotActivity returns TRUE if this document does NOT represent an Activity
func (document Document) NotActivity() bool {
	return !document.IsActivity()
}

// IsActor returns TRUE if this document represents an Actor
func (document Document) IsActor() bool {
	return IsActor(document.Type())
}

// NotActor returns TRUE if this document does NOT represent an Actor
func (document Document) NotActor() bool {
	return !document.IsActor()
}

// IsCollection returns TRUE if this document represents a Collection or CollectionPage
func (document Document) IsCollection() bool {
	return IsCollection(document.Type())
}

// NotCollection returns TRUE if the document does NOT represent a Collection or CollectionPage
func (document Document) NotCollection() bool {
	return !document.IsCollection()
}

// IsObject returns TRUE if this document represents an Object type (Article, Note, etc)
func (document Document) IsObject() bool {
	return IsObject(document.Type())
}

// NotObject returns TRUE if this document does NOT represent an Object type (Article, Note, etc)
func (document Document) NotObject() bool {
	return !document.IsObject()
}

// UnwrapActivity returns the object inside an activity (create, update, announce, etc), looking
// at most two activities deep. Any other document is returned as it is.
func (document Document) UnwrapActivity() Document {

	// If this document is actually an "Activity" type, then dig deeper
	// into its "object" property to find the actual object
	if document.IsActivity() {

		object := document.Object()

		// If the inner object is also an activity, it's OK to go one step deeper.
		// This accommodates servers like Lemmy, which send Announce > Create > Page
		if object.IsActivity() {

			// RULE: Never recurse. A remote server can send activities that contain
			// themselves, and an unbounded walk would overflow the stack.
			return object.Object()
		}

		// Order's up!
		return object
	}

	// Here 'ya go.
	return document
}

/******************************************
 * Image/Icon Metadata
 ******************************************/

// HasIcon returns TRUE if this document has a valid Icon property
func (document Document) HasIcon() bool {
	return document.Icon().NotNil()
}

// HasImage returns TRUE if this document has a valid Image property
func (document Document) HasImage() bool {
	return document.Image().NotNil()
}

// AltText returns this document's description as plain text, read as Image.AltText reads it.
// It reads only the value in hand, so a document written as a bare URL is never loaded.
func (document Document) AltText() string {
	return NewImage(document).AltText()
}

// HasDimensions returns TRUE if this document has non-zero values for both "width" and "height"
func (document Document) HasDimensions() bool {
	return document.Width() > 0 && document.Height() > 0
}

// FirstImageAttachment scans all attachments and returns the first
// one with a media type that begins with "image/"
func (document Document) FirstImageAttachment() Image {

	for index, attachment := range document.Attachment().RangeWithIndex() {

		// RULE: The attachments come from another server, so only the first few are examined
		if index >= maxImageAttachments {
			break
		}

		// RULE: An attachment written as a bare URL is skipped, because reading it would load it
		if !attachment.IsMap() {
			continue
		}

		mediaType, _, _ := mime.ParseMediaType(attachment.MediaType()) // nolint:scopeguard c'mon man. scoping this below will make the one line WAAAAY too long

		if strings.HasPrefix(mediaType, "image/") {
			return NewImage(attachment.Head())
		}
	}

	return NewImage("")
}

// AspectRatio inspects a Document's "width" and "height" properties
// and (if they are non-zero) returns a computed aspect ratio
func (document Document) AspectRatio() string {

	width := document.Width()
	height := document.Height()

	if width == 0 || height == 0 {
		return "auto"
	}

	ratio := float64(width) / float64(height)
	return strconv.FormatFloat(ratio, 'f', -1, 64)
}

/******************************************
 * Content Metadata
 ******************************************/

// HasContent returns TRUE if this document has a valid Content property
func (document Document) HasContent() bool {
	return document.Content() != ""
}

// HasSummary returns TRUE if this document has a valid Summary property
func (document Document) HasSummary() bool {
	return document.Summary() != ""
}

// SummaryWithTagLinks returns the document's summary as HTML, with each "tag" that it mentions
// made into a link. The summary's own text is escaped, and only web addresses are linked.
func (document Document) SummaryWithTagLinks() string {

	summary := document.Summary()

	if summary == "" {
		return ""
	}

	tags := newTagNode(document.tagLinks())

	// Walk the summary once. Text that has been written is never searched again, so a tag
	// cannot match inside a link, and every step moves forward.
	var result strings.Builder
	textStart := 0

	for position := 0; position < len(summary); {

		link, matchLength := tags.longestMatch(summary, position)

		// No tag begins here, so step over one character
		if matchLength == 0 {
			_, size := utf8.DecodeRuneInString(summary[position:])
			position += size
			continue
		}

		// RULE: The summary is plain text and the result is HTML, so the text is escaped
		result.WriteString(html.EscapeString(summary[textStart:position]))
		result.WriteString(link.anchor)

		position += matchLength
		textStart = position
	}

	result.WriteString(html.EscapeString(summary[textStart:]))

	return result.String()
}

// tagLink is one tag that SummaryWithTagLinks looks for, with the link that replaces it
type tagLink struct {
	name   string // The tag's name, as it is searched for in the summary
	anchor string // The finished HTML link, already escaped
}

// tagNode is one character of a tag's name, in the tree of names that SummaryWithTagLinks searches
type tagNode struct {
	children map[rune]*tagNode // The characters that follow this one, each in its folded case
	link     tagLink           // The tag whose name ends here, if one does
}

// tagLinks returns a link for each of the document's first maxLinkedTags tags that is an
// object with a name and a web address
func (document Document) tagLinks() []tagLink {

	result := make([]tagLink, 0)

	for index, tag := range document.Tag().RangeWithIndex() {

		// RULE: The tags come from another server, so only the first few are examined
		if index >= maxLinkedTags {
			break
		}

		// RULE: A tag written as a bare URL is skipped, because reading it would load it
		if !tag.IsMap() {
			continue
		}

		name := tag.Name()

		// RULE: A name is searched for at every word of the summary, so a long one is skipped
		if (name == "") || (len(name) > maxTagNameLength) {
			continue
		}

		href := tag.Href()

		if !isWebAddress(href) {
			continue
		}

		result = append(result, tagLink{
			name:   name,
			anchor: `<a href="` + html.EscapeString(href) + `" target="_blank">` + html.EscapeString(name) + `</a>`,
		})
	}

	return result
}

// isWebAddress returns TRUE if a value is an absolute http or https URL with a host
func isWebAddress(value string) bool {

	parsed, err := url.Parse(value)

	if err != nil {
		return false
	}

	// RULE: Any other scheme, such as `javascript:`, must never become a link
	if (parsed.Scheme != "http") && (parsed.Scheme != "https") {
		return false
	}

	return parsed.Host != ""
}

// newTagNode returns the root of a tree that holds the name of every link, one character to a
// node. When two links have the same name, the first is kept.
func newTagNode(links []tagLink) *tagNode {

	root := &tagNode{}

	for _, link := range links {

		node := root

		for _, character := range link.name {

			character = foldRune(character)
			child := node.children[character]

			if child == nil {
				child = &tagNode{}

				if node.children == nil {
					node.children = make(map[rune]*tagNode)
				}

				node.children[character] = child
			}

			node = child
		}

		if node.link.name == "" {
			node.link = link
		}
	}

	return root
}

// longestMatch returns the link whose name stands alone at this position in the text, in any
// letter case, and the number of bytes it matched. It returns zero for no match.
func (root *tagNode) longestMatch(text string, start int) (tagLink, int) {

	var result tagLink
	longest := 0

	// RULE: A tag never begins inside a word
	if !isTagStart(text, start) {
		return result, 0
	}

	// Follow the text down the tree, one character at a time. A step costs the same however
	// many tags there are, and no walk is longer than the longest name.
	node := root

	for position := start; position < len(text); {

		character, size := utf8.DecodeRuneInString(text[position:])
		node = node.children[foldRune(character)]

		if node == nil {
			break
		}

		// Two cases of a letter can take a different number of bytes, so the length is
		// counted in the text and never taken from the name.
		position += size

		// RULE: A name matches only where a tag would end, so "#go" is not found in "#golang"
		if (node.link.name != "") && isTagEnd(text, position) {
			result = node.link
			longest = position - start
		}
	}

	return result, longest
}

// foldRune returns the one character that stands for every case of a letter, so that two
// cases of the same letter fold to the same value
func foldRune(character rune) rune {

	result := character

	// SimpleFold steps through every case of a letter and then returns to the start
	for folded := unicode.SimpleFold(character); folded != character; folded = unicode.SimpleFold(folded) {
		result = min(result, folded)
	}

	return result
}

// isTagStart returns TRUE if a tag may begin at this position in the text: at the start of the
// text, or after a character that is not a letter, a digit, or an underscore
func isTagStart(text string, position int) bool {

	if position == 0 {
		return true
	}

	previous, _ := utf8.DecodeLastRuneInString(text[:position])

	if previous == '_' {
		return false
	}

	if unicode.IsLetter(previous) {
		return false
	}

	return !unicode.IsDigit(previous)
}

// isTagEnd returns TRUE if a tag may end at this position in the text: at the end of the text,
// before a hard terminator, or before a soft terminator that ends its word
func isTagEnd(text string, position int) bool {

	if position >= len(text) {
		return true
	}

	next, size := utf8.DecodeRuneInString(text[position:])

	if strings.ContainsRune(tagHardTerminators, next) {
		return true
	}

	if !strings.ContainsRune(tagSoftTerminators, next) {
		return false
	}

	// A soft terminator, such as a period, ends a tag only when it is the last character of the word
	position += size

	if position >= len(text) {
		return true
	}

	following, _ := utf8.DecodeRuneInString(text[position:])

	return strings.ContainsRune(tagWhitespace, following)
}

/******************************************
 * Conversations
 ******************************************/

// ContextOrConversation returns the unescaped ID of the document's context, or its conversation
// when it names no context. It reads only an object in hand, and loads nothing.
func (document Document) ContextOrConversation() string {

	// RULE: A bare URL is not loaded to find its context
	if !document.IsMap() {
		return ""
	}

	if context := document.Get(vocab.PropertyContext).ID(); context != "" {
		return context
	}

	// RULE: A conversation is a string, and need not be a URL
	if conversation := document.Get(vocab.PropertyConversation); conversation.IsString() {
		return conversation.UnsafeString()
	}

	return ""
}

/******************************************
 * Delivery Metadata
 ******************************************/

// IsPublic returns TRUE if this document is addressed to the "Public" namespace
// https://www.w3.org/TR/activitypub/#public-addressing
func (document Document) IsPublic() bool {

	public := []string{
		vocab.NamespaceActivityStreamsPublic,
		vocab.NamespaceASPublic,
		vocab.NamespacePublic,
	}

	return document.Recipients().ContainsAny(public...)
}

// NotPublic returns TRUE if this document is NOT addressed to the "Public" namespace
// https://www.w3.org/TR/activitypub/#public-addressing
func (document Document) NotPublic() bool {
	return !document.IsPublic()
}

// Recipients returns the ID of every recipient that an activity names in its to, cc, bto and
// bcc properties, in that order
func (document Document) Recipients() sliceof.String {

	result := make(sliceof.String, 0)

	for _, property := range []string{vocab.PropertyTo, vocab.PropertyCC, vocab.PropertyBTo, vocab.PropertyBCC} {
		result = append(result, document.Get(property).IDs()...)
	}

	return result
}

// PreferredInbox returns an actor's Shared Inbox (if available)
// otherwise the actor's regular Inbox
func (document Document) PreferredInbox() string {

	// RULE: Endpoints written as a URL are not loaded to find a shared inbox
	if endpoints := document.Endpoints(); endpoints.IsMap() {
		if sharedInbox := endpoints.SharedInbox(); sharedInbox != "" {
			return sharedInbox
		}
	}

	// An inbox is an address, so it is read by its id and never as text
	return document.Inbox().ID()
}
