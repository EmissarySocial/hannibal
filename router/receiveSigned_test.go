package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EmissarySocial/hannibal/sigs"
	"github.com/EmissarySocial/hannibal/streams"
	"github.com/EmissarySocial/hannibal/validator"
	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/benpate/derp"
	"github.com/stretchr/testify/require"
)

// relayActorID is the actor that delivers another actor's post in these tests
const relayActorID = "https://relay.example.com/actor"

// forwardedCreate is a post by one actor, as a relay forwards it
const forwardedCreate = `{"id":"https://example.com/activities/1","type":"Create","actor":"https://example.com/users/alice","object":{"type":"Note","content":"Hello"}}`

// countingValidator returns a fixed result, and counts how often it is asked
type countingValidator struct {
	result validator.Result
	calls  *int
}

// Validate implements the Validator interface
func (counting countingValidator) Validate(*http.Request, *streams.Document) validator.Result {
	*counting.calls++
	return counting.result
}

// TestReceiveSigned_SignerIsTheActor confirms that an actor's own delivery returns its signature
func TestReceiveSigned_SignerIsTheActor(t *testing.T) {

	const actorID = "https://example.com/users/alice"

	request, keyFinder := signedActivity(t, actorID, forwardedCreate)

	activity, signature, err := ReceiveSigned(request, streams.NewNilClient(), WithPublicKeyFinder(keyFinder))

	require.NoError(t, err)
	require.Equal(t, actorID, signature.ActorID())
	require.Equal(t, actorID, activity.ActorID())
	require.Equal(t, vocab.ActivityTypeCreate, activity.Type())
}

// TestReceiveSigned_SignerIsNotTheActor confirms that a relay's delivery of another actor's post
// is returned with the relay as its signer, where ReceiveRequest refuses the same delivery
func TestReceiveSigned_SignerIsNotTheActor(t *testing.T) {

	request, keyFinder := signedActivity(t, relayActorID, forwardedCreate)

	activity, signature, err := ReceiveSigned(request, streams.NewNilClient(), WithPublicKeyFinder(keyFinder))

	require.NoError(t, err)
	require.Equal(t, relayActorID, signature.ActorID())
	require.Equal(t, "https://example.com/users/alice", activity.ActorID())
	require.NotEqual(t, signature.ActorID(), activity.ActorID())

	// The same delivery does not pass the funnel that binds the signer to the actor
	request, keyFinder = signedActivity(t, relayActorID, forwardedCreate)

	refused, _, err := ReceiveRequest(request, streams.NewNilClient(), WithPublicKeyFinder(keyFinder))
	require.Equal(t, http.StatusUnauthorized, derp.ErrorCode(err))
	require.True(t, refused.IsNil())
}

// TestReceiveSigned_Refuses confirms that nothing but a verified signature returns an activity
func TestReceiveSigned_Refuses(t *testing.T) {

	// refused asserts a 401 that returns neither an activity nor a signer
	refused := func(t *testing.T, request *http.Request, options ...Option) {

		t.Helper()

		activity, signature, err := ReceiveSigned(request, streams.NewNilClient(), options...)

		require.Equal(t, http.StatusUnauthorized, derp.ErrorCode(err))
		require.True(t, activity.IsNil())
		require.Empty(t, signature.ActorID())
	}

	t.Run("Unsigned", func(t *testing.T) {
		_, keyFinder := signedActivity(t, relayActorID, forwardedCreate)
		refused(t, newActivityRequest(forwardedCreate), WithPublicKeyFinder(keyFinder))
	})

	t.Run("SignedWithAnotherKey", func(t *testing.T) {
		request, _ := signedActivity(t, relayActorID, forwardedCreate)
		_, otherFinder := signedActivity(t, relayActorID, forwardedCreate)
		refused(t, request, WithPublicKeyFinder(otherFinder))
	})

	t.Run("KeyCannotBeFound", func(t *testing.T) {
		request, _ := signedActivity(t, relayActorID, forwardedCreate)

		missing := func(string) (sigs.PublicKey, error) {
			return sigs.PublicKey{}, derp.NotFound("test", "Key not found")
		}

		refused(t, request, WithPublicKeyFinder(missing))
	})

	t.Run("BodyChangedAfterSigning", func(t *testing.T) {
		request, keyFinder := signedActivity(t, relayActorID, forwardedCreate)

		tampered := httptest.NewRequest(http.MethodPost, "https://example.com/inbox", strings.NewReader(strings.Replace(forwardedCreate, "Hello", "Goodbye", 1)))
		tampered.Header = request.Header

		refused(t, tampered, WithPublicKeyFinder(keyFinder))
	})

	t.Run("NoSignatureValidatorInTheChain", func(t *testing.T) {
		request, _ := signedActivity(t, relayActorID, forwardedCreate)
		refused(t, request, WithValidators(stubValidator{validator.ResultValid}))
	})

	t.Run("EmptyChain", func(t *testing.T) {
		request, _ := signedActivity(t, relayActorID, forwardedCreate)
		refused(t, request, WithValidators())
	})
}

// TestReceiveSigned_RequiresKeyFinder confirms that a caller who names no key finder gets an
// error of its own, and never the default finder, which reads the key from the activity's actor
func TestReceiveSigned_RequiresKeyFinder(t *testing.T) {

	for name, options := range map[string][]Option{
		"NoOptions":         {},
		"OnlyBodySize":      {WithMaxBodySize(1 << 20)},
		"ValidatorNoFinder": {WithValidators(validator.NewHTTPSig(nil))},
	} {
		t.Run(name, func(t *testing.T) {

			request, _ := signedActivity(t, relayActorID, forwardedCreate)
			activity, signature, err := ReceiveSigned(request, streams.NewNilClient(), options...)

			require.Equal(t, http.StatusInternalServerError, derp.ErrorCode(err))
			require.True(t, activity.IsNil())
			require.Empty(t, signature.ActorID())
		})
	}
}

// TestReceiveSigned_ValidatorsAroundTheSignature confirms that a validator ahead of HTTPSig may
// refuse a request but cannot vouch for one, and that a validator after it is never asked
func TestReceiveSigned_ValidatorsAroundTheSignature(t *testing.T) {

	t.Run("RefusalAheadIsFinal", func(t *testing.T) {

		request, keyFinder := signedActivity(t, relayActorID, forwardedCreate)
		lookups := 0

		countingFinder := func(keyID string) (sigs.PublicKey, error) {
			lookups++
			return keyFinder(keyID)
		}

		_, signature, err := ReceiveSigned(request, streams.NewNilClient(),
			WithValidators(stubValidator{validator.ResultInvalid}, validator.NewHTTPSig(countingFinder)))

		require.Equal(t, http.StatusUnauthorized, derp.ErrorCode(err))
		require.Empty(t, signature.ActorID())
		require.Zero(t, lookups, "a refused request must not cost a key lookup")
	})

	t.Run("ApprovalAheadDoesNotReplaceTheSignature", func(t *testing.T) {

		_, keyFinder := signedActivity(t, relayActorID, forwardedCreate)

		_, _, err := ReceiveSigned(newActivityRequest(forwardedCreate), streams.NewNilClient(),
			WithValidators(stubValidator{validator.ResultValid}, validator.NewHTTPSig(keyFinder)))

		require.Equal(t, http.StatusUnauthorized, derp.ErrorCode(err))
	})

	t.Run("ApprovalAheadStillReturnsTheSigner", func(t *testing.T) {

		request, keyFinder := signedActivity(t, relayActorID, forwardedCreate)

		_, signature, err := ReceiveSigned(request, streams.NewNilClient(),
			WithValidators(stubValidator{validator.ResultValid}, stubValidator{validator.ResultUnknown}, validator.NewHTTPSig(keyFinder)))

		require.NoError(t, err)
		require.Equal(t, relayActorID, signature.ActorID())
	})

	t.Run("ValidatorsAfterAreNotAsked", func(t *testing.T) {

		_, keyFinder := signedActivity(t, relayActorID, forwardedCreate)
		calls := 0

		// An unsigned request, with a validator behind HTTPSig that would approve anything
		_, _, err := ReceiveSigned(newActivityRequest(forwardedCreate), streams.NewNilClient(),
			WithValidators(validator.NewHTTPSig(keyFinder), countingValidator{result: validator.ResultValid, calls: &calls}))

		require.Equal(t, http.StatusUnauthorized, derp.ErrorCode(err))
		require.Zero(t, calls)
	})
}

// TestReceiveSigned_BadRequests confirms that a body that cannot be read or parsed is the
// sender's mistake, as it is in ReceiveRequest
func TestReceiveSigned_BadRequests(t *testing.T) {

	t.Run("NotJSON", func(t *testing.T) {
		activity, signature, err := ReceiveSigned(newActivityRequest(`not json`), streams.NewNilClient())
		require.Equal(t, http.StatusBadRequest, derp.ErrorCode(err))
		require.True(t, activity.IsNil())
		require.Empty(t, signature.ActorID())
	})

	t.Run("TooLarge", func(t *testing.T) {
		request, keyFinder := signedActivity(t, relayActorID, forwardedCreate)
		activity, _, err := ReceiveSigned(request, streams.NewNilClient(), WithPublicKeyFinder(keyFinder), WithMaxBodySize(16))
		require.Equal(t, http.StatusRequestEntityTooLarge, derp.ErrorCode(err))
		require.True(t, activity.IsNil())
	})
}

// TestReceiveSigned_NotAnObject confirms that a correctly signed body that is not a JSON object
// is refused as a 400 before anything is loaded
func TestReceiveSigned_NotAnObject(t *testing.T) {

	for name, body := range notAnObject {
		t.Run(name, func(t *testing.T) {

			client := &countingClient{}
			request, keyFinder := signedActivity(t, relayActorID, body)

			activity, signature, err := ReceiveSigned(request, client, WithPublicKeyFinder(keyFinder))

			require.Equal(t, http.StatusBadRequest, derp.ErrorCode(err))
			require.True(t, activity.IsNil())
			require.Empty(t, signature.ActorID())
			require.Empty(t, client.loaded, "a body must not choose a URL to load")
		})
	}
}

// FuzzReceiveSigned confirms that no body and no Signature header makes ReceiveSigned panic,
// and that it never returns an activity or a signer without a signature it verified
func FuzzReceiveSigned(f *testing.F) {

	f.Add([]byte(forwardedCreate), `keyId="https://relay.example.com/actor#main-key",headers="(request-target) host date digest",signature="AAAA"`, "")
	f.Add([]byte(forwardedCreate), "", "")
	f.Add([]byte(`[]`), `keyId="",algorithm="hs2019",headers="",signature=""`, "SHA-256=AAAA")
	f.Add([]byte(`"https://example.com/activities/1"`), `keyId="https://relay.example.com/actor#main-key",headers="(request-target) host date digest",signature="AAAA"`, "")
	f.Add([]byte(`["https://example.com/activities/1"]`), "", "")
	f.Add([]byte(`{"type":["Accept"],"actor":{"id":7}}`), `keyId="x#y",created=1,expires=0,headers="(created) (expires)",signature="!!"`, "sha-512=")
	f.Add([]byte(`not json`), `keyId=`, "=")
	f.Add([]byte{0xff, 0x00}, "\x00", "\x00")

	// One real key, which nothing the fuzzer writes can have signed with
	_, keyFinder := signedActivity(f, relayActorID, forwardedCreate)

	f.Fuzz(func(t *testing.T, body []byte, signatureHeader string, digestHeader string) {

		request := httptest.NewRequest(http.MethodPost, "https://example.com/inbox", strings.NewReader(string(body)))
		request.Header.Set("Date", "Mon, 01 Dec 2026 00:00:00 GMT")

		if signatureHeader != "" {
			request.Header["Signature"] = []string{signatureHeader}
		}

		if digestHeader != "" {
			request.Header["Digest"] = []string{digestHeader}
		}

		client := &countingClient{}
		activity, signature, err := ReceiveSigned(request, client, WithPublicKeyFinder(keyFinder))

		// RULE: The fuzzer holds no private key, so every request is refused
		require.Error(t, err)
		require.True(t, activity.IsNil())
		require.Empty(t, signature.ActorID())

		// RULE: A request that is refused has loaded nothing
		require.Empty(t, client.loaded)
	})
}
