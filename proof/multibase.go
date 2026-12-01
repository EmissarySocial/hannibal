package proof

import (
	"bytes"
	"crypto/ed25519"
	"math/big"
	"slices"
	"strings"

	"github.com/benpate/derp"
)

// multicodecEd25519PublicKey is the multicodec prefix of an Ed25519 public key (0xed, as a varint)
var multicodecEd25519PublicKey = []byte{0xed, 0x01}

// EncodeEd25519PublicKey returns the key as a Multikey's `publicKeyMultibase` value (FEP-521a).
// A key of any other length returns an empty string.
func EncodeEd25519PublicKey(publicKey ed25519.PublicKey) string {

	// RULE: Only a whole key. A short one would publish a value that verifies nothing.
	if len(publicKey) != ed25519.PublicKeySize {
		return ""
	}

	return encodeMultibase(slices.Concat(multicodecEd25519PublicKey, publicKey))
}

// DecodeEd25519PublicKey returns the key that a Multikey's `publicKeyMultibase` value holds (FEP-521a)
func DecodeEd25519PublicKey(value string) (ed25519.PublicKey, error) {

	const location = "hannibal.proof.DecodeEd25519PublicKey"

	decoded, err := decodeMultibase(value)

	if err != nil {
		return nil, derp.Wrap(err, location, "Decoding key")
	}

	// RULE: Only an Ed25519 key. The prefix names the key's type, and the length is fixed.
	key, isEd25519 := bytes.CutPrefix(decoded, multicodecEd25519PublicKey)

	if !isEd25519 {
		return nil, derp.Forbidden(location, "Key must be an Ed25519 public key")
	}

	if len(key) != ed25519.PublicKeySize {
		return nil, derp.Forbidden(location, "Key must be an Ed25519 public key")
	}

	return ed25519.PublicKey(key), nil
}

// encodeMultibase returns the bytes in base58btc, with its multibase prefix
func encodeMultibase(value []byte) string {
	return multibaseBase58BTC + encodeBase58BTC(value)
}

// decodeMultibase returns the bytes of a multibase value written in base58btc
func decodeMultibase(value string) ([]byte, error) {

	const location = "hannibal.proof.decodeMultibase"

	// RULE: Bound the value before decoding it, because it comes from another server
	if len(value) > maxMultibaseLength {
		return nil, derp.Forbidden(location, "Multibase value is too long")
	}

	encoded, isBase58BTC := strings.CutPrefix(value, multibaseBase58BTC)

	if !isBase58BTC {
		return nil, derp.Forbidden(location, "Multibase value must be base58btc")
	}

	return decodeBase58BTC(encoded)
}

// encodeBase58BTC returns the bytes in base58, using the Bitcoin alphabet
func encodeBase58BTC(value []byte) string {

	// Each leading zero byte is written as one `1`, because the number below cannot hold them
	leadingZeros := 0

	for leadingZeros < len(value) && value[leadingZeros] == 0 {
		leadingZeros++
	}

	// Read the rest as one big number, and write it out in base 58, lowest digit first
	result := make([]byte, 0, len(value)*2)
	radix := big.NewInt(int64(len(base58BTCAlphabet)))

	for number, digit := new(big.Int).SetBytes(value), new(big.Int); number.Sign() > 0; {
		number.DivMod(number, radix, digit)
		result = append(result, base58BTCAlphabet[digit.Int64()])
	}

	for range leadingZeros {
		result = append(result, base58BTCAlphabet[0])
	}

	slices.Reverse(result)

	return string(result)
}

// decodeBase58BTC returns the bytes that a base58 string holds, using the Bitcoin alphabet
func decodeBase58BTC(value string) ([]byte, error) {

	const location = "hannibal.proof.decodeBase58BTC"

	// Each leading `1` is one zero byte, which the number below cannot hold
	leadingZeros := 0

	for leadingZeros < len(value) && value[leadingZeros] == base58BTCAlphabet[0] {
		leadingZeros++
	}

	// Read the rest as one big number, highest digit first
	number := new(big.Int)
	radix := big.NewInt(int64(len(base58BTCAlphabet)))

	for index := leadingZeros; index < len(value); index++ {

		digit := strings.IndexByte(base58BTCAlphabet, value[index])

		if digit < 0 {
			return nil, derp.Forbidden(location, "Value must use the base58 alphabet")
		}

		number.Mul(number, radix)
		number.Add(number, big.NewInt(int64(digit)))
	}

	return slices.Concat(make([]byte, leadingZeros), number.Bytes()), nil
}
