package vocab

// PropertyPublicKey is the "publicKey" security property.
// https://w3c.github.io/vc-data-integrity/vocab/security/vocabulary.html#publicKey
const PropertyPublicKey = "publicKey"

// PropertyPublicKeyPEM is the "publicKeyPem" security property.
// https://w3c.github.io/vc-data-integrity/vocab/security/vocabulary.html#publicKeyPem
const PropertyPublicKeyPEM = "publicKeyPem"

// PropertyAssertionMethod is the "assertionMethod" property, which lists the keys that prove an actor's objects.
// https://www.w3.org/TR/cid-1.0/#assertion
const PropertyAssertionMethod = "assertionMethod"

// PropertyController is the "controller" property, which names the actor that a key belongs to.
// https://www.w3.org/TR/cid-1.0/#controllers
const PropertyController = "controller"

// PropertyPublicKeyMultibase is the "publicKeyMultibase" property of a Multikey.
// https://www.w3.org/TR/cid-1.0/#Multikey
const PropertyPublicKeyMultibase = "publicKeyMultibase"

// PropertyProof is the "proof" property, which holds an object's integrity proof.
// https://www.w3.org/TR/vc-data-integrity/#proofs
const PropertyProof = "proof"

// PropertyProofPurpose is the "proofPurpose" property of an integrity proof.
// https://www.w3.org/TR/vc-data-integrity/#proofs
const PropertyProofPurpose = "proofPurpose"

// PropertyProofValue is the "proofValue" property, which holds the signature of an integrity proof.
// https://www.w3.org/TR/vc-data-integrity/#proofs
const PropertyProofValue = "proofValue"

// PropertyCryptosuite is the "cryptosuite" property, which names the algorithm of an integrity proof.
// https://www.w3.org/TR/vc-data-integrity/#proofs
const PropertyCryptosuite = "cryptosuite"

// PropertyVerificationMethod is the "verificationMethod" property, which names the key that made a proof.
// https://www.w3.org/TR/vc-data-integrity/#proofs
const PropertyVerificationMethod = "verificationMethod"

// PropertyCreated is the "created" property, which holds the time an integrity proof was made.
// https://www.w3.org/TR/vc-data-integrity/#proofs
const PropertyCreated = "created"

// PropertyExpires is the "expires" property, which holds the time an integrity proof stops being valid.
// https://www.w3.org/TR/vc-data-integrity/#proofs
const PropertyExpires = "expires"

// SecurityTypeMultikey is the "Multikey" type of a public key written in multibase (FEP-521a).
// https://www.w3.org/TR/cid-1.0/#Multikey
const SecurityTypeMultikey = "Multikey"

// SecurityTypeDataIntegrityProof is the "DataIntegrityProof" type of an integrity proof (FEP-8b32).
// https://www.w3.org/TR/vc-data-integrity/#dataintegrityproof
const SecurityTypeDataIntegrityProof = "DataIntegrityProof"
