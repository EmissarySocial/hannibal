package sender

import (
	"iter"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/benpate/derp"
	"github.com/benpate/rosetta/mapof"
	"github.com/benpate/rosetta/ranges"
	"github.com/benpate/turbine/queue"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

/******************************************
 * Test Doubles
 ******************************************/

// askedLocator is a Locator that records every URL it is asked for. Each recipient URL has
// one inbox, and an empty URL names nobody.
type askedLocator struct {
	actors     []string
	recipients []string
}

// Actor returns an actor for any URL but the empty one
func (locator *askedLocator) Actor(url string) (Actor, error) {

	locator.actors = append(locator.actors, url)

	if url == "" {
		return nil, derp.NotFound("askedLocator.Actor", "No actor has an empty URL")
	}

	return NewActor(url, url+"#main-key", nil), nil
}

// Recipient returns the one inbox of a recipient URL
func (locator *askedLocator) Recipient(url string) (iter.Seq[string], error) {
	locator.recipients = append(locator.recipients, url)
	return ranges.Values(url + "/inbox"), nil
}

// inboxes returns the inbox of every recorded task, in the order published
func (r *taskRecorder) inboxes() []string {

	r.mu.Lock()
	defer r.mu.Unlock()

	result := make([]string, 0, len(r.tasks))

	for _, task := range r.tasks {
		result = append(result, task.Arguments.GetString("inbox"))
	}

	return result
}

// signatures returns the signature of every recorded task, in the order published
func (r *taskRecorder) signatures() []string {

	r.mu.Lock()
	defer r.mu.Unlock()

	result := make([]string, 0, len(r.tasks))

	for _, task := range r.tasks {
		result = append(result, task.Signature)
	}

	return result
}

// signatureStorage is a queue.Storage that keeps one task per signature, as the MongoDB
// storage does, and fails the save whose number is `failOn`
type signatureStorage struct {
	mutex  sync.Mutex
	saves  int
	failOn int
	tasks  []queue.Task
}

// GetTasks returns no tasks, because no worker runs in these tests
func (storage *signatureStorage) GetTasks() ([]queue.Task, error) {
	return nil, nil
}

// SaveTask keeps the task, unless another task already has its signature
func (storage *signatureStorage) SaveTask(task queue.Task) error {

	storage.mutex.Lock()
	defer storage.mutex.Unlock()

	storage.saves++

	if storage.saves == storage.failOn {
		return derp.Internal("signatureStorage.SaveTask", "The database did not answer")
	}

	for _, existing := range storage.tasks {
		if (task.Signature != "") && (existing.Signature == task.Signature) {
			return nil
		}
	}

	storage.tasks = append(storage.tasks, task)
	return nil
}

// DeleteTask implements queue.Storage
func (storage *signatureStorage) DeleteTask(string) error { return nil }

// DeleteTaskBySignature implements queue.Storage
func (storage *signatureStorage) DeleteTaskBySignature(string) error { return nil }

// LogFailure implements queue.Storage
func (storage *signatureStorage) LogFailure(queue.Task) error { return nil }

// inboxes returns the inbox of every stored task, in the order saved
func (storage *signatureStorage) inboxes() []string {

	storage.mutex.Lock()
	defer storage.mutex.Unlock()

	result := make([]string, 0, len(storage.tasks))

	for _, task := range storage.tasks {
		result = append(result, task.Arguments.GetString("inbox"))
	}

	return result
}

/******************************************
 * Shapes of `actor` and of a recipient
 ******************************************/

// TestSendToAllRecipients_Shapes verifies that the actor and each recipient are read by id,
// whether the activity writes them as a URL, an object, or a list
func TestSendToAllRecipients_Shapes(t *testing.T) {

	const me = "https://example.com/@me"
	const bob = "https://example.com/@bob"
	const carol = "https://example.com/@carol"

	run := func(t *testing.T, activity mapof.Any) (*askedLocator, *taskRecorder) {

		t.Helper()

		locator := &askedLocator{}
		taskQueue, recorder := newRecordingQueue()
		sender := New(locator, taskQueue)

		result := sender.SendToAllRecipients(activity)
		require.Equal(t, queue.ResultStatusSuccess, result.Status, "%v", result.Error)

		return locator, recorder
	}

	t.Run("an object beside a URL", func(t *testing.T) {

		locator, recorder := run(t, mapof.Any{"id": "a1", "actor": me, "to": []any{map[string]any{"id": bob}, carol}})

		require.Equal(t, []string{bob, carol}, locator.recipients, "no recipient is asked for by an empty URL")
		require.Equal(t, []string{bob + "/inbox", carol + "/inbox"}, recorder.inboxes())
	})

	t.Run("one object", func(t *testing.T) {

		locator, recorder := run(t, mapof.Any{"id": "a2", "actor": me, "cc": map[string]any{"id": bob}})

		require.Equal(t, []string{bob}, locator.recipients)
		require.Equal(t, []string{bob + "/inbox"}, recorder.inboxes())
	})

	t.Run("the actor as an object", func(t *testing.T) {

		locator, recorder := run(t, mapof.Any{"id": "a3", "actor": map[string]any{"id": me}, "to": []any{bob}})

		require.Equal(t, []string{me}, locator.actors)
		require.Equal(t, []string{bob + "/inbox"}, recorder.inboxes())
		require.Equal(t, me, recorder.tasks[0].Arguments.GetString("actor"))
	})

	t.Run("the actor as a list", func(t *testing.T) {

		locator, recorder := run(t, mapof.Any{"id": "a4", "actor": []any{me}, "bto": bob, "bcc": []any{carol}})

		require.Equal(t, []string{me}, locator.actors)
		require.Equal(t, []string{bob + "/inbox", carol + "/inbox"}, recorder.inboxes())
	})

	t.Run("a recipient with no id is skipped", func(t *testing.T) {

		locator, recorder := run(t, mapof.Any{"id": "a5", "actor": me, "to": []any{map[string]any{"type": "Person"}, "", bob}})

		require.Equal(t, []string{bob}, locator.recipients)
		require.Equal(t, []string{bob + "/inbox"}, recorder.inboxes())
	})
}

// TestActivityName_Shapes verifies that an error names an activity whose actor is an object
func TestActivityName_Shapes(t *testing.T) {

	const expected = "activityID: https://example.com/1, actorID: https://example.com/@me"

	require.Equal(t, expected, activityName(mapof.Any{"id": "https://example.com/1", "actor": "https://example.com/@me"}))
	require.Equal(t, expected, activityName(mapof.Any{"id": "https://example.com/1", "actor": map[string]any{"id": "https://example.com/@me"}}))
	require.Equal(t, expected, activityName(mapof.Any{"id": "https://example.com/1", "actor": []any{"https://example.com/@me"}}))
	require.Equal(t, "activityID: , actorID: ", activityName(mapof.Any{}))
}

/******************************************
 * A Sender with no queue
 ******************************************/

// TestSender_NilQueue_NeverReportsSuccess verifies that a Sender with no queue returns an
// error from every call, however many are made
func TestSender_NilQueue_NeverReportsSuccess(t *testing.T) {

	sender := New(testLocator{}, nil)
	activity := mapof.Any{"actor": "https://test.actor.social", "to": "https://test.actor.social/followers"}

	// The fallback queue held 32 tasks, and the 33rd call waited forever
	done := make(chan struct{})

	go func() {
		defer close(done)

		for range 40 {
			if err := sender.Send(activity); err == nil {
				t.Error("Send reported success with no queue to publish to")
				return
			}
		}
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Send blocked with no queue to publish to")
	}

	result := sender.SendToAllRecipients(activity)
	require.Equal(t, queue.ResultStatusError, result.Status)
	require.Equal(t, http.StatusInternalServerError, derp.ErrorCode(result.Error))
}

/******************************************
 * Signatures
 ******************************************/

// TestSendToAllRecipients_Signatures verifies that each send task is signed by its activity
// and its inbox, so that a second fan-out makes the same signatures
func TestSendToAllRecipients_Signatures(t *testing.T) {

	const activityID = "https://test.actor.social/activities/1"

	activity := mapof.Any{
		"id":    activityID,
		"actor": "https://test.actor.social",
		"to":    "https://test.actor.social/followers",
	}

	taskQueue, recorder := newRecordingQueue()
	sender := New(testLocator{}, taskQueue)

	require.Equal(t, queue.ResultStatusSuccess, sender.SendToAllRecipients(activity).Status)
	first := recorder.signatures()

	require.Equal(t, []string{
		activityID + " https://follower1.social/inbox",
		activityID + " https://follower2.social/inbox",
		activityID + " https://follower3.social/inbox",
	}, first)

	require.Equal(t, queue.ResultStatusSuccess, sender.SendToAllRecipients(activity).Status)
	require.Equal(t, first, recorder.signatures()[3:], "a retry makes the same signatures")
}

// TestSendToAllRecipients_Signatures_NoID verifies that an activity with no id is signed by a
// hash of the body that is sent
func TestSendToAllRecipients_Signatures_NoID(t *testing.T) {

	activity := mapof.Any{"actor": "https://test.actor.social", "to": "https://test.actor.social/"}

	taskQueue, recorder := newRecordingQueue()
	sender := New(testLocator{}, taskQueue)

	require.Equal(t, queue.ResultStatusSuccess, sender.SendToAllRecipients(activity).Status)
	require.Equal(t, queue.ResultStatusSuccess, sender.SendToAllRecipients(activity).Status)

	signatures := recorder.signatures()
	require.Len(t, signatures, 2)
	require.True(t, strings.HasPrefix(signatures[0], "sha256:"), signatures[0])
	require.True(t, strings.HasSuffix(signatures[0], " https://testactor.social/inbox"), signatures[0])
	require.Equal(t, signatures[0], signatures[1])

	// A different body is a different activity
	activity["content"] = "changed"
	require.Equal(t, queue.ResultStatusSuccess, sender.SendToAllRecipients(activity).Status)
	require.NotEqual(t, signatures[0], recorder.signatures()[2])
}

// TestSendToAllRecipients_RetryQueuesNoDuplicate verifies that a fan-out that fails part of
// the way through queues no second task, on its retry, for a recipient it already reached
func TestSendToAllRecipients_RetryQueuesNoDuplicate(t *testing.T) {

	activity := mapof.Any{
		"id":    "https://test.actor.social/activities/2",
		"actor": "https://test.actor.social",
		"to":    "https://test.actor.social/followers",
	}

	// The third recipient's task cannot be saved the first time
	storage := &signatureStorage{failOn: 3}
	sender := New(testLocator{}, queue.New(queue.WithStorage(storage)))

	require.Equal(t, queue.ResultStatusError, sender.SendToAllRecipients(activity).Status)
	require.Equal(t, []string{"https://follower1.social/inbox", "https://follower2.social/inbox"}, storage.inboxes())

	require.Equal(t, queue.ResultStatusSuccess, sender.SendToAllRecipients(activity).Status)
	require.Equal(t, []string{
		"https://follower1.social/inbox",
		"https://follower2.social/inbox",
		"https://follower3.social/inbox",
	}, storage.inboxes(), "the first two recipients have one task each")
}

/******************************************
 * Redirects, refusals, and response size
 ******************************************/

// TestSendToSingleRecipient_RedirectToAnotherOrigin verifies that an inbox cannot pass the
// signed body on to another server, and that the task is not retried
func TestSendToSingleRecipient_RedirectToAnotherOrigin(t *testing.T) {

	sender, actorID := newKeyedSender(t)
	victim, captured := captureInbox(t, sender)

	redirector := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, victim.URL+"/inbox", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirector.Close)

	result := sender.SendToSingleRecipient(mapof.Any{"actor": actorID, "inbox": redirector.URL + "/inbox", "body": `{"id":"x"}`})

	require.Equal(t, queue.ResultStatusFailure, result.Status, "%v", result.Error)
	require.Zero(t, captured.count, "the request must not follow the redirect")
}

// TestSendToSingleRecipient_RedirectOnTheSameOrigin verifies that an inbox may still redirect
// to another path on its own server
func TestSendToSingleRecipient_RedirectOnTheSameOrigin(t *testing.T) {

	sender, actorID := newKeyedSender(t)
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

	result := sender.SendToSingleRecipient(mapof.Any{"actor": actorID, "inbox": server.URL + "/inbox", "body": `{"id":"x"}`})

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

// TestSendToSingleRecipient_PrivateAddressIsNotRetried verifies that a delivery refused by the
// guard against private addresses fails for good
func TestSendToSingleRecipient_PrivateAddressIsNotRetried(t *testing.T) {

	allowed, actorID := newKeyedSender(t)
	server, captured := captureInbox(t, allowed)

	// The same actor, with the guard left on
	guarded := New(allowed.locator, allowed.queue)

	result := guarded.SendToSingleRecipient(mapof.Any{"actor": actorID, "inbox": server.URL + "/inbox", "body": `{"id":"x"}`})

	require.Equal(t, queue.ResultStatusFailure, result.Status, "%v", result.Error)
	require.Zero(t, captured.count)
}

// TestSendToSingleRecipient_UnreachableHostIsRetried verifies that a delivery that reached no
// server is retried
func TestSendToSingleRecipient_UnreachableHostIsRetried(t *testing.T) {

	sender, actorID := newKeyedSender(t)
	server, _ := captureInbox(t, sender)

	// Nothing listens on the server's port once it is closed
	server.Close()

	result := sender.SendToSingleRecipient(mapof.Any{"actor": actorID, "inbox": server.URL + "/inbox", "body": `{"id":"x"}`})
	require.Equal(t, queue.ResultStatusError, result.Status, "%v", result.Error)
}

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

// TestSendToSingleRecipient_OversizedResponse verifies that a delivery reads no more of an
// inbox's answer than the cap, and that the status code still chooses the result
func TestSendToSingleRecipient_OversizedResponse(t *testing.T) {

	const floodSize = 64 * streams.MaxResponseSize

	// The debug option would write a megabyte of each answer to the test log
	logLevel := zerolog.GlobalLevel()
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
	t.Cleanup(func() { zerolog.SetGlobalLevel(logLevel) })

	for status, expected := range map[int]string{
		http.StatusAccepted:           queue.ResultStatusSuccess,
		http.StatusBadRequest:         queue.ResultStatusFailure,
		http.StatusServiceUnavailable: queue.ResultStatusError,
	} {

		t.Run(http.StatusText(status), func(t *testing.T) {

			sender, actorID := newKeyedSender(t)
			server, written := floodInbox(t, status, floodSize)

			result := sender.SendToSingleRecipient(mapof.Any{"actor": actorID, "inbox": server.URL + "/inbox", "body": `{"id":"x"}`})

			require.Equal(t, expected, result.Status, "%v", result.Error)
			require.Less(t, <-written, floodSize, "the delivery hung up before the whole answer was written")
		})
	}
}
