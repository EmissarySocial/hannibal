package outbox

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/benpate/rosetta/mapof"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

/******************************************
 * Test Doubles
 ******************************************/

// testNote is on a host that uri.IsValidURL accepts, so a hidden load would be attempted
const testNote = "https://example.com/notes/1"

// recipientServer is a remote server on which every actor has an inbox of their own, so a
// test can tell who received each delivery
type recipientServer struct {
	server     *httptest.Server
	mutex      sync.Mutex
	recipients []string
	bodies     []mapof.Any
}

// newRecipientServer starts a recipientServer, and closes it when the test ends
func newRecipientServer(t *testing.T) *recipientServer {

	t.Helper()

	result := &recipientServer{}

	result.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {

		body, _ := io.ReadAll(request.Body)
		parsed := mapof.NewAny()
		_ = json.Unmarshal(body, &parsed)

		result.mutex.Lock()
		result.recipients = append(result.recipients, request.URL.Query().Get("recipient"))
		result.bodies = append(result.bodies, parsed)
		result.mutex.Unlock()

		writer.WriteHeader(http.StatusAccepted)
	}))

	t.Cleanup(result.server.Close)
	return result
}

// Load returns a Person with this URL as its id, whose inbox on the server names them
func (server *recipientServer) Load(actorURL string, _ ...any) (streams.Document, error) {
	return streams.NewDocument(map[string]any{
		vocab.PropertyID:    actorURL,
		vocab.PropertyType:  vocab.ActorTypePerson,
		vocab.PropertyInbox: server.server.URL + "/inbox?recipient=" + url.QueryEscape(actorURL),
	}), nil
}

// SetRootClient implements streams.Client
func (server *recipientServer) SetRootClient(streams.Client) {}

// Save implements streams.Client
func (server *recipientServer) Save(streams.Document) error { return nil }

// Delete implements streams.Client
func (server *recipientServer) Delete(string) error { return nil }

// actor returns the URL of an actor on the server, whose inbox Load puts on the same server
func (server *recipientServer) actor(name string) string {
	return server.server.URL + "/users/" + name
}

// take returns who has received a delivery since the last call, in sorted order, with the
// last body that arrived
func (server *recipientServer) take() ([]string, mapof.Any) {

	server.mutex.Lock()
	defer server.mutex.Unlock()

	recipients := slices.Sorted(slices.Values(server.recipients))
	body := mapof.NewAny()

	if len(server.bodies) > 0 {
		body = server.bodies[len(server.bodies)-1]
	}

	server.recipients = nil
	server.bodies = nil

	return recipients, body
}

// newActorOn returns an Actor that delivers to the server, and whose one follower is carol
func newActorOn(t *testing.T, server *recipientServer) Actor {

	t.Helper()

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	return NewActor("https://example.com/users/alice", privateKey,
		WithClient(server),
		WithFollowers(makeIterator(server.actor("carol"))),
		WithAllowPrivateIPs(true))
}

/******************************************
 * SendAccept
 ******************************************/

// TestSendAccept_ActorIsAURL verifies that an Accept reaches the actor of a Follow that names
// them by URL, when the Follow has no client to load that URL with
func TestSendAccept_ActorIsAURL(t *testing.T) {

	server := newRecipientServer(t)
	actor := newActorOn(t, server)

	follow := streams.NewDocument(map[string]any{
		vocab.PropertyID:     "https://example.com/follows/1",
		vocab.PropertyType:   vocab.ActivityTypeFollow,
		vocab.PropertyActor:  server.actor("bob"),
		vocab.PropertyObject: actor.ActorID(),
	})

	actor.SendAccept("https://example.com/users/alice/accepts/1", follow)

	recipients, body := server.take()
	require.Equal(t, []string{server.actor("bob")}, recipients)
	require.Equal(t, vocab.ActivityTypeAccept, body.GetString(vocab.PropertyType))
}

/******************************************
 * SendUndo
 ******************************************/

// TestSendUndo_ReachesWhoTheOriginalReached verifies that the Undo of an activity made by one
// of the builders is delivered to everyone who received that activity
func TestSendUndo_ReachesWhoTheOriginalReached(t *testing.T) {

	// A post by bob, addressed to bob, that the actor reacts to
	note := func(bob string) streams.Document {
		return streams.NewDocument(map[string]any{
			vocab.PropertyID:           testNote,
			vocab.PropertyType:         vocab.ObjectTypeNote,
			vocab.PropertyAttributedTo: bob,
			vocab.PropertyTo:           bob,
		})
	}

	builders := map[string]func(actor *Actor, bob string){
		vocab.ActivityTypeLike: func(actor *Actor, bob string) {
			actor.SendLike("https://example.com/users/alice/likes/1", note(bob))
		},
		vocab.ActivityTypeDislike: func(actor *Actor, bob string) {
			actor.SendDislike("https://example.com/users/alice/dislikes/1", note(bob))
		},
		vocab.ActivityTypeAnnounce: func(actor *Actor, bob string) {
			actor.SendAnnounce("https://example.com/users/alice/announces/1", note(bob))
		},
		vocab.ActivityTypeFollow: func(actor *Actor, bob string) {
			actor.SendFollow("https://example.com/users/alice/follows/1", bob)
		},
	}

	for activityType, build := range builders {

		t.Run(activityType, func(t *testing.T) {

			server := newRecipientServer(t)
			actor := newActorOn(t, server)

			// Send the original, and keep the activity as it arrived
			build(&actor, server.actor("bob"))
			original, sent := server.take()
			require.NotEmpty(t, original)
			require.Equal(t, activityType, sent.GetString(vocab.PropertyType))

			// The Undo of that same activity, which has no client, reaches the same people
			actor.SendUndo(streams.NewDocument(map[string]any(sent)))

			undone, body := server.take()
			require.Equal(t, original, undone)
			require.Equal(t, vocab.ActivityTypeUndo, body.GetString(vocab.PropertyType))
			require.Equal(t, sent.GetString(vocab.PropertyID), body.GetMap(vocab.PropertyObject).GetString(vocab.PropertyID))
		})
	}
}

// TestSendUndo_UnknownTypeUsesItsOwnAddressees verifies that the Undo of any other activity
// still goes to the recipients that activity names, and to nobody else
func TestSendUndo_UnknownTypeUsesItsOwnAddressees(t *testing.T) {

	server := newRecipientServer(t)
	actor := newActorOn(t, server)

	actor.SendUndo(streams.NewDocument(map[string]any{
		vocab.PropertyID:     "https://example.com/users/alice/blocks/1",
		vocab.PropertyType:   vocab.ActivityTypeBlock,
		vocab.PropertyTo:     server.actor("bob"),
		vocab.PropertyObject: "https://example.com/users/mallory",
	}))

	recipients, _ := server.take()
	require.Equal(t, []string{server.actor("bob")}, recipients)
}

/******************************************
 * SendDelete
 ******************************************/

// TestSendDelete_NamesTheDeletedDocument verifies that a Delete names the document by its id,
// and goes to the document's addressees and the actor's followers
func TestSendDelete_NamesTheDeletedDocument(t *testing.T) {

	server := newRecipientServer(t)
	actor := newActorOn(t, server)

	actor.SendDelete(streams.NewDocument(map[string]any{
		vocab.PropertyID:      testNote,
		vocab.PropertyType:    vocab.ObjectTypeNote,
		vocab.PropertyContent: "The body of a deleted post is not sent again",
		vocab.PropertyTo:      server.actor("bob"),
	}))

	recipients, body := server.take()
	require.Equal(t, []string{server.actor("bob"), server.actor("carol")}, recipients)
	require.Equal(t, vocab.ActivityTypeDelete, body.GetString(vocab.PropertyType))
	require.Equal(t, testNote, body[vocab.PropertyObject], "the object is the id of what was deleted")
}

// TestSendDelete_DocumentWithoutID verifies that a Delete that could name nothing is not sent
func TestSendDelete_DocumentWithoutID(t *testing.T) {

	server := newRecipientServer(t)
	actor := newActorOn(t, server)

	actor.SendDelete(streams.NewDocument(map[string]any{
		vocab.PropertyType: vocab.ObjectTypeNote,
		vocab.PropertyTo:   server.actor("bob"),
	}))

	recipients, _ := server.take()
	require.Empty(t, recipients)
}

/******************************************
 * Redirects and response size
 ******************************************/

// TestSendOne_RedirectToAnotherOrigin verifies that an inbox cannot pass the signed body on
// to another server
func TestSendOne_RedirectToAnotherOrigin(t *testing.T) {

	victim := newInboxRecorder(t)

	redirector := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, victim.server.URL+"/inbox", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirector.Close)

	actor := newSendingActor(t, victim)
	actor.With(WithClient(mockClient{inboxURL: redirector.URL + "/inbox"}))

	err := actor.SendOne(redirector.URL+"/users/bob", mapof.Any{vocab.PropertyType: vocab.ActivityTypeCreate})

	require.Error(t, err)
	require.True(t, derp.IsForbidden(err), "a refused redirect is not a server error")
	require.Zero(t, victim.count(), "the request must not follow the redirect")
}

// TestSendOne_RedirectOnTheSameOrigin verifies that an inbox may still redirect to another
// path on its own server
func TestSendOne_RedirectOnTheSameOrigin(t *testing.T) {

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

	actor := newSendingActor(t, newInboxRecorder(t))
	actor.With(WithClient(mockClient{inboxURL: server.URL + "/inbox"}))

	require.NoError(t, actor.SendOne(server.URL+"/users/bob", mapof.Any{vocab.PropertyType: vocab.ActivityTypeCreate}))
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

// TestSendOne_OversizedResponse verifies that a delivery reads no more of an inbox's answer
// than the cap, and that the status code still decides whether it failed
func TestSendOne_OversizedResponse(t *testing.T) {

	const floodSize = 64 * streams.MaxResponseSize

	// The debug option would write a megabyte of each answer to the test log
	logLevel := zerolog.GlobalLevel()
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
	t.Cleanup(func() { zerolog.SetGlobalLevel(logLevel) })

	// Each status the inbox answers, with the code of the error that SendOne returns for it
	for status, expectedCode := range map[int]int{
		http.StatusAccepted:           0,
		http.StatusServiceUnavailable: http.StatusServiceUnavailable,
	} {

		t.Run(http.StatusText(status), func(t *testing.T) {

			server, written := floodInbox(t, status, floodSize)

			actor := newSendingActor(t, newInboxRecorder(t))
			actor.With(WithClient(mockClient{inboxURL: server.URL + "/inbox"}))

			err := actor.SendOne(server.URL+"/users/bob", mapof.Any{vocab.PropertyType: vocab.ActivityTypeCreate})

			require.Equal(t, expectedCode, derp.ErrorCode(err), "%v", err)
			require.Less(t, <-written, floodSize, "the delivery hung up before the whole answer was written")
		})
	}
}

/******************************************
 * Recipients on another origin
 ******************************************/

// documentClient is a streams.Client that answers each URL with a fixed document
type documentClient map[string]map[string]any

// Load returns the document for this URL, or a NotFound error
func (client documentClient) Load(documentURL string, _ ...any) (streams.Document, error) {

	if document, exists := client[documentURL]; exists {
		return streams.NewDocument(document, streams.WithClient(client)), nil
	}

	return streams.NilDocument(), derp.NotFound("outbox.documentClient.Load", "Document not found", documentURL)
}

// SetRootClient implements streams.Client
func (client documentClient) SetRootClient(streams.Client) {}

// Save implements streams.Client
func (client documentClient) Save(streams.Document) error { return nil }

// Delete implements streams.Client
func (client documentClient) Delete(string) error { return nil }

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

// reported returns how many errors have been reported
func (reporter *countingReporter) reported() int {
	reporter.mutex.Lock()
	defer reporter.mutex.Unlock()
	return reporter.count
}

// captureReports sends derp.Report to a countingReporter until the test ends
func captureReports(t *testing.T) *countingReporter {

	t.Helper()

	original := derp.Reporters()
	t.Cleanup(func() { derp.SetReporters(original...) })

	result := &countingReporter{}
	derp.SetReporters(result)
	return result
}

// TestSendOne_RecipientOnAnotherOrigin verifies that a recipient document cannot send the
// signed POST to another server, by naming an inbox there or by claiming an id there
func TestSendOne_RecipientOnAnotherOrigin(t *testing.T) {

	victim := newInboxRecorder(t)
	attacker := newInboxRecorder(t)

	// Each recipient is loaded from the attacker's server
	inboxElsewhere := attacker.actor("inbox-elsewhere")
	idElsewhere := attacker.actor("id-elsewhere")

	client := documentClient{
		inboxElsewhere: {
			vocab.PropertyID:    inboxElsewhere,
			vocab.PropertyType:  vocab.ActorTypePerson,
			vocab.PropertyInbox: victim.server.URL + "/inbox",
		},
		idElsewhere: {
			vocab.PropertyID:    victim.actor("anyone"),
			vocab.PropertyType:  vocab.ActorTypePerson,
			vocab.PropertyInbox: attacker.server.URL + "/inbox",
		},
	}

	actor := newSendingActor(t, victim)
	actor.With(WithClient(client))

	message := mapof.Any{vocab.PropertyType: vocab.ActivityTypeCreate}

	for _, recipientID := range []string{inboxElsewhere, idElsewhere} {
		err := actor.SendOne(recipientID, message)
		require.True(t, derp.IsForbidden(err), "%s: %v", recipientID, err)
	}

	actor.Send(message, makeIterator(inboxElsewhere, idElsewhere))

	require.Zero(t, victim.count(), "the victim's server receives no POST")
	require.Zero(t, attacker.count(), "a document that claims another id receives no POST")
}

/******************************************
 * Collections in the addressing
 ******************************************/

// TestSend_ReportsAFailedDelivery verifies that Send reports each delivery that fails, and still
// delivers to the recipients after it
func TestSend_ReportsAFailedDelivery(t *testing.T) {

	reporter := captureReports(t)
	server := newRecipientServer(t)

	// Bob's server refuses every delivery
	refusing := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(refusing.Close)

	bob := refusing.URL + "/users/bob"
	carol := server.actor("carol")

	actor := newActorOn(t, server)
	actor.With(WithClient(documentClient{
		bob:   {vocab.PropertyID: bob, vocab.PropertyType: vocab.ActorTypePerson, vocab.PropertyInbox: refusing.URL + "/inbox"},
		carol: {vocab.PropertyID: carol, vocab.PropertyType: vocab.ActorTypePerson, vocab.PropertyInbox: server.server.URL + "/inbox?recipient=" + url.QueryEscape(carol)},
	}))

	message := mapof.Any{vocab.PropertyType: vocab.ActivityTypeCreate}

	actor.Send(message, makeIterator(carol))
	require.Zero(t, reporter.reported(), "a delivery that succeeds reports nothing")

	server.take()
	actor.Send(message, makeIterator(bob, carol))
	require.Equal(t, 1, reporter.reported())

	recipients, _ := server.take()
	require.Equal(t, []string{carol}, recipients)
}

// TestSend_CollectionIsSkippedQuietly verifies that a collection that a message names, such as
// the followers in `cc`, is skipped without a report, while an actor with no inbox is reported
func TestSend_CollectionIsSkippedQuietly(t *testing.T) {

	recorder := newInboxRecorder(t)
	followers := recorder.actor("bob") + "/followers"
	noInbox := recorder.actor("noinbox")

	client := documentClient{
		followers: {vocab.PropertyID: followers, vocab.PropertyType: vocab.CoreTypeOrderedCollection},
		noInbox:   {vocab.PropertyID: noInbox, vocab.PropertyType: vocab.ActorTypePerson},
	}

	actor := newSendingActor(t, recorder)
	actor.With(WithClient(client))

	message := mapof.Any{vocab.PropertyType: vocab.ActivityTypeCreate}

	reports := captureReports(t)
	actor.Send(message, makeIterator(followers))
	require.Zero(t, reports.reported(), "a collection is ordinary addressing, not an error")

	actor.Send(message, makeIterator(noInbox))
	require.Equal(t, 1, reports.reported(), "an actor with no inbox is still reported")

	require.Zero(t, recorder.count())
}

/******************************************
 * The author of the object
 ******************************************/

// TestSendReaction_ReachesTheAuthor verifies that a Like, Dislike or Announce of a public post,
// and the Undo of each one, reaches the post's author
func TestSendReaction_ReachesTheAuthor(t *testing.T) {

	builders := map[string]func(actor *Actor, note streams.Document){
		vocab.ActivityTypeLike: func(actor *Actor, note streams.Document) {
			actor.SendLike("https://example.com/users/alice/likes/1", note)
		},
		vocab.ActivityTypeDislike: func(actor *Actor, note streams.Document) {
			actor.SendDislike("https://example.com/users/alice/dislikes/1", note)
		},
		vocab.ActivityTypeAnnounce: func(actor *Actor, note streams.Document) {
			actor.SendAnnounce("https://example.com/users/alice/announces/1", note)
		},
	}

	for activityType, build := range builders {

		t.Run(activityType, func(t *testing.T) {

			server := newRecipientServer(t)
			actor := newActorOn(t, server)
			bob := server.actor("bob")

			// A public post by bob, which names no one but the Public marker
			note := streams.NewDocument(map[string]any{
				vocab.PropertyID:           testNote,
				vocab.PropertyType:         vocab.ObjectTypeNote,
				vocab.PropertyAttributedTo: bob,
				vocab.PropertyTo:           []any{vocab.NamespaceActivityStreamsPublic},
			})

			build(&actor, note)
			recipients, sent := server.take()
			require.Equal(t, []string{bob, server.actor("carol")}, recipients)

			actor.SendUndo(streams.NewDocument(map[string]any(sent)))
			recipients, _ = server.take()
			require.Equal(t, []string{bob, server.actor("carol")}, recipients)
		})
	}
}

// loadCounter is a streams.Client that counts its loads, and answers each with a public Note
type loadCounter struct {
	mutex sync.Mutex
	loads int
	bob   string
}

// Load counts one load and returns a public Note by bob
func (client *loadCounter) Load(documentURL string, _ ...any) (streams.Document, error) {

	client.mutex.Lock()
	client.loads++
	client.mutex.Unlock()

	return streams.NewDocument(map[string]any{
		vocab.PropertyID:           documentURL,
		vocab.PropertyType:         vocab.ObjectTypeNote,
		vocab.PropertyAttributedTo: client.bob,
	}), nil
}

// SetRootClient implements streams.Client
func (client *loadCounter) SetRootClient(streams.Client) {}

// Save implements streams.Client
func (client *loadCounter) Save(streams.Document) error { return nil }

// Delete implements streams.Client
func (client *loadCounter) Delete(string) error { return nil }

// TestSendLike_BareURLLoadsNoMore verifies that reading the author of an object that is a bare
// URL adds no load to the ones the builder already makes
func TestSendLike_BareURLLoadsNoMore(t *testing.T) {

	server := newRecipientServer(t)
	actor := newActorOn(t, server)

	// Count the loads that reading the addressees of a bare URL makes on its own
	baseline := &loadCounter{bob: server.actor("bob")}
	require.Empty(t, slices.Collect(streams.NewDocument(testNote, streams.WithClient(baseline)).RangeAddressees()))

	counter := &loadCounter{bob: server.actor("bob")}
	note := streams.NewDocument(testNote, streams.WithClient(counter))

	actor.SendLike("https://example.com/users/alice/likes/1", note)

	recipients, _ := server.take()
	require.Equal(t, []string{server.actor("carol")}, recipients)
	require.NotZero(t, baseline.loads)
	require.Equal(t, baseline.loads, counter.loads)
}
