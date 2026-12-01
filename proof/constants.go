package proof

// CryptosuiteEdDSAJCS2022 names the only cryptosuite this package writes and reads: JCS, SHA-256, and Ed25519
// https://www.w3.org/TR/vc-di-eddsa/#eddsa-jcs-2022
const CryptosuiteEdDSAJCS2022 = "eddsa-jcs-2022"

// multibaseBase58BTC is the multibase prefix of a value written in base58btc
const multibaseBase58BTC = "z"

// base58BTCAlphabet is the Bitcoin base58 alphabet, which has no 0, O, I, or l
const base58BTCAlphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

// maxMultibaseLength is the longest multibase value this package decodes. A signature takes 89
// characters and a key 48, and decoding costs the square of the length.
const maxMultibaseLength = 128
