package streams

import (
	"testing"

	"github.com/EmissarySocial/hannibal/vocab"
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

// TestImage_HasDimensions confirms that a missing or zero dimension is not a dimension, and that
// an image needs both
func TestImage_HasDimensions(t *testing.T) {

	check := func(name string, value map[string]any, hasWidth bool, hasHeight bool) {
		t.Run(name, func(t *testing.T) {
			image := NewImage(value)
			assert.Equal(t, hasWidth, image.HasWidth())
			assert.Equal(t, hasHeight, image.HasHeight())
			assert.Equal(t, hasWidth && hasHeight, image.HasDimensions())
			assert.Equal(t, hasWidth && hasHeight, NewDocument(value).HasDimensions())
		})
	}

	check("both", map[string]any{vocab.PropertyWidth: 640, vocab.PropertyHeight: 480}, true, true)
	check("smallest", map[string]any{vocab.PropertyWidth: 1, vocab.PropertyHeight: 1}, true, true)
	check("width only", map[string]any{vocab.PropertyWidth: 640}, true, false)
	check("height only", map[string]any{vocab.PropertyHeight: 480}, false, true)
	check("zero width", map[string]any{vocab.PropertyWidth: 0, vocab.PropertyHeight: 480}, false, true)
	check("zero height", map[string]any{vocab.PropertyWidth: 640, vocab.PropertyHeight: 0}, true, false)
	check("neither", map[string]any{}, false, false)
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

// TestImage_AltText confirms that AltText reads the Name first, then the Summary, as plain text
func TestImage_AltText(t *testing.T) {

	tests := []struct {
		name     string
		value    any
		expected string
	}{
		{"name only, as Mastodon sends it", map[string]any{vocab.PropertyName: "A cat on a chair"}, "A cat on a chair"},
		{"summary only", map[string]any{vocab.PropertySummary: "A dog"}, "A dog"},
		{"name outranks summary", map[string]any{vocab.PropertyName: "Name", vocab.PropertySummary: "Summary"}, "Name"},
		{"empty name falls back", map[string]any{vocab.PropertyName: "", vocab.PropertySummary: "Summary"}, "Summary"},
		{"markup is removed", map[string]any{vocab.PropertyName: `<script>alert(1)</script><b>Bold</b> &amp; plain`}, "Bold & plain"},
		{"first item of a list", []any{map[string]any{vocab.PropertyName: "First"}, map[string]any{vocab.PropertyName: "Second"}}, "First"},
		{"bare URL has none", "https://example.com/pic.png", ""},
		{"nil has none", nil, ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.expected, NewImage(test.value).AltText())
		})
	}
}
