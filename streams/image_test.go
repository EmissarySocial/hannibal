package streams

import (
	"testing"

	"github.com/benpate/hannibal/vocab"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestImage_FromMap exercises every accessor against a fully-populated map value.
func TestImage_FromMap(t *testing.T) {

	image := NewImage(map[string]any{
		vocab.PropertyHref:      "https://example.com/pic.png",
		vocab.PropertySummary:   "A picture",
		vocab.PropertyMediaType: "image/png",
		vocab.PropertyWidth:     640,
		vocab.PropertyHeight:    480,
	})

	assert.Equal(t, "https://example.com/pic.png", image.URL())
	assert.Equal(t, "https://example.com/pic.png", image.Href())
	assert.Equal(t, "A picture", image.Summary())
	assert.Equal(t, "image/png", image.MediaType())
	assert.Equal(t, 640, image.Width())
	assert.Equal(t, 480, image.Height())
	assert.True(t, image.HasWidth())
	assert.True(t, image.HasHeight())
	assert.True(t, image.HasDimensions())
	assert.True(t, image.NotNil())
	assert.InDelta(t, 640.0/480.0, image.AspectRatio(), 0.0001)
}

// TestImage_HrefFallsBackToURL confirms Href reads the "url" property when "href"
// is absent.
func TestImage_HrefFallsBackToURL(t *testing.T) {

	image := NewImage(map[string]any{vocab.PropertyURL: "https://example.com/pic.png"})
	assert.Equal(t, "https://example.com/pic.png", image.Href())
}

// TestImage_FromString confirms a bare string value is treated as the URL.
func TestImage_FromString(t *testing.T) {

	image := NewImage("https://example.com/pic.png")
	assert.Equal(t, "https://example.com/pic.png", image.URL())
	assert.Equal(t, "", image.MediaType())
	assert.Equal(t, 0, image.Width())
}

// TestImage_FromSlice confirms a slice value resolves through its first element.
func TestImage_FromSlice(t *testing.T) {

	image := NewImage([]any{
		map[string]any{
			vocab.PropertyHref:      "https://example.com/first.png",
			vocab.PropertyMediaType: "image/jpeg",
			vocab.PropertySummary:   "First",
			vocab.PropertyWidth:     100,
			vocab.PropertyHeight:    200,
		},
	})

	assert.Equal(t, "https://example.com/first.png", image.URL())
	assert.Equal(t, "image/jpeg", image.MediaType())
	assert.Equal(t, "First", image.Summary())
	assert.Equal(t, 100, image.Width())
	assert.Equal(t, 200, image.Height())
}

// TestImage_Nil confirms nil/empty values produce an empty image with zero values.
func TestImage_Nil(t *testing.T) {

	image := NewImage(nil)
	assert.True(t, image.IsNil())
	assert.False(t, image.NotNil())
	assert.False(t, image.HasDimensions())
	assert.Equal(t, float64(0), image.AspectRatio())

	// An empty slice has no first element, so every accessor returns its zero value.
	empty := NewImage([]any{})
	assert.Equal(t, "", empty.URL())
	assert.Equal(t, "", empty.Summary())
	assert.Equal(t, 0, empty.Width())
}

// BenchmarkImage_Accessors reads every accessor of an Image written as a list of one object.
func BenchmarkImage_Accessors(b *testing.B) {

	value := []any{map[string]any{
		vocab.PropertyHref:      "https://example.com/pic.png",
		vocab.PropertySummary:   "A picture",
		vocab.PropertyMediaType: "image/png",
		vocab.PropertyWidth:     640,
		vocab.PropertyHeight:    480,
	}}

	for image := NewImage(value); b.Loop(); {
		benchmarkSink = image.Href()
		benchmarkSink = image.Summary()
		benchmarkSink = image.MediaType()
		benchmarkImageSink = image.Width() + image.Height()
	}
}

// benchmarkImageSink keeps the Image dimensions alive, so the compiler cannot remove the work.
var benchmarkImageSink int

// BenchmarkDocument_GetFromList reads a property of a Document whose value is a list of one object.
func BenchmarkDocument_GetFromList(b *testing.B) {
	for document := NewDocument([]any{benchmarkCreateNote()}); b.Loop(); {
		benchmarkSink = document.Get(vocab.PropertyType).String()
	}
}

// TestImage_SelfContainingList confirms that an Image whose list holds itself reads as empty
func TestImage_SelfContainingList(t *testing.T) {

	list := make([]any, 1)
	list[0] = list
	image := NewImage(list)

	require.Equal(t, "", image.Href())
	require.Equal(t, "", image.Summary())
	require.Equal(t, "", image.MediaType())
	require.Equal(t, 0, image.Height())
	require.Equal(t, 0, image.Width())
}

// TestNewImage_RogueValue confirms that a property.Value whose Raw returns itself makes an empty Image
func TestNewImage_RogueValue(t *testing.T) {
	require.Equal(t, "", NewImage(rogueValue{}).Href())
	require.Equal(t, "", NewImage(NewDocument(rogueValue{})).Href())
}

// TestImage_DeeplyNestedList confirms that an Image nested many lists deep still reads
func TestImage_DeeplyNestedList(t *testing.T) {

	var value any = map[string]any{vocab.PropertyHref: "https://example.com/pic.png", vocab.PropertyWidth: 640}

	for range 1000 {
		value = []any{value}
	}

	image := NewImage(value)
	require.Equal(t, "https://example.com/pic.png", image.Href())
	require.Equal(t, 640, image.Width())
}

// TestNewImage_TypedNilValue confirms that a nil pointer to a property.Value makes an empty
// Image, and none of its methods is called
func TestNewImage_TypedNilValue(t *testing.T) {

	var value *pointerValue

	require.NotPanics(t, func() { NewImage(value) })
	require.True(t, NewImage(value).IsNil())
}
