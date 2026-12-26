package access

import (
	"errors"
	"fmt"

	"github.com/tevino/abool"

	"github.com/safing/jess/lhash"

	"github.com/safing/portmaster/base/config"
	"github.com/safing/portmaster/base/log"
	"github.com/safing/portmaster/spn/access/account"
	"github.com/safing/portmaster/spn/access/token"
	"github.com/safing/portmaster/spn/terminal"
)

// Self-hosted network mode.
//
// The self-hosted network mode turns a group of hubs and clients into a
// private network that does not depend on any account server, subscription or
// external token issuer. Instead of blind-signature tokens issued per account,
// the network uses a single custom zone with pre-shared scramble tokens:
//
//   - The operator generates token/verifier pairs and puts the VERIFIERS into
//     the config of every hub of the network.
//   - Clients get one or more TOKENS in their config.
//   - Hubs verify presented tokens against their verifiers. Tokens are not
//     consumed by the protocol, so a single token is a permanent credential.
//     Rotating is a config change: remove the old verifier from the hubs,
//     distribute new tokens to the clients.
//
// While the mode is enabled, all features are unlocked locally - the operator
// decides what their network provides, not a billing server.
//
// The built-in Safing zones are NOT registered in this mode, making the
// network fully private: only tokens of the configured zone are accepted.

// Config option keys of the self-hosted network mode.
const (
	// CfgOptionSelfHostedKey is the master switch of the self-hosted network
	// mode. Applies to hubs and clients alike.
	CfgOptionSelfHostedKey = "spn/selfHosted"
	// CfgOptionSelfHostedZoneKey names the custom access zone.
	CfgOptionSelfHostedZoneKey = "spn/selfHosted/zone"
	// CfgOptionSelfHostedVerifiersKey holds the base58 token verifiers. Hubs
	// verify presented tokens against these.
	CfgOptionSelfHostedVerifiersKey = "spn/selfHosted/verifiers"
	// CfgOptionSelfHostedTokensKey holds the base58 tokens. Clients present
	// these to hubs.
	CfgOptionSelfHostedTokensKey = "spn/selfHosted/tokens"
	// CfgOptionAccountServerKey overrides the account server URL for running
	// the client against a self-hosted account server.
	CfgOptionAccountServerKey = "spn/accountServer"

	// DefaultSelfHostedZone is the default zone name of self-hosted networks.
	DefaultSelfHostedZone = "selfhost1"
)

// ErrSelfHostedMisconfigured describes an invalid self-hosted network mode
// configuration.
var ErrSelfHostedMisconfigured = errors.New("self-hosted network mode is misconfigured")

var selfHosted = abool.New()

// SelfHostedMode returns whether the self-hosted network mode is enabled.
func SelfHostedMode() bool {
	return selfHosted.IsSet()
}

// registerSelfHostedConfig registers the config options of the self-hosted
// network mode. Must be called before the config is loaded.
func registerSelfHostedConfig() error {
	masterRequirement := config.ValueRequirement{
		Key:   CfgOptionSelfHostedKey,
		Value: true,
	}
	selfHostedAnnotations := func(requiresMaster bool) config.Annotations {
		a := config.Annotations{
			config.CategoryAnnotation:     "SPN",
			config.DisplayOrderAnnotation: 1,
		}
		if requiresMaster {
			a[config.RequiresAnnotation] = masterRequirement
		}
		return a
	}

	options := []*config.Option{
		{
			Name:           "Self-Hosted Network Mode",
			Key:            CfgOptionSelfHostedKey,
			Description:    "Run as part of a self-hosted network: all features are unlocked, no account or login is required, and only the custom zone below is used. Hubs and clients must share the same zone configuration. This isolates you from the Safing network - only holders of your tokens can connect to your hubs.",
			OptType:        config.OptTypeBool,
			DefaultValue:   false,
			ExpertiseLevel: config.ExpertiseLevelUser,
			Annotations:    selfHostedAnnotations(false),
			RequiresRestart: true,
		},
		{
			Name:           "Self-Hosted Zone Name",
			Key:            CfgOptionSelfHostedZoneKey,
			Description:    "Name of the custom access zone. Must be identical on all hubs and clients of the network. Must not be one of the built-in zone names (pblind1, alpha2, fallback1).",
			OptType:        config.OptTypeString,
			DefaultValue:   DefaultSelfHostedZone,
			ExpertiseLevel: config.ExpertiseLevelUser,
			Annotations:    selfHostedAnnotations(true),
			RequiresRestart: true,
		},
		{
			Name:           "Self-Hosted Token Verifiers",
			Key:            CfgOptionSelfHostedVerifiersKey,
			Description:    "Base58 token verifiers (BLAKE2b-256 digests of the tokens) that hubs accept. Required on hubs. Generate token/verifier pairs with the token-tool.",
			OptType:        config.OptTypeStringArray,
			DefaultValue:   []string{},
			ExpertiseLevel: config.ExpertiseLevelDeveloper,
			Annotations:    selfHostedAnnotations(true),
			RequiresRestart: true,
		},
		{
			Name:           "Self-Hosted Tokens",
			Key:            CfgOptionSelfHostedTokensKey,
			Description:    "Base58 tokens that this client presents to hubs. Required on clients. Tokens are not consumed; rotating is a config change. Generate token/verifier pairs with the token-tool.",
			OptType:        config.OptTypeStringArray,
			DefaultValue:   []string{},
			ExpertiseLevel: config.ExpertiseLevelDeveloper,
			Annotations:    selfHostedAnnotations(true),
			RequiresRestart: true,
		},
		{
			Name:           "Account Server",
			Key:            CfgOptionAccountServerKey,
			Description:    "URL of the account server. Defaults to the Safing account server. Point this at your own account server deployment to keep full self-hosting, or use the self-hosted network mode to not need an account server at all.",
			OptType:        config.OptTypeString,
			DefaultValue:   DefaultAccountServer,
			ExpertiseLevel: config.ExpertiseLevelDeveloper,
			Annotations: config.Annotations{
				config.CategoryAnnotation:     "SPN",
				config.DisplayOrderAnnotation: 2,
			},
			RequiresRestart: true,
		},
	}

	for _, option := range options {
		if err := config.Register(option); err != nil {
			return fmt.Errorf("failed to register %s: %w", option.Key, err)
		}
	}

	return nil
}

// applySelfHostedConfig applies the self-hosted network mode configuration.
// Must be called before InitializeZones.
func applySelfHostedConfig() error {
	// Reset any previous state.
	selfHosted.UnSet()
	account.UnlockAllFeatures(false)

	if !config.GetAsBool(CfgOptionSelfHostedKey, false)() {
		return nil
	}

	selfHosted.Set()
	account.UnlockAllFeatures(true)
	log.Info("spn/access: self-hosted network mode enabled: all features unlocked, no account or subscription required")

	return nil
}

// initializeSelfHostedZone registers the custom zone of the self-hosted
// network and switches the client to it. Replaces all built-in zones, making
// the network fully private.
func initializeSelfHostedZone() error {
	// Drop any registered zones: the self-hosted network is fully private and
	// must only ever accept tokens of the custom zone.
	token.ResetRegistry()

	// Get zone name.
	zone := config.GetAsString(CfgOptionSelfHostedZoneKey, DefaultSelfHostedZone)()
	switch zone {
	case "", "pblind1", "alpha2", "fallback1", "unittest":
		return fmt.Errorf("%w: zone name %q is reserved, set %s", ErrSelfHostedMisconfigured, zone, CfgOptionSelfHostedZoneKey)
	}

	// Get verifiers and tokens.
	verifiers := config.GetAsStringArray(CfgOptionSelfHostedVerifiersKey, nil)()
	tokens := config.GetAsStringArray(CfgOptionSelfHostedTokensKey, nil)()
	if len(verifiers) == 0 && len(tokens) == 0 {
		return fmt.Errorf(
			"%w: set %s (hubs) and/or %s (clients)",
			ErrSelfHostedMisconfigured,
			CfgOptionSelfHostedVerifiersKey,
			CfgOptionSelfHostedTokensKey,
		)
	}

	// Register the handler with everything we got: hubs only need verifiers,
	// clients need tokens. Both sides share the same handler implementation.
	sh, err := token.NewScrambleHandler(token.ScrambleOptions{
		Zone:             zone,
		Algorithm:        lhash.BLAKE2b_256,
		InitialVerifiers: verifiers,
		InitialTokens:    tokens,
	})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrSelfHostedMisconfigured, err)
	}
	if err := token.RegisterScrambleHandler(sh); err != nil {
		return err
	}

	// Switch to the custom zone.
	ExpandAndConnectZones = []string{zone}
	zonePermissions = map[string]terminal.Permission{
		zone: terminal.AddPermissions(terminal.MayExpand, terminal.MayConnect),
	}
	// Tokens are seeded from the config on every start and intentionally not
	// persisted to the database: the config is the single source of truth, so
	// rotating a credential is a config change on hub and client alike.
	persistentZones = nil

	switch {
	case len(tokens) == 0:
		log.Infof("spn/access: self-hosted zone %s: no tokens configured, running as hub/verifier node", zone)
	default:
		log.Infof("spn/access: self-hosted zone %s: %d token(s) configured", zone, len(tokens))
	}

	return nil
}
