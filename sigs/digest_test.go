package sigs

import (
	"bytes"
	"crypto"
	"net/http"
	"testing"

	"github.com/benpate/derp"
	"github.com/stretchr/testify/require"
)

// TestApplyDigest confirms ApplyDigest sets the expected SHA-256 Digest header for a known body
func TestApplyDigest(t *testing.T) {

	var body bytes.Buffer
	body.WriteString("This is my body. There are many like it, but this one is mine.")

	request, err := http.NewRequest("GET", "http://example.com/foo", &body)
	require.Nil(t, err)

	err = ApplyDigest(request, "SHA-256", DigestSHA256)
	require.Nil(t, err)
	require.Equal(t, "SHA-256=2dZxOmbiuR4yypVcyCfajB3YMhmSg+QNUlnUIrfllPM=", request.Header.Get("Digest"))
}

// TestVerifyDigest confirms VerifyDigest accepts a SHA-256 Digest written by ApplyDigest
func TestVerifyDigest(t *testing.T) {

	body := []byte("This is my body. There are many like it, but this one is mine.")

	request, err := http.NewRequest("GET", "http://example.com/foo", bytes.NewReader(body))
	require.Nil(t, err)

	err = ApplyDigest(request, "SHA-256", DigestSHA256)
	require.Nil(t, err)

	err = VerifyDigest(request, crypto.SHA256)
	require.Nil(t, err)
}

// TestVerifyDigest_PixelFed confirms VerifyDigest accepts the Digest of a captured Pixelfed delivery
func TestVerifyDigest_PixelFed(t *testing.T) {

	request := getTestPixelFedRequest()

	err := VerifyDigest(request, crypto.SHA256)
	require.Nil(t, err)
}

// TestApplyDigest_NilDigestFunc confirms that a missing DigestFunc is an error, and sets no header
func TestApplyDigest_NilDigestFunc(t *testing.T) {

	request, err := http.NewRequest(http.MethodPost, "https://example.com/inbox", bytes.NewReader([]byte(`{"type":"Note"}`)))
	require.NoError(t, err)

	err = ApplyDigest(request, "SHA-256", nil)
	require.Error(t, err)
	require.True(t, derp.IsInternal(err))
	require.Empty(t, request.Header.Get(FieldDigest))
}
