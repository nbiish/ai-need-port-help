# Config & API Map (for the AI assistant)

Exact technical map of how the core exposes and enforces configuration, as
investigated from source (file:line citations from this tree). This is the
foundation for the LLM-driven configuration assistant ("vpm/spm" CPM chat).

## 1. Local API

- One gorilla/mux HTTP server owned by the API module (`base/api/router.go:55`).
- Default listen address `127.0.0.1:817` (`service/core/base/module.go:12`).
  Overridable via `core/listenAddress` (`base/api/config.go:11`) or
  `--api-address` flag.
- Three handler families:
  1. Action endpoints under `/api/v1/{endpointPath}`
     (`base/api/endpoints.go:144-149`). GET/HEAD = read, POST/PUT/DELETE =
     write (`base/api/authentication.go:527`).
  2. Database WebSocket at `/api/database/v1` (`base/api/database.go:45`) —
     the main read/write channel for config and profiles.
  3. Static UI assets at `/` and `/ui/modules/{name}/` (`service/ui/serve.go:20`).

### Key action endpoints

- `GET /api/v1/config/options` (PermitAnyone): all registered option metadata.
- `GET /api/v1/endpoints` (PermitAnyone): all registered endpoints.
- `GET /api/v1/auth/permissions`: caller's `{Read, Write, ReadRole, WriteRole}`.
- `POST /api/v1/profile/merge` (PermitUser): merge profiles.
- `POST /api/v1/ui/reload` (PermitUser).
- Dump all with `portmaster-core --export-api-endpoints`.

### WebSocket database protocol

Binary frames, pipe-separated: `OpID|Type|Key|Data` (client parse
`base/api/client/message.go:27`; server dispatch `base/api/database.go:200`).

- `OpID|get|key` → `OpID|ok|key|data`
- `OpID|query|query` → many `ok` frames, then `done`
- `OpID|sub|query` → `upd`/`new`/`del` frames (subscriptions)
- `OpID|qsub|query` = query + subscribe
- `OpID|create|key|data` / `OpID|update|key|data` / `OpID|insert|key|data` /
  `OpID|delete|key`
- `OpID|cancel`

Data payloads are DSD-formatted records; for JSON the leading byte is 74
(`dsd.JSON`). Reads include a `_meta` object with the record key.

### Record keys

- Config options: `config:<optionKey>` (`base/config/database.go:124`).
- Profiles: `core:profiles/<source>/<id>` (`service/profile/database.go:16`).
- `api:<endpointPath>` bridges record gets/puts to REST (`base/api/api_bridge.go`).

## 2. Config object model

- Options are keyed `category/sub/key` (e.g. `spn/selfHosted`),
  registered globally before config load (`base/config/registry.go:64`).
- Required fields: `Name`, `Key`, `Description`, non-zero `OptType`, valid
  `DefaultValue` (nil fails registration validation). **Every new option
  needs an explicit `DefaultValue`** — nil kills module start.
- Types: `OptTypeString=1`, `OptTypeStringArray=2`, `OptTypeInt=3`,
  `OptTypeBool=4` (`base/config/option.go:21`).
- Expertise levels (display-only): user=0, expert=1, developer=2
  (`base/config/expertise.go:16`), selected by `core/expertiseLevel`.
- Release levels: stable=0, beta=1, experimental=2 (`base/config/release.go:14`).
- Value precedence: user value > runtime default > registered `DefaultValue`.
- Persistence: `<dataDir>/config.json`, hierarchical JSON of user-set values
  only, mode 0600 (`base/config/persistence.go:64`). **No file watcher** —
  editing the file requires a core restart and can be overwritten by a
  later live change.
- Annotations:
  - `safing/portbase:config:requires` — UI hint only, not enforced on write
    (`base/config/option.go:111`).
  - `safing/portbase:options:restart-pending` — set when a `RequiresRestart`
    option changed.
  - `safing/portmaster:settable-per-app` — option may live in a profile's
    Config map.

## 3. Profile & rule model

- Profile record (`service/profile/profile.go:41`): `ID`, `Source`
  (local/special), `Name`, `PresentationPath`, `Fingerprints`, `Config`
  (nested map, same slash keys), `Internal`.
- Apps are matched by **fingerprints** (`service/profile/fingerprint.go:60`):
  `{Type, Key, Operation, Value}` — types tag/cmdline/env/path, operations
  equals/prefix/regex. Scoring: tag 50000 > cmdline 40000 > env 30000 >
  path 20000/10000; equals 3000 > prefix 2000 > regex 1000 (`:14-54`).
- Effective per-app value = profile Config → global config → registered
  default (`service/profile/profile-layered.go:16-55`). Only local profiles
  are layers today.
- **Rules**: outgoing = `filter/endpoints`, incoming = `filter/serviceEndpoints`
  (`service/profile/config.go:61-67`). Syntax: `<verdict> <entity> <protocol/port>`,
  e.g. `+ <LAN-SUBNET>/24 tcp/22`, verdicts `+`/`-`, optional `!` to invert.
  Entities: IP, CIDR, `Localhost`, `LAN`, `Internet`, domain forms
  (`example.com`, `.example.com`), `country US`, `AS123`, filter list
  `L:MAL`, `*`. Protocol/port: `6/80`, `TCP/HTTP`, `TCP/1-1024`, `*`.
- Evaluation is top-to-bottom, first match decides
  (`service/profile/endpoints/endpoints.go:91`).
- Inbound connections that can't be attributed to a process land in the
  `_unsolicited` ("Network Noise") special profile
  (`service/profile/special.go:22`).
- Example rule set for "allow inbound SSH from my home subnet, block the rest":

```json
{
  "filter": {
    "blockInbound": false,
    "serviceEndpoints": ["+ <LAN-SUBNET>/24 tcp/22", "- *"]
  }
}
```

## 4. Applying changes

1. **WebSocket write to `config:<key>`** — live unless `RequiresRestart`.
   Fires `EventConfigChange`; saves `config.json`.
2. **WebSocket write to `core:profiles/local/<id>`** — live, no restart,
   re-validated by the PrePut hook.
3. **Action endpoints** (`/api/v1/...`) — live.
4. **Edit `config.json`** — needs restart; may be overwritten by live writes.
5. Direct database writes — unsupported, don't.

## 5. Privilege boundary

- `portmaster-core` is one process hosting API + config + firewall; it runs
  with the privileges needed for packet interception.
- The desktop UI is static assets served by the same server; it reaches the
  core only through this API.
- Permission levels: `PermitAnyone` < `PermitUser` < `PermitAdmin` <
  `PermitSelf` (`base/api/authentication.go:44`). Unauthenticated = Anyone.
- **The WebSocket database API requires `PermitAdmin` for read and write**
  (`base/api/database.go:40`). A user-level API key is rejected.
- API keys live in `core/apiKeys` (`base/api/config.go:64`), format:
  `<key>?read=<anyone|user|admin>&write=<anyone|user|admin>&expires=<RFC3339>`,
  sent as `Authorization: Bearer <key>`. Stored plaintext in config.json
  (option is `Sensitive: true`).
- The UI authenticates by session cookie (`Portmaster-API-Token`) or, more
  interestingly, **process-based auth**: the firewall module's authenticator
  resolves the calling local process and grants `PermitSelf` if its path is
  under the install directory or in `allowedClients`
  (`service/firewall/api.go:59-123`).
- `core/devMode: true` grants everyone `PermitSelf`.

### What a non-privileged AI helper needs

1. Reach `127.0.0.1:817` on the same host (default bind).
2. An operator-created `core/apiKeys` entry with `read=admin&write=admin`
   (needed for the WebSocket). Nothing more privileged is required.
3. Reading option metadata (`/api/v1/config/options`, `/api/v1/endpoints`)
   needs no credential.

### Design gap found

There is **no scoped role between user and admin**, and the config/profile
write path is admin-only. A helper holding an admin key is equivalent to the
core operator. A safer design (needed for the AI assistant) is to add
narrowly-scoped action endpoints — an explicit allowlist of config keys and
profile fields — at `PermitUser`, which the existing key format already
supports. This is the first thing to build for the assistant module.

## 6. Assistant change-safety rules

- Validate against `ValidationRegex`/`PossibleValues`/`OptType` before writing;
  the core re-validates and returns the error.
- Send only the `Value` field on a config record update.
- Omit/null `Value` or delete the record to reset to default.
- Never log or echo `Sensitive` options.
- Check `RequiresRestart` and the restart-pending annotation after a write.
- Read the record back after every write.

## 7. Key cheat-sheet

| Area | Keys |
|---|---|
| Core | `core/listenAddress`, `core/apiKeys`, `core/devMode`, `core/log/level`, `core/expertiseLevel`, `core/releaseLevel` |
| Filtering | `filter/enable`, `filter/defaultAction`, `filter/blockInternet`, `filter/blockLAN`, `filter/blockLocal`, `filter/blockP2P`, `filter/blockInbound`, `filter/endpoints`, `filter/serviceEndpoints`, `filter/lists`, `filter/preventBypassing`, `filter/disableAutoPermit` |
| DNS | `filter/dnsQueryInterception`, `filter/removeOutOfScopeDNS`, `filter/removeBlockedDNS`, `filter/includeSubdomains`, `filter/includeCNAMEs`, `filter/domainHeuristics` |
| History | `history/enable`, `history/keep` |
| SPN | `spn/use`, `spn/usagePolicy`, `spn/routingAlgorithm`, `spn/transitHubPolicy`, `spn/exitHubPolicy`, `spn/selfHosted`, `spn/selfHosted/zone`, `spn/selfHosted/verifiers`, `spn/selfHosted/tokens`, `spn/accountServer` |
| Split tunnel | `splittun/use`, `splittun/networkInterface`, `splittun/usagePolicy` |
