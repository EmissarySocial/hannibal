package streams

import (
	"strconv"
	"testing"

	"github.com/benpate/derp"
	"github.com/benpate/rosetta/mapof"
	"github.com/stretchr/testify/require"
)

// testClient is an in-memory Client that serves documents from a fixed map
// nolint:unused
type testClient struct {
	data mapof.Any
}

// SetRootClient is a NOOP for this stub
// nolint:unused
func (client testClient) SetRootClient(_ Client) {}

// Load returns the document stored under this URI, or an error when there is none
// nolint:unused
func (client testClient) Load(uri string, _ ...any) (Document, error) {

	if value, ok := client.data[uri]; ok {
		return NewDocument(value, WithClient(client)), nil
	}

	return NilDocument(), derp.Internal("hannibal.streams.testClient.Load", "Unknown URI", uri)
}

// Save is a NOOP for this stub
func (client testClient) Save(_ Document) error {
	return nil
}

// Delete is a NOOP for this stub
func (client testClient) Delete(_ string) error {
	return nil
}

// TestTestClient confirms the testClient stub's Save and Delete succeed
func TestTestClient(t *testing.T) {

	// this is just a hack to make the "unused" linting messages go away
	client := testClient{}

	document := NewDocument(nil, WithClient(client))

	require.Nil(t, client.Save(document))
	require.Nil(t, client.Delete(document.ID()))
}

// countingClient answers every URL with a Note, and counts the loads it is asked for
type countingClient struct {
	loads int
}

// SetRootClient is a NOOP for this stub
func (client *countingClient) SetRootClient(_ Client) {}

// Load counts the request, then returns a Note that has this URL as its id
func (client *countingClient) Load(url string, _ ...any) (Document, error) {
	client.loads++
	return NewDocument(map[string]any{"id": url, "type": "Note"}, WithClient(client)), nil
}

// Save is a NOOP for this stub
func (client *countingClient) Save(_ Document) error {
	return nil
}

// Delete is a NOOP for this stub
func (client *countingClient) Delete(_ string) error {
	return nil
}

// bareURLs returns a list of distinct URLs that a Document would load if it read through them
func bareURLs(count int) []any {

	result := make([]any, count)

	for index := range result {
		result[index] = "https://example.com/item/" + strconv.Itoa(index)
	}

	return result
}

// TestCountingClient confirms that the stub counts each load, and that its Save and Delete succeed
func TestCountingClient(t *testing.T) {

	client := &countingClient{}
	client.SetRootClient(client)

	document, err := client.Load("https://example.com/1")

	require.NoError(t, err)
	require.Equal(t, "https://example.com/1", document.ID())
	require.Equal(t, 1, client.loads)
	require.NoError(t, client.Save(document))
	require.NoError(t, client.Delete(document.ID()))
}
