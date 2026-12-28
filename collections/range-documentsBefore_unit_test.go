package collections

import (
	"iter"
	"strconv"
	"testing"
	"time"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/stretchr/testify/assert"
)

// docWithPublished builds a streams.Document carrying a "published" timestamp.
func docWithPublished(id string, published time.Time) streams.Document {
	return streams.NewDocument(map[string]any{
		vocab.PropertyID:        id,
		vocab.PropertyPublished: published.UTC().Format(time.RFC3339),
	})
}

// sliceIterator yields the given documents as an iter.Seq.
func sliceIterator(documents ...streams.Document) iter.Seq[streams.Document] {
	return func(yield func(streams.Document) bool) {
		for _, document := range documents {
			if !yield(document) {
				return
			}
		}
	}
}

// collectIDs drains an iterator into a slice of IDs.
func collectIDs(iterator iter.Seq[streams.Document]) []string {
	result := make([]string, 0)
	for document := range iterator {
		result = append(result, document.ID())
	}
	return result
}

// TestRangeDocumentsBefore confirms only documents published on or before the
// limit are yielded; later documents are filtered out.
func TestRangeDocumentsBefore(t *testing.T) {

	base := time.Date(2024, time.January, 15, 12, 0, 0, 0, time.UTC)
	limit := base.Unix()

	before := docWithPublished("https://example.com/before", base.Add(-24*time.Hour))
	exactlyAt := docWithPublished("https://example.com/at", base)
	after := docWithPublished("https://example.com/after", base.Add(24*time.Hour))

	input := sliceIterator(before, exactlyAt, after)
	got := collectIDs(RangeDocumentsBefore(input, limit))

	// "before" and "at" (not strictly after) pass; "after" is filtered.
	assert.Contains(t, got, "https://example.com/before")
	assert.Contains(t, got, "https://example.com/at")
	assert.NotContains(t, got, "https://example.com/after")
}

// TestRangeDocumentsBefore_ZeroLimit confirms a zero limit means "no limit" --
// every document is yielded, even far-future ones.
func TestRangeDocumentsBefore_ZeroLimit(t *testing.T) {

	past := docWithPublished("https://example.com/past", time.Now().Add(-48*time.Hour))
	future := docWithPublished("https://example.com/future", time.Now().Add(48*time.Hour))

	got := collectIDs(RangeDocumentsBefore(sliceIterator(past, future), 0))

	assert.Equal(t, []string{"https://example.com/past", "https://example.com/future"}, got)
}

// TestRangeDocumentsBefore_EarlyStop confirms the iterator honors an early break
// from the consumer.
func TestRangeDocumentsBefore_EarlyStop(t *testing.T) {

	old := time.Now().Add(-100 * time.Hour)
	a := docWithPublished("https://example.com/a", old)
	b := docWithPublished("https://example.com/b", old)
	c := docWithPublished("https://example.com/c", old)

	var collected []string
	for document := range RangeDocumentsBefore(sliceIterator(a, b, c), 0) {
		collected = append(collected, document.ID())
		if document.ID() == "https://example.com/b" {
			break
		}
	}

	assert.Equal(t, []string{"https://example.com/a", "https://example.com/b"}, collected)
}

// TestRangeDocumentsBefore_Empty confirms an empty input yields nothing.
func TestRangeDocumentsBefore_Empty(t *testing.T) {
	got := collectIDs(RangeDocumentsBefore(sliceIterator(), 0))
	assert.Empty(t, got)
}

// TestRangeDocumentsBefore_IsNotACount confirms that the second argument is read as a Unix
// timestamp: a small number is a moment in 1970, and yields no document published since
func TestRangeDocumentsBefore_IsNotACount(t *testing.T) {

	published := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	documents := make([]streams.Document, 0, 30)

	for index := range 30 {
		documents = append(documents, docWithPublished("https://example.com/"+strconv.Itoa(index), published))
	}

	assert.Empty(t, collectIDs(RangeDocumentsBefore(sliceIterator(documents...), 10)))
	assert.Len(t, collectIDs(RangeDocumentsBefore(sliceIterator(documents...), published.Unix())), 30)
}

// TestRangeDocumentsBefore_KeepsReading confirms that the filter does not stop at the first
// later document, so an older one behind it is still yielded
func TestRangeDocumentsBefore_KeepsReading(t *testing.T) {

	base := time.Date(2024, time.January, 15, 12, 0, 0, 0, time.UTC)

	input := sliceIterator(
		docWithPublished("https://example.com/later", base.Add(time.Hour)),
		docWithPublished("https://example.com/earlier", base.Add(-time.Hour)),
		docWithPublished("https://example.com/latest", base.Add(2*time.Hour)),
		docWithPublished("https://example.com/earliest", base.Add(-2*time.Hour)),
	)

	got := collectIDs(RangeDocumentsBefore(input, base.Unix()))
	assert.Equal(t, []string{"https://example.com/earlier", "https://example.com/earliest"}, got)
}

// TestRangeDocumentsBefore_SkipsUndated confirms that, with a limit, a document with no
// published date is skipped, and so is a bare URL that does not load
func TestRangeDocumentsBefore_SkipsUndated(t *testing.T) {

	base := time.Date(2024, time.January, 15, 12, 0, 0, 0, time.UTC)

	undated := streams.NewDocument(map[string]any{vocab.PropertyID: "https://example.com/undated"})
	unparsed := streams.NewDocument(map[string]any{vocab.PropertyID: "https://example.com/unparsed", vocab.PropertyPublished: "yesterday"})
	unloaded := streams.NewDocument("https://example.com/missing", streams.WithClient(mapClient{documents: map[string]map[string]any{}}))
	dated := docWithPublished("https://example.com/dated", base.Add(-time.Hour))

	got := collectIDs(RangeDocumentsBefore(sliceIterator(undated, unparsed, unloaded, dated), base.Unix()))
	assert.Equal(t, []string{"https://example.com/dated"}, got)

	// Without a limit, every document is yielded
	got = collectIDs(RangeDocumentsBefore(sliceIterator(undated, unparsed, dated), 0))
	assert.Equal(t, []string{"https://example.com/undated", "https://example.com/unparsed", "https://example.com/dated"}, got)
}

// TestRangeDocumentsBefore_NilIterator confirms that a nil iterator is read as an empty one
func TestRangeDocumentsBefore_NilIterator(t *testing.T) {
	assert.Empty(t, collectIDs(RangeDocumentsBefore(nil, 0)))
	assert.Empty(t, collectIDs(RangeDocumentsBefore(nil, time.Now().Unix())))
}
