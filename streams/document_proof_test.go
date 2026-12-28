package streams

import (
	"encoding/json"
	"testing"

	"github.com/EmissarySocial/hannibal/vocab"
	"github.com/stretchr/testify/require"
)

// TestDocument_ID_IsNotSanitized confirms that an ID is returned exactly as it was written,
// because it is an address that is compared and loaded, and not text that is displayed
func TestDocument_ID_IsNotSanitized(t *testing.T) {

	cases := map[string]string{
		"URL":            "https://example.com/users/alice",
		"Entity":         "https://example.com/?a=1&amp;b=2",
		"Ampersand":      "https://example.com/?a=1&b=2",
		"Tags":           "https://example.com/<b>alice</b>",
		"Script":         "<script>alert(1)</script>",
		"NotAURL":        "urn:uuid:6e8bc430-9c3a-11d9-9669-0800200c9a66",
		"MLSStyle":       "mls:group/1234#member",
		"Whitespace":     " https://example.com/a b ",
		"ControlAndNull": "https://example.com/\x00\n",
	}

	for name, id := range cases {
		t.Run(name, func(t *testing.T) {

			// As a property of an object, in both spellings
			require.Equal(t, id, NewDocument(map[string]any{vocab.PropertyID: id}).ID())
			require.Equal(t, id, NewDocument(map[string]any{vocab.PropertyID_Alternate: id}).ID())

			// As a bare value, and as the ID of a nested property
			require.Equal(t, id, NewDocument(id).ID())
			require.Equal(t, id, NewDocument(map[string]any{vocab.PropertyActor: id}).ActorID())
			require.Equal(t, []string{id}, []string(NewDocument([]any{id}).IDs()))
		})
	}

	// An object with no ID still has none
	require.Empty(t, NewDocument(map[string]any{vocab.PropertyName: "Alice"}).ID())
	require.Empty(t, NilDocument().ID())
	require.Empty(t, Document{}.ID())
}

// TestDocument_UnsafeString confirms that UnsafeString returns what String removes
func TestDocument_UnsafeString(t *testing.T) {

	const raw = `<b>Fish &amp; Chips</b><script>alert(1)</script>`

	document := NewDocument(map[string]any{vocab.PropertyName: raw})

	require.Equal(t, raw, document.Get(vocab.PropertyName).UnsafeString())
	require.Equal(t, "Fish & Chips", document.Get(vocab.PropertyName).String())
	require.Equal(t, "Fish & Chips", document.Name())

	// A list reads as its first item. An object is not a string, so it reads as empty: use ID.
	require.Equal(t, raw, NewDocument([]any{raw, "second"}).UnsafeString())
	require.Empty(t, NewDocument(map[string]any{vocab.PropertyID: raw}).UnsafeString())
	require.Empty(t, NilDocument().UnsafeString())
	require.Empty(t, Document{}.UnsafeString())
}

// TestDocument_UnsafeStringStrict confirms that UnsafeStringStrict returns a string as it was
// written, and nothing at all for a value that UnsafeString would convert into one
func TestDocument_UnsafeStringStrict(t *testing.T) {

	const raw = `<b>Fish &amp; Chips</b><script>alert(1)</script>`

	require.Equal(t, raw, NewDocument(raw).UnsafeStringStrict())
	require.Equal(t, raw, NewDocument(map[string]any{vocab.PropertyName: raw}).Get(vocab.PropertyName).UnsafeStringStrict())

	// Each of these reads as text through UnsafeString, and as nothing here
	converted := map[string]any{
		"ListOfOne":  []any{raw},
		"ListOfTwo":  []any{raw, "second"},
		"NestedList": []any{[]any{raw}},
		"Int":        7,
		"Int64":      int64(7),
		"Float":      1.5,
		"True":       true,
	}

	for name, value := range converted {
		t.Run(name, func(t *testing.T) {
			document := NewDocument(value)
			require.NotEmpty(t, document.UnsafeString())
			require.Empty(t, document.UnsafeStringStrict())
		})
	}

	// And these read as nothing through both
	for name, document := range map[string]Document{
		"Object":    NewDocument(map[string]any{vocab.PropertyID: raw}),
		"Empty":     NewDocument(""),
		"EmptyList": NewDocument([]any{}),
		"Nil":       NilDocument(),
		"Zero":      {},
	} {
		t.Run(name, func(t *testing.T) {
			require.Empty(t, document.UnsafeString())
			require.Empty(t, document.UnsafeStringStrict())
		})
	}
}

// TestDocument_ProofAccessors confirms each accessor that reads an integrity proof or a Multikey
func TestDocument_ProofAccessors(t *testing.T) {

	document := NewDocument(map[string]any{
		vocab.PropertyID: "https://example.com/users/alice",
		vocab.PropertyAssertionMethod: []any{
			map[string]any{
				vocab.PropertyID:                 "https://example.com/users/alice#ed25519-key",
				vocab.PropertyType:               vocab.SecurityTypeMultikey,
				vocab.PropertyController:         "https://example.com/users/alice",
				vocab.PropertyPublicKeyMultibase: "z6MkrJVnaZkeFzdQyMZu1cgjg7k1pZZ6pvBQ7XJPt4swbTQ2",
			},
			"https://example.com/keys/2",
		},
		vocab.PropertyProof: map[string]any{
			vocab.PropertyType:               vocab.SecurityTypeDataIntegrityProof,
			vocab.PropertyCryptosuite:        "eddsa-jcs-2022",
			vocab.PropertyVerificationMethod: "https://example.com/users/alice#ed25519-key",
			vocab.PropertyProofPurpose:       "assertionMethod",
			vocab.PropertyProofValue:         "z42ffGu6AUKPCFcFPiabmUvnGLPJzC7e4DGWC52NUasSSH37UMa9c58tdgVszUcZfytxa4fQ5TYHaJENCxUDe9SdL",
			vocab.PropertyCreated:            "2023-02-24T23:36:38Z",
			vocab.PropertyExpires:            "2033-02-24T23:36:38Z",
		},
	})

	require.True(t, document.HasProof())

	proof := document.Proof()
	require.True(t, proof.IsMap())
	require.Equal(t, "eddsa-jcs-2022", proof.Cryptosuite().UnsafeString())
	require.Equal(t, "assertionMethod", proof.ProofPurpose().UnsafeString())
	require.Equal(t, "https://example.com/users/alice#ed25519-key", proof.VerificationMethod().ID())
	require.Equal(t, "z42ffGu6AUKPCFcFPiabmUvnGLPJzC7e4DGWC52NUasSSH37UMa9c58tdgVszUcZfytxa4fQ5TYHaJENCxUDe9SdL", proof.ProofValue().UnsafeString())
	require.Equal(t, "2023-02-24T23:36:38Z", proof.Created().UnsafeString())
	require.Equal(t, "2033-02-24T23:36:38Z", proof.Expires().UnsafeString())

	// The keys are walked with Range, which loads nothing, and a key listed by URL keeps its ID
	ids := make([]string, 0, 2)

	for method := range document.AssertionMethod().Range() {
		ids = append(ids, method.ID())
	}

	require.Equal(t, []string{"https://example.com/users/alice#ed25519-key", "https://example.com/keys/2"}, ids)

	key := document.AssertionMethod().Head()
	require.Equal(t, "https://example.com/users/alice", key.Controller().ID())
	require.Equal(t, "z6MkrJVnaZkeFzdQyMZu1cgjg7k1pZZ6pvBQ7XJPt4swbTQ2", key.PublicKeyMultibase().UnsafeString())

	// RULE: Each reader returns the value as it was written, and decides nothing about it. A
	// number is not read as a time, and markup is not removed.
	odd := NewDocument(map[string]any{
		vocab.PropertyExpires:      1700000000,
		vocab.PropertyCryptosuite:  "eddsa&#45;jcs-2022",
		vocab.PropertyProofPurpose: "<i>assertionMethod</i>",
	})

	require.False(t, odd.Expires().IsString())
	require.Equal(t, 1700000000, odd.Expires().Value())
	require.Equal(t, "eddsa&#45;jcs-2022", odd.Cryptosuite().UnsafeString())
	require.Equal(t, "<i>assertionMethod</i>", odd.ProofPurpose().UnsafeString())
	require.True(t, odd.Created().IsNil())
	require.True(t, odd.ProofValue().IsNil())
	require.True(t, odd.PublicKeyMultibase().IsNil())
}

// TestDocument_HasProof confirms that only a present, non-empty proof counts
func TestDocument_HasProof(t *testing.T) {

	require.True(t, NewDocument(map[string]any{vocab.PropertyProof: "anything"}).HasProof())
	require.True(t, NewDocument(map[string]any{vocab.PropertyProof: []any{map[string]any{"type": "x"}}}).HasProof())

	require.False(t, NewDocument(map[string]any{vocab.PropertyProof: nil}).HasProof())
	require.False(t, NewDocument(map[string]any{vocab.PropertyProof: map[string]any{}}).HasProof())
	require.False(t, NewDocument(map[string]any{vocab.PropertyID: "https://example.com/1"}).HasProof())
	require.False(t, NilDocument().HasProof())
	require.False(t, Document{}.HasProof())
}

// TestDocument_RemoveProperty confirms that a property is removed from a map, from the first
// item of a list, and from nothing else
func TestDocument_RemoveProperty(t *testing.T) {

	t.Run("Map", func(t *testing.T) {
		document := NewDocument(map[string]any{vocab.PropertyID: "id", vocab.PropertyName: "name"})
		document.RemoveProperty(vocab.PropertyName)
		require.Equal(t, map[string]any{vocab.PropertyID: "id"}, map[string]any(document.Map()))

		// Removing what is not there changes nothing
		document.RemoveProperty(vocab.PropertyName)
		require.Equal(t, map[string]any{vocab.PropertyID: "id"}, map[string]any(document.Map()))
	})

	t.Run("ListUsesFirstItem", func(t *testing.T) {
		first := map[string]any{vocab.PropertyName: "first"}
		second := map[string]any{vocab.PropertyName: "second"}
		document := NewDocument([]any{first, second})
		document.RemoveProperty(vocab.PropertyName)
		require.Empty(t, first)
		require.Equal(t, "second", second[vocab.PropertyName])
	})

	t.Run("CloneKeepsTheOriginal", func(t *testing.T) {
		original := NewDocument(map[string]any{vocab.PropertyID: "id", vocab.PropertyProof: map[string]any{"type": "x"}})
		copied, err := original.Clone()
		require.NoError(t, err)
		copied.RemoveProperty(vocab.PropertyProof)
		require.True(t, original.HasProof())
		require.False(t, copied.HasProof())
	})

	t.Run("NothingToRemove", func(t *testing.T) {
		for _, value := range []any{nil, "https://example.com/1", 7, true, []any{}, []any{"x"}} {
			document := NewDocument(value)
			require.NotPanics(t, func() { document.RemoveProperty(vocab.PropertyName) })
			require.Equal(t, NewDocument(value).Value(), document.Value())
		}

		empty := Document{}
		require.NotPanics(t, func() { empty.RemoveProperty(vocab.PropertyName) })
	})
}

// FuzzDocument_ProofAccessors confirms that no document makes the proof and key readers panic
// or load anything, that ID returns the stored value untouched, and that RemoveProperty
// removes a property from a copy without changing the original
func FuzzDocument_ProofAccessors(f *testing.F) {

	f.Add([]byte(`{"id":"https://example.com/a","proof":{"type":"DataIntegrityProof","verificationMethod":"https://example.com/a#k","proofValue":"z1","created":"2023-02-24T23:36:38Z"}}`))
	f.Add([]byte(`{"id":"<b>&amp;</b>","assertionMethod":[{"id":7,"controller":["x"],"publicKeyMultibase":{}},"https://example.com/k",null]}`))
	f.Add([]byte(`{"@id":" a b ","proof":[[{"expires":1}]],"assertionMethod":"x"}`))
	f.Add([]byte(`[{"id":"first","proof":"x"},{"id":"second"}]`))
	f.Add([]byte(`"https://example.com/bare"`))
	f.Add([]byte(`{"id":{"id":"nested"},"proof":{"proof":{"proof":null}}}`))
	f.Add([]byte(`null`))

	f.Fuzz(func(t *testing.T, body []byte) {

		// RULE: A Document with no client loads nothing, so every reader below works on what is here
		document, err := ParseDocument(body)

		if err != nil {
			return
		}

		before, err := json.Marshal(document)
		require.NoError(t, err)

		// No reader panics, whatever shape the value has
		proof := document.Proof()
		_ = document.HasProof()
		_ = proof.Cryptosuite()
		_ = proof.ProofPurpose()
		_ = proof.ProofValue()
		_ = proof.Created()
		_ = proof.Expires()
		_ = proof.VerificationMethod().ID()
		_ = document.UnsafeString()

		for method := range document.AssertionMethod().Range() {
			_ = method.ID()
			_ = method.Controller().UnsafeString()
			_ = method.PublicKeyMultibase()
		}

		// An ID that is stored as a string is returned exactly as written
		if stored, isString := document.Map()[vocab.PropertyID].(string); isString && document.IsMap() {
			require.Equal(t, stored, document.ID())
		}

		// RemoveProperty changes a copy, and never the original
		copied, err := document.Clone()
		require.NoError(t, err)
		copied.RemoveProperty(vocab.PropertyProof)
		copied.RemoveProperty(vocab.PropertyID)

		if copied.IsMap() {
			require.NotContains(t, copied.Map(), vocab.PropertyProof)
			require.NotContains(t, copied.Map(), vocab.PropertyID)
		}

		after, err := json.Marshal(document)
		require.NoError(t, err)
		require.Equal(t, string(before), string(after))
	})
}
