package streams

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestDocument_SetHTTPHeader confirms that SetHTTPHeader replaces the Document's header
func TestDocument_SetHTTPHeader(t *testing.T) {

	document := NilDocument()
	header := http.Header{"Content-Type": []string{"application/activity+json"}}

	document.SetHTTPHeader(header)
	require.Equal(t, header, document.HTTPHeader())
}

// TestDocument_SetHTTPHeader_NilPointer confirms that SetHTTPHeader on a nil Document does nothing
func TestDocument_SetHTTPHeader_NilPointer(t *testing.T) {

	var document *Document

	require.NotPanics(t, func() { document.SetHTTPHeader(http.Header{}) })
}
