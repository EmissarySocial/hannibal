package router

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EmissarySocial/hannibal/sigs"
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/validator"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubValidator is a Validator that always returns the configured result.
type stubValidator struct {
	result validator.Result
}

// Validate returns the configured result, whatever the request and document
func (s stubValidator) Validate(_ *http.Request, _ *streams.Document) validator.Result {
	return s.result
}

const followActivityJSON = `{
	"@context": "https://www.w3.org/ns/activitystreams",
	"id": "https://example.com/activities/1",
	"type": "Follow",
	"actor": "https://example.com/users/alice",
	"object": "https://example.com/users/bob"
}`

/******************************************
 * validateRequest -- the validator-chain logic
 ******************************************/

// TestValidateRequest confirms the short-circuit semantics of the validator
// chain: the first Valid/Accepted/Invalid result decides, Unknown continues, and
// an empty or all-Unknown chain fails closed.
func TestValidateRequest(t *testing.T) {

	request := newActivityRequest(followActivityJSON)
	document := streams.NewDocument(map[string]any{})

	check := func(name string, validators []Validator, expected validator.Result) {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, expected, validateRequest(request, &document, validators))
		})
	}

	valid := stubValidator{validator.ResultValid}
	invalid := stubValidator{validator.ResultInvalid}
	unknown := stubValidator{validator.ResultUnknown}
	accepted := stubValidator{validator.ResultAccepted}
	failed := stubValidator{validator.ResultError}

	// A single Valid result passes.
	check("single valid", []Validator{valid}, validator.ResultValid)

	// A single Invalid result fails.
	check("single invalid", []Validator{invalid}, validator.ResultInvalid)

	// Unknown then Valid -> passes (Unknown continues the chain).
	check("unknown then valid", []Validator{unknown, valid}, validator.ResultValid)

	// Unknown then Invalid -> fails.
	check("unknown then invalid", []Validator{unknown, invalid}, validator.ResultInvalid)

	// Invalid wins even if a later validator would say Valid (first decisive
	// result short-circuits).
	check("invalid before valid", []Validator{invalid, valid}, validator.ResultInvalid)

	// Accepted decides, so a later validator is not asked
	check("accepted", []Validator{accepted}, validator.ResultAccepted)
	check("unknown then accepted", []Validator{unknown, accepted}, validator.ResultAccepted)
	check("accepted before invalid", []Validator{accepted, invalid}, validator.ResultAccepted)
	check("invalid before accepted", []Validator{invalid, accepted}, validator.ResultInvalid)
	check("valid before accepted", []Validator{valid, accepted}, validator.ResultValid)

	// An Error result decides nothing, as before
	check("error then valid", []Validator{failed, valid}, validator.ResultValid)

	// An all-Unknown chain fails closed.
	check("all unknown", []Validator{unknown, unknown}, validator.ResultInvalid)

	// An empty validator chain fails closed -- nothing could vouch for it.
	check("empty chain", []Validator{}, validator.ResultInvalid)
}

/******************************************
 * ReceiveRequest
 ******************************************/

// TestReceiveRequest_Valid confirms a well-formed, validated request is parsed
// into the expected activity.
func TestReceiveRequest_Valid(t *testing.T) {

	request := newActivityRequest(followActivityJSON)
	client := streams.NewDefaultClient()

	activity, _, err := ReceiveRequest(request, client,
		WithValidators(stubValidator{validator.ResultValid}))

	require.NoError(t, err)
	assert.Equal(t, vocab.ActivityTypeFollow, activity.Type())
	assert.Equal(t, "https://example.com/activities/1", activity.ID())
}

// TestReceiveRequest_Statuses confirms the status that each outcome returns, and that an
// accepted or refused activity returns an empty Document
func TestReceiveRequest_Statuses(t *testing.T) {

	client := streams.NewDefaultClient()

	t.Run("valid", func(t *testing.T) {
		activity, status, err := ReceiveRequest(newActivityRequest(followActivityJSON), client, WithValidators(stubValidator{validator.ResultValid}))
		require.NoError(t, err)
		require.Equal(t, StatusContinue, status)
		require.Equal(t, vocab.ActivityTypeFollow, activity.Type())
	})

	t.Run("accepted", func(t *testing.T) {
		activity, status, err := ReceiveRequest(newActivityRequest(followActivityJSON), client, WithValidators(stubValidator{validator.ResultAccepted}))
		require.NoError(t, err)
		require.Equal(t, StatusAccepted, status)
		require.True(t, activity.IsNil(), "an accepted activity is not handed to the caller")
	})

	t.Run("refused", func(t *testing.T) {
		activity, status, err := ReceiveRequest(newActivityRequest(followActivityJSON), client, WithValidators(stubValidator{validator.ResultInvalid}))
		require.True(t, derp.IsUnauthorized(err))
		require.Empty(t, status)
		require.True(t, activity.IsNil())
	})

	t.Run("bad body", func(t *testing.T) {
		activity, status, err := ReceiveRequest(newActivityRequest(`not json`), client, WithValidators(stubValidator{validator.ResultValid}))
		require.Error(t, err)
		require.Empty(t, status)
		require.True(t, activity.IsNil())
	})
}

// TestReceiveRequest_Rejected confirms a request that fails validation is
// rejected with an error and a nil document.
func TestReceiveRequest_Rejected(t *testing.T) {

	request := newActivityRequest(followActivityJSON)
	client := streams.NewDefaultClient()

	activity, _, err := ReceiveRequest(request, client,
		WithValidators(stubValidator{validator.ResultInvalid}))

	require.Error(t, err)
	assert.True(t, activity.IsNil())
}

// TestReceiveRequest_BadJSON confirms a malformed or empty body is rejected as a 400 Bad Request
// (a peer's junk POST is a client error), not a codeless error that surfaces as a generic 500.
func TestReceiveRequest_BadJSON(t *testing.T) {

	client := streams.NewDefaultClient()

	check := func(name string, body string) {
		t.Run(name, func(t *testing.T) {
			request := newActivityRequest(body)

			_, _, err := ReceiveRequest(request, client,
				WithValidators(stubValidator{validator.ResultValid}))

			require.Error(t, err)
			assert.Equal(t, http.StatusBadRequest, derp.ErrorCode(err))
		})
	}

	check("empty body", ``)
	check("not json", `not json at all`)
	check("truncated json", `{ this is not valid json `)
	check("malformed json", `{"@#$%"}`)
}

// notAnObject lists request bodies that are valid JSON and are not an activity
var notAnObject = map[string]string{
	"String": `"https://example.com/activities/1"`,
	"List":   `[{"type":"Delete","actor":"https://example.com/users/alice","object":"https://example.com/notes/1"}]`,
	"Number": `7`,
	"Null":   `null`,
	"True":   `true`,
}

// TestReceiveRequest_NotAnObject confirms that a body that is not a JSON object is refused
// as a 400 before anything is loaded, so that what is validated is what is handled
func TestReceiveRequest_NotAnObject(t *testing.T) {

	for name, body := range notAnObject {
		t.Run(name, func(t *testing.T) {

			client := &countingClient{}

			// The default chain, whose DeletedObject validator reads the activity
			activity, _, err := ReceiveRequest(newActivityRequest(body), client)

			require.Equal(t, http.StatusBadRequest, derp.ErrorCode(err))
			require.True(t, activity.IsNil())
			require.Empty(t, client.loaded, "an unauthenticated body must not choose a URL to load")
		})
	}
}

// TestReceiveRequest_BodyTooLarge confirms that a body over the limit is the sender's
// mistake, and answers 413
func TestReceiveRequest_BodyTooLarge(t *testing.T) {

	activity, _, err := ReceiveRequest(newActivityRequest(followActivityJSON), streams.NewNilClient(),
		WithValidators(stubValidator{validator.ResultValid}), WithMaxBodySize(16))

	require.Equal(t, http.StatusRequestEntityTooLarge, derp.ErrorCode(err))
	require.True(t, activity.IsNil())
}

// TestReadActivity_PrintsOnlyAtTrace confirms that a request, which may be private, is printed only
// at Trace level, and that a Delete is never printed
func TestReadActivity_PrintsOnlyAtTrace(t *testing.T) {

	const marker = "PRIVATE-MARKER"

	check := func(name string, level zerolog.Level, activityType string, isPrinted bool) {
		t.Run(name, func(t *testing.T) {

			original := zerolog.GlobalLevel()
			t.Cleanup(func() { zerolog.SetGlobalLevel(original) })
			zerolog.SetGlobalLevel(level)

			request := newActivityRequest(`{"type":"` + activityType + `","content":"` + marker + `"}`)

			printed := captureStdout(t, func() {
				_, err := readActivity(request, streams.NewNilClient(), NewReceiveConfig())
				require.NoError(t, err)
			})

			require.Equal(t, isPrinted, strings.Contains(printed, marker))
		})
	}

	check("Trace", zerolog.TraceLevel, vocab.ActivityTypeCreate, true)
	check("Trace, Delete", zerolog.TraceLevel, vocab.ActivityTypeDelete, false)
	check("Debug", zerolog.DebugLevel, vocab.ActivityTypeCreate, false)
	check("Debug, Delete", zerolog.DebugLevel, vocab.ActivityTypeDelete, false)
	check("Warn", zerolog.WarnLevel, vocab.ActivityTypeCreate, false)
}

// captureStdout returns everything that a function writes to stdout
func captureStdout(t *testing.T, action func()) string {

	t.Helper()

	// A file holds any amount of output, where a pipe with no reader would block
	file, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	require.NoError(t, err)

	original := os.Stdout
	os.Stdout = file

	t.Cleanup(func() {
		os.Stdout = original
		_ = file.Close() // a failed close loses nothing that the test reads
	})

	action()
	os.Stdout = original

	content, err := os.ReadFile(file.Name())
	require.NoError(t, err)
	return string(content)
}

// TestReceiveRequest_UnauthorizedNamesTheActivity confirms that the 401 names the activity by
// its id and actor, and reports none of its body
func TestReceiveRequest_UnauthorizedNamesTheActivity(t *testing.T) {

	const body = `{"id":"https://example.com/activities/1","type":"Create","actor":"https://example.com/users/alice","bto":["https://example.com/users/SECRET-BTO"],"object":{"type":"Note","content":"BODY-MARKER"}}`

	_, _, err := ReceiveRequest(newActivityRequest(body), streams.NewNilClient(),
		WithValidators(stubValidator{validator.ResultInvalid}))

	require.Equal(t, http.StatusUnauthorized, derp.ErrorCode(err))

	reported := errorText(t, err)
	require.NotContains(t, reported, "BODY-MARKER")
	require.NotContains(t, reported, "SECRET-BTO")
	require.Equal(t, []any{"https://example.com/activities/1", "https://example.com/users/alice"}, derp.Details(err))
}

/******************************************
 * ReceiveAndHandle -- the combined path
 ******************************************/

// TestReceiveAndHandle confirms the end-to-end path: parse + validate + route to
// the matching handler.
func TestReceiveAndHandle(t *testing.T) {

	router := New[*capture]()
	router.Add(vocab.ActivityTypeFollow, vocab.Any, handler("follow"))

	request := newActivityRequest(followActivityJSON)
	client := streams.NewDefaultClient()

	context := &capture{}
	err := router.ReceiveAndHandle(context, request, client,
		WithValidators(stubValidator{validator.ResultValid}))

	require.NoError(t, err)
	assert.Equal(t, "follow", context.hit)
}

// TestReceiveAndHandle_Accepted confirms that an activity a validator took is not routed
func TestReceiveAndHandle_Accepted(t *testing.T) {

	router := New[*capture]()
	router.Add(vocab.Any, vocab.Any, handler("any"))

	context := &capture{}
	err := router.ReceiveAndHandle(context, newActivityRequest(followActivityJSON), streams.NewDefaultClient(),
		WithValidators(stubValidator{validator.ResultAccepted}))

	require.NoError(t, err)
	require.Empty(t, context.hit, "an accepted activity belongs to the validator that took it")
}

// TestReceiveSigned_AcceptedIsNotASignature confirms that a validator's ResultAccepted cannot
// stand in for a signature on the path that requires one
func TestReceiveSigned_AcceptedIsNotASignature(t *testing.T) {

	_, _, err := ReceiveSigned(newActivityRequest(followActivityJSON), streams.NewDefaultClient(),
		WithValidators(stubValidator{validator.ResultAccepted}, validator.NewHTTPSig(signatureNotNeeded)))

	require.True(t, derp.IsUnauthorized(err))
}

// TestReceiveAndHandle_HandlerError confirms an error from the matched handler
// is propagated back through ReceiveAndHandle.
func TestReceiveAndHandle_HandlerError(t *testing.T) {

	sentinel := stubError("handler exploded")

	router := New[*capture]()
	router.Add(vocab.ActivityTypeFollow, vocab.Any,
		func(_ *capture, _ streams.Document) error {
			return sentinel
		})

	request := newActivityRequest(followActivityJSON)
	client := streams.NewDefaultClient()

	err := router.ReceiveAndHandle(&capture{}, request, client,
		WithValidators(stubValidator{validator.ResultValid}))

	require.Error(t, err, "a handler error must propagate out of ReceiveAndHandle")
}

// TestReceiveAndHandle_ValidationError confirms a validation failure aborts
// before any handler runs.
func TestReceiveAndHandle_ValidationError(t *testing.T) {

	router := New[*capture]()
	router.Add(vocab.ActivityTypeFollow, vocab.Any, handler("follow"))

	request := newActivityRequest(followActivityJSON)
	client := streams.NewDefaultClient()

	context := &capture{}
	err := router.ReceiveAndHandle(context, request, client,
		WithValidators(stubValidator{validator.ResultInvalid}))

	require.Error(t, err)
	assert.Equal(t, "", context.hit, "no handler should run when validation fails")
}

/******************************************
 * Missing options and validators
 ******************************************/

// TestReceive_NilOption confirms that a nil Option is skipped by every receiving function
func TestReceive_NilOption(t *testing.T) {

	client := streams.NewDefaultClient()
	valid := WithValidators(stubValidator{validator.ResultValid})

	activity, _, err := ReceiveRequest(newActivityRequest(followActivityJSON), client, nil, valid, nil)
	require.NoError(t, err)
	require.Equal(t, vocab.ActivityTypeFollow, activity.Type())

	// An unsigned request is refused, which shows the options around the nil one applied
	_, _, err = ReceiveSigned(newActivityRequest(followActivityJSON), client, nil, WithPublicKeyFinder(signatureNotNeeded), nil)
	require.True(t, derp.IsUnauthorized(err))

	router := New[*capture]()
	router.Add(vocab.ActivityTypeFollow, vocab.Any, handler("follow"))

	context := &capture{}
	require.NoError(t, router.ReceiveAndHandle(context, newActivityRequest(followActivityJSON), client, nil, valid, nil))
	require.Equal(t, "follow", context.hit)
}

// TestReceive_NilValidator confirms that a validator chain holding a nil validator, as a nil
// interface or a typed nil pointer, refuses every request with a 500 instead of skipping it
func TestReceive_NilValidator(t *testing.T) {

	valid := stubValidator{validator.ResultValid}

	chains := map[string][]Validator{
		"nil interface":        {nil},
		"nil before valid":     {nil, valid},
		"nil after valid":      {valid, nil},
		"nil *MatchActor":      {(*validator.MatchActor)(nil)},
		"nil *DeletedObject":   {(*validator.DeletedObject)(nil)},
		"nil *None":            {(*validator.None)(nil)},
		"nil *stubValidator":   {(*stubValidator)(nil)},
		"nil before signature": {(*validator.None)(nil), validator.NewHTTPSig(signatureNotNeeded)},
		"nil after signature":  {validator.NewHTTPSig(signatureNotNeeded), (*validator.None)(nil)},
	}

	for name, chain := range chains {
		t.Run(name, func(t *testing.T) {

			client := streams.NewDefaultClient()

			activity, _, err := ReceiveRequest(newActivityRequest(followActivityJSON), client, WithValidators(chain...))
			require.True(t, derp.IsInternal(err), "ReceiveRequest")
			require.True(t, activity.IsNil())

			activity, _, err = ReceiveSigned(newActivityRequest(followActivityJSON), client, WithValidators(chain...), WithPublicKeyFinder(signatureNotNeeded))
			require.True(t, derp.IsInternal(err), "ReceiveSigned")
			require.True(t, activity.IsNil())

			router := New[*capture]()
			router.Add(vocab.Any, vocab.Any, handler("any"))

			context := &capture{}
			err = router.ReceiveAndHandle(context, newActivityRequest(followActivityJSON), client, WithValidators(chain...))
			require.True(t, derp.IsInternal(err), "ReceiveAndHandle")
			require.Empty(t, context.hit)
		})
	}
}

// TestValidationChain_NilValidator confirms that the chain walkers refuse a nil validator
// instead of calling it
func TestValidationChain_NilValidator(t *testing.T) {

	request := newActivityRequest(followActivityJSON)
	document := streams.NewDocument(map[string]any{})

	require.Equal(t, validator.ResultInvalid, validateRequest(request, &document, []Validator{nil}))
	require.Equal(t, validator.ResultInvalid, validateRequest(request, &document, []Validator{(*validator.MatchActor)(nil)}))

	_, isSigned := verifySignature(request, &document, []Validator{nil, validator.NewHTTPSig(signatureNotNeeded)})
	require.False(t, isSigned)

	_, isSigned = verifySignature(request, &document, []Validator{(*validator.None)(nil), validator.NewHTTPSig(signatureNotNeeded)})
	require.False(t, isSigned)
}

// signatureNotNeeded is a key finder for tests whose requests are refused before any key is read
func signatureNotNeeded(string) (sigs.PublicKey, error) {
	return sigs.PublicKey{}, derp.Internal("router.signatureNotNeeded", "No key is expected to be needed")
}

/******************************************
 * Test Helpers
 ******************************************/

// newActivityRequest builds a POST request whose body is the given JSON activity.
func newActivityRequest(body string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, "https://example.com/inbox", strings.NewReader(body))
	request.Header.Set("Content-Type", vocab.ContentTypeActivityPub)
	return request
}

// countingClient is a streams.Client that answers every load with a Delete, and records each URL
type countingClient struct {
	loaded []string
}

// Load records the URL, and returns an activity that the DeletedObject validator would read
func (client *countingClient) Load(url string, _ ...any) (streams.Document, error) {

	client.loaded = append(client.loaded, url)

	return streams.NewDocument(map[string]any{
		"id":     url,
		"type":   vocab.ActivityTypeDelete,
		"actor":  "https://example.com/users/alice",
		"object": "https://example.com/notes/1",
	}, streams.WithClient(client)), nil
}

// Save implements the streams.Client interface, and stores nothing
func (client *countingClient) Save(streams.Document) error { return nil }

// Delete implements the streams.Client interface, and removes nothing
func (client *countingClient) Delete(string) error { return nil }

// SetRootClient implements the streams.Client interface, and keeps no root
func (client *countingClient) SetRootClient(streams.Client) {}

// errorText returns every form in which a reporter writes an error: its message, its JSON,
// and the details of each error in its chain
func errorText(t testing.TB, err error) string {

	t.Helper()

	encoded, marshalErr := json.Marshal(err)
	require.NoError(t, marshalErr)

	result := err.Error() + "\n" + string(encoded)

	for inner := err; inner != nil; inner = errors.Unwrap(inner) {
		result += "\n" + fmt.Sprintf("%+v", derp.Details(inner))
	}

	return result
}

// stubError is a minimal error type for tests.
type stubError string

// Error returns the error's text
func (e stubError) Error() string { return string(e) }
