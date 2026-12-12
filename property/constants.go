package property

// maxDepth is the deepest list-inside-a-list that a Slice reads or writes through. It matches
// encoding/json's own nesting limit, so only a list that contains itself ever reaches it.
const maxDepth = 10_000
