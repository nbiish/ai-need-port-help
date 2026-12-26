package token

import (
	"crypto/rand"

	"github.com/mr-tron/base58"

	"github.com/safing/jess/lhash"
)

// GenerateScrambleToken generates a new random scramble token and the matching
// verifier. Both are returned base58-encoded, ready to be put into the
// configuration of a self-hosted network:
//
//   - the token goes to the clients (spn/selfHosted/tokens),
//   - the verifier goes to the hubs (spn/selfHosted/verifiers).
//
// A token is not consumed by the protocol, so a single token is a permanent
// credential. Rotating a credential means removing the old verifier from the
// hubs and distributing new tokens to the clients.
func GenerateScrambleToken() (token string, verifier string, err error) {
	// Generate the token from cryptographic randomness.
	rawToken := make([]byte, scrambleSecretSize)
	if _, err := rand.Read(rawToken); err != nil {
		return "", "", err
	}

	// Encode the token itself.
	token = base58.Encode(rawToken)

	// The verifier is the digest of the raw token bytes.
	verifier = base58.Encode(lhash.Digest(lhash.BLAKE2b_256, rawToken).Bytes())

	return token, verifier, nil
}
