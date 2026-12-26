# Self-Hosting Guide

Run your own private network with ai-need-port-help: all features unlocked, no
account server, no subscriptions, and only your tokens accepted.

The self-hosted network mode turns a group of hubs and clients into a fully
private network. Instead of blind-signature tokens issued by an account server,
the network uses a single custom zone with pre-shared scramble tokens:

- The operator generates token/verifier pairs and puts the **verifiers** into
  the config of every hub.
- Clients get one or more **tokens** in their config.
- Hubs hash-verify presented tokens against their verifiers. Tokens are never
  consumed by the protocol, so a single token is a permanent credential.

While the mode is enabled, all features are unlocked locally - the operator
decides what their network provides, not a billing server. The built-in Safing
zones are not registered, so the network is fully private: only holders of your
tokens can connect to your hubs.

This guide covers: client setup, running a hub as a cloud service or security
endpoint, and token rotation.

## 1. Generate credentials

Build and run the token-tool:

```sh
go build ./cmds/token-tool
./token-tool -n 3          # 3 pairs, config-snippet output
./token-tool -n 3 -json    # JSON output for scripting
```

Example output:

```
# Put the verifiers on your HUBS:
"spn/selfHosted/verifiers": ["7Gk...", "8Ht...", "9Jm..."]

# Put the tokens on your CLIENTS:
"spn/selfHosted/tokens": ["3Za...", "4Bc...", "5De..."]
```

A token/verifier pair is generated from cryptographic randomness
(`crypto/rand`); the verifier is the BLAKE2b-256 digest of the raw token. Hubs
only ever hold digests, so a stolen hub config does not leak usable tokens.

## 2. Configure a client

Edit `<dataDir>/config.json` (see your platform's data directory below) or use
the UI settings (SPN category):

```json
{
  "spn": {
    "use": true,
    "selfHosted": true,
    "selfHosted": {
      "zone": "mycorp",
      "tokens": ["3Za..."]
    }
  }
}
```

- `spn/selfHosted` — master switch. Applies to hubs and clients alike.
- `spn/selfHosted/zone` — name of your network. Must be identical on every
  hub and client. Must not be one of the built-in zone names
  (`pblind1`, `alpha2`, `fallback1`).
- `spn/selfHosted/tokens` — base58 tokens this client presents to hubs.

Restart the core after changing these options (they are marked
`RequiresRestart`). While the mode is on, no login is required and every
feature is unlocked.

## 3. Run a hub

A hub is the same binary (`cmds/hub`) with verifiers instead of tokens:

```json
{
  "spn": {
    "selfHosted": true,
    "selfHosted": {
      "zone": "mycorp",
      "verifiers": ["7Gk..."]
    }
  }
}
```

- Hubs need only verifiers; clients need only tokens. A node with both is
  valid (it verifies others and can connect onward).
- If no tokens are configured, the node logs that it runs as a
  hub/verifier node.

Run the hub on any server reachable by your clients:

```sh
./hub --addr 0.0.0.0:717
```

Cloud hosting (any provider, e.g. a cheap VPS): open the SPN port (default
717/tcp) in the provider firewall, run the hub under systemd or Docker, and
point clients at it. Because authentication is the pre-shared token, there is
no signup flow, no database of users, and nothing to leak - a hub knows only
that a presenter holds a valid token.

Security endpoint / travel setup: run one hub at home (or on a trusted VPS)
and route client traffic through it while on hostile networks; the SPN
encrypts client-hub traffic. For a full exit node, enable transit/exit
policies on the hub (`spn/transitHubPolicy`, `spn/exitHubPolicy`) — the same
policies as the Safing network, applied to your own hub.

## 4. Running against your own account server (optional)

If you want account-server features without the self-hosted network mode,
point the client at your own deployment:

```json
{
  "spn": {
    "accountServer": "https://accounts.example.com"
  }
}
```

The default is `https://api.account.safing.io`. In self-hosted network mode no
account server is contacted at all, so this option is usually left alone.

## 5. Rotating credentials

Rotation is a config change, no re-issue protocol:

1. Generate new pairs: `./token-tool -n 3`.
2. Distribute new tokens to clients (`spn/selfHosted/tokens`).
3. Remove the old verifier from hubs and add the new ones
   (`spn/selfHosted/verifiers`).
4. Restart cores. The old token stops verifying against the new verifier set.

Order matters for zero-downtime: add the new verifiers first, distribute
tokens, then remove the old verifier. Config is the single source of truth —
tokens are re-seeded from config on every start and never persisted to the
database.

## 6. Platform notes

- **Linux**: full support (nfqueue/eBPF interception, SPN, DNS).
- **Windows**: full support (WFP driver, SPN, DNS).
- **macOS**: the core builds and runs SPN/DNS/API, but packet interception is
  not implemented yet — see `docs/research/interception-platforms.md` for the
  Network Extension plan. Until then, a darwin core does not filter traffic.

## 7. Zero-logs checklist

The self-hosted mode isolates you from the Safing network, but the core still
contacts some external endpoints by default (update checks, intel downloads,
online-status probes). See `docs/research/branding-and-privacy-audit.md` for
the full contact-by-default inventory and how to disable each item.
