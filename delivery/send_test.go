package delivery

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/benpate/derp"
	"github.com/benpate/rosetta/mapof"
	"github.com/benpate/turbine/queue"
	"github.com/stretchr/testify/require"
)

/******************************************
 * The actor that was asked for
 ******************************************/

// TestSend_ActorClaimsAnotherOrigin verifies that an actor whose document claims an id and an
// inbox on another server gets nothing, and neither does that server
func TestSend_ActorClaimsAnotherOrigin(t *testing.T) {

	test := newSendTest(t)

	// The follower is loaded from one server, and its document names another in every property
	fake := "https://evil.example/users/follower"
	test.client.documents[fake] = map[string]any{
		"id":    test.server.URL + "/users/anyone",
		"type":  "Person",
		"inbox": test.server.URL + "/inbox",
	}

	result := test.pipeline.Send(test.args(fake))
	require.Equal(t, queue.ResultStatusFailure, result.Status, "the delivery is dropped, not retried")
	require.Zero(t, test.server.count(), "the signed POST must not reach the server that was named")
}

// TestSend_ActorIDOnAnotherOrigin verifies that an actor whose id is on another server gets
// nothing, even when its inbox is on the server it was loaded from
func TestSend_ActorIDOnAnotherOrigin(t *testing.T) {

	test := newSendTest(t)

	impostor, document := test.server.actor("impostor")
	document["id"] = "https://victim.example/users/anyone"
	test.client.documents[impostor] = document

	result := test.pipeline.Send(test.args(impostor))
	require.Equal(t, queue.ResultStatusFailure, result.Status)
	require.Zero(t, test.server.count())
}

// countingReporter counts the errors that derp.Report receives
type countingReporter struct {
	mutex sync.Mutex
	count int
}

// Report counts one error
func (reporter *countingReporter) Report(error) {
	reporter.mutex.Lock()
	defer reporter.mutex.Unlock()
	reporter.count++
}

// TestSend_RefusalIsReportedByTheQueue verifies that Send leaves the report of a refused
// actor to the queue, which reports every Failure once
func TestSend_RefusalIsReportedByTheQueue(t *testing.T) {

	original := derp.Reporters()
	t.Cleanup(func() { derp.SetReporters(original...) })

	reporter := &countingReporter{}
	derp.SetReporters(reporter)

	test := newSendTest(t)

	// One actor claims an id on another server, and one names an inbox on another server
	impostor, document := test.server.actor("impostor")
	document["id"] = "https://victim.example/users/anyone"
	test.client.documents[impostor] = document

	elsewhere, document := test.server.actor("elsewhere")
	document["inbox"] = "https://victim.example/inbox"
	test.client.documents[elsewhere] = document

	for _, recipientURL := range []string{impostor, elsewhere} {
		result := test.pipeline.Send(test.args(recipientURL))
		require.Equal(t, queue.ResultStatusFailure, result.Status, recipientURL)
	}

	require.Zero(t, reporter.count)
}

// TestSend_CollectionClaimedThroughAnotherOriginsID verifies that an actor cannot own a
// collection by claiming an id on the collection's server
func TestSend_CollectionClaimedThroughAnotherOriginsID(t *testing.T) {

	test := newSendTest(t)
	followers := test.alice + "/followers"

	// Mallory is loaded from her own server, and her document says that she is alice
	mallory := "https://evil.example/@mallory"
	test.client.documents[mallory] = map[string]any{
		"id":        test.alice,
		"type":      "Person",
		"inbox":     test.server.URL + "/@someone-else/inbox",
		"followers": followers,
	}

	body, err := json.Marshal(map[string]any{
		"id": testActor + "/4", "type": "Create", "actor": testActor,
		"to": []any{mallory},
		"cc": []any{followers},
	})
	require.NoError(t, err)

	result := test.pipeline.Send(mapof.Any{"actor": testActor, "recipient": followers, "body": string(body)})
	require.Equal(t, queue.ResultStatusFailure, result.Status)
	require.Zero(t, test.server.count())
}

/******************************************
 * One copy for an owner named beside their collection
 ******************************************/

// TestSend_OwnerNamedBesideTheirCollection verifies that an actor who is named directly, and
// again through their own followers collection, receives one copy
func TestSend_OwnerNamedBesideTheirCollection(t *testing.T) {

	for _, field := range []string{FieldTo, FieldCC} {

		t.Run(field, func(t *testing.T) {

			server := newInboxServer(t)
			bob, bobDocument := server.actor("bob")
			followers := bob + "/followers"

			client := &documentClient{
				documents: map[string]map[string]any{
					bob:       bobDocument,
					followers: {"id": followers, "type": "OrderedCollection"},
				},
				errors: map[string]error{},
			}

			taskQueue, recorder := newRecordingQueue()
			pipeline := New(taskQueue, client, testSigners, WithAllowPrivateIPs(true))

			activity := map[string]any{
				"id": testActor + "/5", "type": "Create", "actor": testActor,
				"object": map[string]any{"type": "Note"},
			}

			// Bob is named in one field, and his followers in the other
			activity[field] = []any{bob}
			activity[otherField(field)] = []any{followers}

			require.Equal(t, queue.ResultStatusSuccess, pipeline.FanOut(mapof.Any{"activity": activity}).Status)
			require.ElementsMatch(t, []string{bob, followers}, recorder.recipients())

			for _, task := range recorder.tasks {
				result := pipeline.Send(task.Arguments)
				require.Equal(t, queue.ResultStatusSuccess, result.Status, "%v", result.Error)
			}

			require.Equal(t, 1, server.count(), "bob receives one copy")
		})
	}
}

// otherField returns `cc` for `to`, and `to` for anything else
func otherField(field string) string {

	if field == FieldTo {
		return FieldCC
	}

	return FieldTo
}

// TestNamesDirectly verifies which actors an activity body names as its own recipients
func TestNamesDirectly(t *testing.T) {

	body := `{"to":[{"id":"https://example.com/@object"},"https://example.com/@to"],"cc":"https://example.com/@cc","object":{"to":"https://example.com/@nested"}}`

	require.True(t, namesDirectly(body, "https://example.com/@to"))
	require.True(t, namesDirectly(body, "https://example.com/@cc"))
	require.True(t, namesDirectly(body, "https://example.com/@object"))
	require.False(t, namesDirectly(body, "https://example.com/@nested"))
	require.False(t, namesDirectly(body, "https://example.com/@stranger"))
	require.False(t, namesDirectly(body, ""))
	require.False(t, namesDirectly("not json", "https://example.com/@to"))
}

/******************************************
 * Redirects
 ******************************************/

// TestSend_RedirectToAnotherOrigin verifies that an inbox cannot pass the signed body on to
// another server, and that the task is not retried
func TestSend_RedirectToAnotherOrigin(t *testing.T) {

	for _, status := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect, http.StatusFound} {

		t.Run(http.StatusText(status), func(t *testing.T) {

			test := newSendTest(t)
			victim := newInboxServer(t)

			redirector := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				http.Redirect(writer, request, victim.URL+"/inbox", status)
			}))
			t.Cleanup(redirector.Close)

			bob := redirector.URL + "/@bob"
			test.client.documents[bob] = map[string]any{"id": bob, "type": "Person", "inbox": bob + "/inbox"}

			result := test.pipeline.Send(test.args(bob))
			require.Equal(t, queue.ResultStatusFailure, result.Status, "%v", result.Error)
			require.Zero(t, victim.count(), "the request must not follow the redirect")
		})
	}
}

// TestSend_RedirectOnTheSameOrigin verifies that an inbox may still redirect to another path
// on its own server
func TestSend_RedirectOnTheSameOrigin(t *testing.T) {

	test := newSendTest(t)
	delivered := 0

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {

		if request.URL.Path == "/inbox/v2" {
			delivered++
			writer.WriteHeader(http.StatusAccepted)
			return
		}

		http.Redirect(writer, request, "/inbox/v2", http.StatusPermanentRedirect)
	}))
	t.Cleanup(server.Close)

	bob := server.URL + "/@bob"
	test.client.documents[bob] = map[string]any{"id": bob, "type": "Person", "inbox": bob + "/inbox"}

	result := test.pipeline.Send(test.args(bob))
	require.Equal(t, queue.ResultStatusSuccess, result.Status, "%v", result.Error)
	require.Equal(t, 1, delivered)
}

// TestRedirectHost verifies the host and port that a delivery to an inbox may be redirected to
func TestRedirectHost(t *testing.T) {
	require.Equal(t, "example.com:443", redirectHost("https://example.com/inbox"))
	require.Equal(t, "example.com:80", redirectHost("http://Example.COM/inbox"))
	require.Equal(t, "example.com:8443", redirectHost("https://example.com:8443/inbox"))
	require.Equal(t, "[::1]:443", redirectHost("https://[::1]/inbox"))
	require.Equal(t, "example.com:", redirectHost("ftp://example.com/inbox"), "no default port, so nothing matches")
	require.Equal(t, ":", redirectHost("not a url"))
	require.Equal(t, ":", redirectHost("://"))
}

/******************************************
 * Refusals and transport errors
 ******************************************/

// TestSend_PrivateAddressIsNotRetried verifies that a delivery refused by the guard against
// private addresses fails for good
func TestSend_PrivateAddressIsNotRetried(t *testing.T) {

	test := newSendTest(t, WithAllowPrivateIPs(false))

	result := test.pipeline.Send(test.args(test.alice))
	require.Equal(t, queue.ResultStatusFailure, result.Status, "%v", result.Error)
	require.Zero(t, test.server.count())
}

// TestSend_UnreachableHostIsRetried verifies that a delivery that reached no server is retried
func TestSend_UnreachableHostIsRetried(t *testing.T) {

	test := newSendTest(t)

	// Nothing listens on the server's port once it is closed
	test.server.Close()

	result := test.pipeline.Send(test.args(test.alice))
	require.Equal(t, queue.ResultStatusError, result.Status, "%v", result.Error)
}

/******************************************
 * Response size
 ******************************************/

// floodInbox returns a server that answers every request with the given status and then
// writes up to `size` bytes. It reports how many bytes it wrote before the client hung up.
func floodInbox(t *testing.T, status int, size int) (*httptest.Server, <-chan int) {

	t.Helper()

	written := make(chan int, 1)
	chunk := make([]byte, 64*1024)

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {

		writer.WriteHeader(status)
		total := 0

		for total < size {

			count, err := writer.Write(chunk)
			total += count

			if err != nil {
				break
			}
		}

		written <- total
	}))

	t.Cleanup(server.Close)
	return server, written
}

// TestSend_OversizedResponse verifies that a delivery reads no more of an inbox's answer than
// the cap, and that the status code still chooses the result
func TestSend_OversizedResponse(t *testing.T) {

	const floodSize = 64 * streams.MaxResponseSize

	for status, expected := range map[int]string{
		http.StatusAccepted:           queue.ResultStatusSuccess,
		http.StatusBadRequest:         queue.ResultStatusFailure,
		http.StatusServiceUnavailable: queue.ResultStatusError,
	} {

		t.Run(http.StatusText(status), func(t *testing.T) {

			test := newSendTest(t)
			server, written := floodInbox(t, status, floodSize)

			bob := server.URL + "/@bob"
			test.client.documents[bob] = map[string]any{"id": bob, "type": "Person", "inbox": bob + "/inbox"}

			result := test.pipeline.Send(test.args(bob))
			require.Equal(t, expected, result.Status, "%v", result.Error)
			require.Less(t, <-written, floodSize, "the delivery hung up before the whole answer was written")
		})
	}
}
