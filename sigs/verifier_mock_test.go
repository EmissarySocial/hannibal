package sigs

import (
	"net/http"
	"testing"

	"github.com/benpate/derp"
	"github.com/stretchr/testify/require"
)

// TestMockVerifier_Nil confirms that a nil MockVerifier returns an error, and never panics
func TestMockVerifier_Nil(t *testing.T) {

	var mock *MockVerifier

	_, err := mock.Verify(&http.Request{}, nil)
	require.Error(t, err)
	require.True(t, derp.IsInternal(err))
}
