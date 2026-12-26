package token

import (
	"bytes"
	"testing"

	"github.com/mr-tron/base58"

	"github.com/safing/jess/lhash"
)

func TestGenerateScrambleToken(t *testing.T) {
	t.Parallel()

	tokenStr, verifierStr, err := GenerateScrambleToken()
	if err != nil {
		t.Fatalf("failed to generate token: %s", err)
	}

	// The verifier must be the BLAKE2b-256 digest of the raw token bytes.
	rawToken, err := base58.Decode(tokenStr)
	if err != nil {
		t.Fatalf("generated token is not valid base58: %s", err)
	}
	rawVerifier, err := base58.Decode(verifierStr)
	if err != nil {
		t.Fatalf("generated verifier is not valid base58: %s", err)
	}
	if len(rawToken) != scrambleSecretSize {
		t.Fatalf("expected %d raw token bytes, got %d", scrambleSecretSize, len(rawToken))
	}
	expectedDigest := lhash.Digest(lhash.BLAKE2b_256, rawToken).Bytes()
	if !bytes.Equal(rawVerifier, expectedDigest) {
		t.Fatal("verifier does not match the digest of the token")
	}

	// Hub setup: only the verifier is configured.
	hub, err := NewScrambleHandler(ScrambleOptions{
		Zone:             "unittest-gen-hub",
		Algorithm:        lhash.BLAKE2b_256,
		InitialVerifiers: []string{verifierStr},
	})
	if err != nil {
		t.Fatalf("failed to create hub handler: %s", err)
	}

	// Client setup: only the token is configured.
	client, err := NewScrambleHandler(ScrambleOptions{
		Zone:          "unittest-gen-client",
		Algorithm:     lhash.BLAKE2b_256,
		InitialTokens: []string{tokenStr},
	})
	if err != nil {
		t.Fatalf("failed to create client handler: %s", err)
	}

	// The client presents the token ...
	tok, err := client.GetToken()
	if err != nil {
		t.Fatalf("failed to get token from client handler: %s", err)
	}
	if tok.Zone != "unittest-gen-client" {
		t.Fatalf("unexpected token zone: %s", tok.Zone)
	}

	// ... and the hub verifies it, when the zone matches.
	tok.Zone = "unittest-gen-hub"
	if err := hub.Verify(tok); err != nil {
		t.Fatalf("generated token failed verification: %s", err)
	}

	// A different random token must not verify.
	otherToken, _, err := GenerateScrambleToken()
	if err != nil {
		t.Fatalf("failed to generate second token: %s", err)
	}
	otherRaw, err := base58.Decode(otherToken)
	if err != nil {
		t.Fatalf("second token is not valid base58: %s", err)
	}
	if err := hub.Verify(&Token{Zone: "unittest-gen-hub", Data: otherRaw}); err == nil {
		t.Fatal("a different token must not verify")
	}
}
