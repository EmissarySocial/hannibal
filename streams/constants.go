package streams

// MaxResponseSize is the largest ActivityStreams document, in bytes, that a client reads
const MaxResponseSize = 1 << 20 // Mastodon's own limit, so any document Mastodon can federate fits

// maxLinkedTags is the number of a document's tags that SummaryWithTagLinks examines
const maxLinkedTags = 64

// maxTagNameLength is the longest tag name, in bytes, that SummaryWithTagLinks searches for
const maxTagNameLength = 256

// maxImageAttachments is the number of a document's attachments that FirstImageAttachment examines
const maxImageAttachments = 64

// tagHardTerminators are the characters that always end a tag in a summary
const tagHardTerminators = " \t\n\r,!?;%()[]{}<>`\"'#@-&^~=*$"

// tagSoftTerminators are the characters that end a tag only when whitespace follows them
const tagSoftTerminators = ".:+/\\|"

// tagWhitespace are the characters that count as whitespace after a soft terminator
const tagWhitespace = " \t\n\r"

// maxDepth is the deepest nesting that a walk through a list, or a value that wraps another,
// follows. It matches encoding/json's own nesting limit, so only a value that contains itself reaches it.
const maxDepth = 10_000

// maxInteractionValues is the most values that one read of an interaction policy's approval list
// visits: one for each byte a client reads, which is more than any document it accepts can hold.
const maxInteractionValues = MaxResponseSize
