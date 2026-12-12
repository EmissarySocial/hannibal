package sigs

import (
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"

	"github.com/benpate/derp"
)

// EncodePrivatePEM converts a private key into a PEM string. A key that cannot be encoded
// returns an empty string.
func EncodePrivatePEM(privateKey *rsa.PrivateKey) (result string) {

	// RULE: A nil key has nothing to encode
	if privateKey == nil {
		return ""
	}

	// RULE: x509 panics on a key with missing parts, such as one with no primes
	defer func() {
		if recovered := recover(); recovered != nil {
			result = ""
		}
	}()

	// Get ASN.1 DER format
	privDER := x509.MarshalPKCS1PrivateKey(privateKey)

	// pem.Block
	privBlock := pem.Block{
		Type:    "RSA PRIVATE KEY",
		Headers: nil,
		Bytes:   privDER,
	}

	// Private key in PEM format
	privatePEM := pem.EncodeToMemory(&privBlock)

	return string(privatePEM)
}

// EncodePublicPEM converts the public half of a private key into a PEM string. A nil key
// returns an empty string.
func EncodePublicPEM(privateKey *rsa.PrivateKey) string {

	// RULE: A nil key has nothing to encode
	if privateKey == nil {
		return ""
	}

	// Get ASN.1 DER format
	publicDER := x509.MarshalPKCS1PublicKey(&privateKey.PublicKey)

	// pem.Block
	publicBlock := pem.Block{
		Type:    "RSA PUBLIC KEY",
		Headers: nil,
		Bytes:   publicDER,
	}

	// Private key in PEM format
	publicPEM := pem.EncodeToMemory(&publicBlock)

	return string(publicPEM)
}

// DecodePrivatePEM converts a PEM string into a private key
func DecodePrivatePEM(pemString string) (crypto.PrivateKey, error) {

	const location = "hannibal.sigs.DecodePrivatePEM"

	block, _ := pem.Decode([]byte(pemString))

	if block == nil {
		return nil, derp.Internal(location, "Block is nil")
	}

	switch block.Type {

	case "RSA PRIVATE KEY":
		result, err := x509.ParsePKCS1PrivateKey(block.Bytes)

		if err != nil {
			return nil, derp.Wrap(err, location, "Error parsing PKCS1 private key")
		}

		return result, nil

	case "PRIVATE KEY":
		result, err := x509.ParsePKCS8PrivateKey(block.Bytes)

		if err != nil {
			return nil, derp.Wrap(err, location, "Error parsing PKCS8 private key")
		}

		return result, nil

	default:
		return nil, derp.Internal(location, "Invalid block type", block.Type)
	}
}

// DecodePublicPEM converts a PEM string into a public key
func DecodePublicPEM(pemString string) (crypto.PublicKey, error) {

	const location = "hannibal.sigs.DecodePublicPEM"
	block, _ := pem.Decode([]byte(pemString))

	// A public key is written by another server, so one that will not decode is bad input
	// and never a server fault. No error repeats the key, whose size that server chooses.
	if block == nil {
		return nil, derp.BadRequest(location, "Block is nil")
	}

	switch block.Type {

	case "RSA PUBLIC KEY":
		result, err := x509.ParsePKCS1PublicKey(block.Bytes)

		if err != nil {
			return nil, derp.Wrap(err, location, "Error parsing PKCS1 public key", derp.WithBadRequest())
		}

		return result, nil

	case "PUBLIC KEY":
		result, err := x509.ParsePKIXPublicKey(block.Bytes)

		if err != nil {
			return nil, derp.Wrap(err, location, "Error parsing PKIX public key", derp.WithBadRequest())
		}

		return result, nil

	default:
		return nil, derp.BadRequest(location, "Invalid block type")
	}

}
