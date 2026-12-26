package access

import (
	"errors"
	"testing"

	"github.com/safing/portmaster/base/config"
	"github.com/safing/portmaster/spn/access/account"
	"github.com/safing/portmaster/spn/access/token"
	"github.com/safing/portmaster/spn/terminal"
)

// TestSelfHostedMode tests the self-hosted network mode: feature unlocking
// without an account and the custom scramble zone.
//
// The test deliberately does not run in parallel: it mutates the global config
// state and the token registry.
func TestSelfHostedMode(t *testing.T) { //nolint:paralleltest
	// Snapshot the zone state so other tests are not affected.
	savedExpandAndConnectZones := ExpandAndConnectZones
	savedZonePermissions := zonePermissions
	savedPersistentZones := persistentZones
	defer func() {
		ExpandAndConnectZones = savedExpandAndConnectZones
		zonePermissions = savedZonePermissions
		persistentZones = savedPersistentZones
		token.ResetRegistry()
	}()

	// Enable the self-hosted network mode.
	if err := config.SetConfigOption(CfgOptionSelfHostedKey, true); err != nil {
		t.Fatalf("failed to enable self-hosted mode: %s", err)
	}
	defer func() {
		// Leave the mode disabled for other tests.
		_ = config.SetConfigOption(CfgOptionSelfHostedKey, false)
		applySelfHostedConfig()
	}()

	if err := applySelfHostedConfig(); err != nil {
		t.Fatalf("failed to apply self-hosted config: %s", err)
	}
	if !SelfHostedMode() {
		t.Fatal("self-hosted mode is not enabled")
	}

	// All features must be usable without any user.
	var user *account.User
	if !user.MayUse(account.FeatureSPN) {
		t.Fatal("SPN must be unlocked without a user in self-hosted mode")
	}
	if !user.MayUse(account.FeatureHistory) {
		t.Fatal("history must be unlocked without a user in self-hosted mode")
	}

	// Generate a credential pair.
	tokenStr, verifierStr, err := token.GenerateScrambleToken()
	if err != nil {
		t.Fatalf("failed to generate credential: %s", err)
	}

	// A reserved zone name must be rejected.
	if err := config.SetConfigOption(CfgOptionSelfHostedZoneKey, "pblind1"); err != nil {
		t.Fatalf("failed to set zone name: %s", err)
	}
	err = initializeSelfHostedZone()
	if !errors.Is(err, ErrSelfHostedMisconfigured) {
		t.Fatalf("reserved zone name must be rejected, got: %v", err)
	}

	// A zone without verifiers and tokens must be rejected.
	if err := config.SetConfigOption(CfgOptionSelfHostedZoneKey, "unittest-selfhosted"); err != nil {
		t.Fatalf("failed to set zone name: %s", err)
	}
	err = initializeSelfHostedZone()
	if !errors.Is(err, ErrSelfHostedMisconfigured) {
		t.Fatalf("zone without verifiers and tokens must be rejected, got: %v", err)
	}

	// The happy path: hub verifiers and client tokens.
	if err := config.SetConfigOption(CfgOptionSelfHostedVerifiersKey, []string{verifierStr}); err != nil {
		t.Fatalf("failed to set verifiers: %s", err)
	}
	if err := config.SetConfigOption(CfgOptionSelfHostedTokensKey, []string{tokenStr}); err != nil {
		t.Fatalf("failed to set tokens: %s", err)
	}
	if err := initializeSelfHostedZone(); err != nil {
		t.Fatalf("failed to initialize self-hosted zone: %s", err)
	}

	// Only the custom zone may be in use.
	if len(ExpandAndConnectZones) != 1 || ExpandAndConnectZones[0] != "unittest-selfhosted" {
		t.Fatalf("unexpected expand and connect zones: %v", ExpandAndConnectZones)
	}
	if perms, ok := zonePermissions["unittest-selfhosted"]; !ok {
		t.Fatal("zone permissions for the custom zone are missing")
	} else if !perms.Has(terminal.MayExpand) || !perms.Has(terminal.MayConnect) {
		t.Fatalf("unexpected zone permissions: %d", perms)
	}
	if len(persistentZones) != 0 {
		t.Fatalf("self-hosted tokens must not be persisted, persistent zones: %v", persistentZones)
	}

	// Built-in zones must not be registered.
	if _, ok := token.GetHandler("pblind1"); ok {
		t.Fatal("built-in zones must not be registered in self-hosted mode")
	}

	// The client presents the seeded token and the zone verifies it.
	tok, err := token.GetToken("unittest-selfhosted")
	if err != nil {
		t.Fatalf("failed to get token from custom zone: %s", err)
	}
	if err := token.VerifyToken(tok); err != nil {
		t.Fatalf("seeded token failed verification: %s", err)
	}

	// Disabling the mode must lock features again.
	if err := config.SetConfigOption(CfgOptionSelfHostedKey, false); err != nil {
		t.Fatalf("failed to disable self-hosted mode: %s", err)
	}
	if err := applySelfHostedConfig(); err != nil {
		t.Fatalf("failed to apply config: %s", err)
	}
	if SelfHostedMode() {
		t.Fatal("self-hosted mode must be disabled")
	}
	if user.MayUse(account.FeatureSPN) {
		t.Fatal("SPN must be locked again after disabling self-hosted mode")
	}
}
