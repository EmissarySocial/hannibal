package streams

import (
	"testing"

	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNewOrderedCollection confirms the constructor sets the ID, type, default
// context, and an empty (non-nil) OrderedItems slice.
func TestNewOrderedCollection(t *testing.T) {

	collection := NewOrderedCollection("https://example.com/outbox")

	assert.Equal(t, "https://example.com/outbox", collection.ID)
	assert.Equal(t, vocab.CoreTypeOrderedCollection, collection.Type)
	assert.Equal(t, DefaultContext(), collection.Context)
	assert.NotNil(t, collection.OrderedItems)
	assert.Len(t, collection.OrderedItems, 0)
}

// TestNewOrderedCollectionPage confirms the constructor sets the ID, type,
// parent, and default context.
func TestNewOrderedCollectionPage(t *testing.T) {

	page := NewOrderedCollectionPage("https://example.com/outbox?page=1", "https://example.com/outbox")

	assert.Equal(t, "https://example.com/outbox?page=1", page.ID)
	assert.Equal(t, vocab.CoreTypeOrderedCollectionPage, page.Type)
	assert.Equal(t, "https://example.com/outbox", page.PartOf)
	assert.Equal(t, DefaultContext(), page.Context)
	assert.NotNil(t, page.OrderedItems)
}

// TestUnmarshalMap_NilPointer confirms that decoding into a nil collection of any kind returns an error
func TestUnmarshalMap_NilPointer(t *testing.T) {

	check := func(name string, documentType string, unmarshalMap func(map[string]any) error, unmarshalJSON func([]byte) error) {
		t.Run(name, func(t *testing.T) {

			err := unmarshalMap(map[string]any{vocab.PropertyType: documentType})
			require.Error(t, err)
			require.True(t, derp.IsInternal(err))

			err = unmarshalJSON([]byte(`{"type":"` + documentType + `"}`))
			require.Error(t, err)
			require.True(t, derp.IsInternal(err))
		})
	}

	var collection *Collection
	var collectionPage *CollectionPage
	var orderedCollection *OrderedCollection
	var orderedCollectionPage *OrderedCollectionPage

	check("Collection", vocab.CoreTypeCollection,
		func(data map[string]any) error { return collection.UnmarshalMap(data) }, collection.UnmarshalJSON)

	check("CollectionPage", vocab.CoreTypeCollectionPage,
		func(data map[string]any) error { return collectionPage.UnmarshalMap(data) }, collectionPage.UnmarshalJSON)

	check("OrderedCollection", vocab.CoreTypeOrderedCollection,
		func(data map[string]any) error { return orderedCollection.UnmarshalMap(data) }, orderedCollection.UnmarshalJSON)

	check("OrderedCollectionPage", vocab.CoreTypeOrderedCollectionPage,
		func(data map[string]any) error { return orderedCollectionPage.UnmarshalMap(data) }, orderedCollectionPage.UnmarshalJSON)
}
