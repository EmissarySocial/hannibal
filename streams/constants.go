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
