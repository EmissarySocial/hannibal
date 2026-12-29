package proof

import (
	"crypto/ed25519"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/benpate/derp"
	"github.com/stretchr/testify/require"
)

// TestEncodeEd25519PublicKey_FEP521aVector confirms the encoding against FEP-521a's Ed25519 scenario
// https://codeberg.org/fediverse/fep/src/branch/main/fep/521a/fep-521a.feature
func TestEncodeEd25519PublicKey_FEP521aVector(t *testing.T) {

	publicKey, err := hex.DecodeString("2e6fcce36701dc791488e0d0b1745cc1e33a4c1c9fcc41c63bd343dbbe0970e6")
	require.NoError(t, err)

	require.Equal(t, "z6MkhaXgBZDvotDkL5257faiztiGiC2QtKLGpbnnEGta2doK", EncodeEd25519PublicKey(publicKey))
}

// TestEncodeEd25519PublicKey_WrongLength confirms that anything but a whole key encodes to nothing
func TestEncodeEd25519PublicKey_WrongLength(t *testing.T) {

	require.Empty(t, EncodeEd25519PublicKey(nil))
	require.Empty(t, EncodeEd25519PublicKey(make([]byte, ed25519.PublicKeySize-1)))
	require.Empty(t, EncodeEd25519PublicKey(make([]byte, ed25519.PublicKeySize+1)))
}

// TestEncodeBase58BTC confirms the encoder against published values, leading zeros included
func TestEncodeBase58BTC(t *testing.T) {

	cases := map[string][]byte{
		"":                {},
		"1":               {0},
		"111":             {0, 0, 0},
		"2":               {1},
		"z":               {57},
		"21":              {58},
		"StV1DL6CwTryKyV": []byte("hello world"),
		"11233QC4":        {0, 0, 0x28, 0x7f, 0xb4, 0xcd},
	}

	for expected, value := range cases {
		require.Equal(t, expected, encodeBase58BTC(value), "%x", value)

		// The decoder reads back what the encoder writes
		decoded, err := decodeMultibase(multibaseBase58BTC + expected)
		require.NoError(t, err)
		require.Equal(t, len(value), len(decoded))
		require.Equal(t, hex.EncodeToString(value), hex.EncodeToString(decoded))
	}
}

// FuzzEncodeBase58BTC confirms that every value decodes back to itself
func FuzzEncodeBase58BTC(f *testing.F) {

	f.Add([]byte{})
	f.Add([]byte{0, 0, 1})
	f.Add([]byte("hello world"))

	f.Fuzz(func(t *testing.T, value []byte) {

		// Encoding costs the square of the length, so a long input only slows the search
		if len(value) > 8*maxMultibaseLength {
			return
		}

		decoded, err := decodeBase58BTC(encodeBase58BTC(value))
		require.NoError(t, err)
		require.Equal(t, hex.EncodeToString(value), hex.EncodeToString(decoded))
	})
}

// TestDecodeEd25519PublicKey confirms that the decoder reads FEP-521a's key, and whatever the encoder writes
func TestDecodeEd25519PublicKey(t *testing.T) {

	expected, isEd25519 := testPrivateKey(t).Public().(ed25519.PublicKey)
	require.True(t, isEd25519)

	publicKey, err := DecodeEd25519PublicKey(vectorPublicKey)
	require.NoError(t, err)
	require.Equal(t, expected, publicKey)

	publicKey, err = DecodeEd25519PublicKey(EncodeEd25519PublicKey(expected))
	require.NoError(t, err)
	require.Equal(t, expected, publicKey)
}

// TestDecodeMultibase_LengthLimit confirms that the longest allowed value decodes, and that one
// character more is refused
func TestDecodeMultibase_LengthLimit(t *testing.T) {

	longest := multibaseBase58BTC + strings.Repeat("1", maxMultibaseLength-1)

	decoded, err := decodeMultibase(longest)
	require.NoError(t, err)
	require.Equal(t, make([]byte, maxMultibaseLength-1), decoded)

	decoded, err = decodeMultibase(longest + "1")
	require.True(t, derp.IsForbidden(err))
	require.Nil(t, decoded)
}

// TestDecodeEd25519PublicKey_Refuses confirms that nothing but a whole Ed25519 Multikey value decodes
func TestDecodeEd25519PublicKey_Refuses(t *testing.T) {

	key := make([]byte, ed25519.PublicKeySize)

	cases := map[string]string{
		"Empty":          "",
		"PrefixOnly":     "z",
		"NotBase58BTC":   "m" + vectorPublicKey[1:],
		"NoPrefix":       vectorPublicKey[1:],
		"BadCharacter":   "z6Mk0OIl",
		"NonASCII":       "z6Mk\u00e9",
		"TooLong":        "z" + strings.Repeat("1", maxMultibaseLength),
		"ShortKey":       encodeMultibase(append([]byte{0xed, 0x01}, key[:31]...)),
		"LongKey":        encodeMultibase(append([]byte{0xed, 0x01}, append(key, 0)...)),
		"BareKey":        encodeMultibase(key),
		"P256Key":        encodeMultibase(append([]byte{0x80, 0x24}, key...)),
		"PrivateKeyCode": vectorSecretKey,
	}

	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			publicKey, err := DecodeEd25519PublicKey(value)
			require.Error(t, err)
			require.True(t, derp.IsForbidden(err))
			require.Nil(t, publicKey)
		})
	}
}

// FuzzDecodeEd25519PublicKey confirms that no value makes the decoder panic, and that every
// key it returns is whole and encodes back to the value it came from
func FuzzDecodeEd25519PublicKey(f *testing.F) {

	f.Add(vectorPublicKey)
	f.Add(vectorSecretKey)
	f.Add("z")
	f.Add("z1111111111111111111111111111111111")
	f.Add("")

	f.Fuzz(func(t *testing.T, value string) {

		publicKey, err := DecodeEd25519PublicKey(value)

		if err != nil {
			require.Nil(t, publicKey)
			return
		}

		require.Len(t, publicKey, ed25519.PublicKeySize)
		require.Equal(t, value, EncodeEd25519PublicKey(publicKey))
	})
}

// FuzzDecodeBase58BTC confirms that no text makes the decoder panic, and that each value has
// one spelling only: whatever decodes is written back as the same text
func FuzzDecodeBase58BTC(f *testing.F) {

	f.Add("")
	f.Add("1")
	f.Add("111")
	f.Add("StV1DL6CwTryKyV")
	f.Add("11233QC4")
	f.Add("0OIl")
	f.Add("zé")

	f.Fuzz(func(t *testing.T, value string) {

		// Decoding costs the square of the length, so a long input only slows the search.
		// decodeMultibase refuses anything past maxMultibaseLength before it gets here.
		if len(value) > 8*maxMultibaseLength {
			return
		}

		decoded, err := decodeBase58BTC(value)

		if err != nil {
			require.Nil(t, decoded)
			return
		}

		require.Equal(t, value, encodeBase58BTC(decoded))
	})
}
