# Branding & Privacy Audit

Read-only audit of trademark exposure and default external network contacts.
Counts are lower bounds (searches hit the result cap in `base/` and
`desktop/`).

## 1. Rebranding inventory

| Term | Non-md files (excl. worktree) | Go base/ | Go cmds/ | desktop |
|---|---|---|---|---|
| Portmaster | 307 files | 190+ matches / 80+ files | 138 lines / 25 files | 189+ lines / 60+ files |
| Safing | 83 files | (same match set) | (same) | (same) |
| Gate17 | 2 files | 0 | 0 | 0 |

### Go hot spots (user-facing strings)

- `cmds/portmaster-core/main.go:81,84,87` — `info.Set("Portmaster", …)`,
  metrics namespace, User-Agent. **Start here.**
- `cmds/portmaster-core/main.go:24` — cobra `Use: "portmaster-core"` (binary
  name).
- `cmds/portmaster-core/recover_linux.go:18` — CLI help text.
- `service/configure/updates.go:8-9` — update index names.
- `base/api/authentication.go:22` — cookie `Portmaster-API-Token`
  (identifier; keep or migrate atomically).
- `base/api/endpoints_meta.go:98,114,136`, `authentication.go:223` —
  `realm="Portmaster API"`.
- `base/notifications/module.go:102`, `config.go:17` — notifications.
- `service/core/api.go:42-55`, `service/control/api.go:28-51`,
  `pause.go:233-235`, `service/compat/notify.go:41,47`,
  `service/resolver/main.go:224`, `service/netenv/online-status.go:236-240`,
  `service/nameserver/module.go:244`, `service/status/notifications.go:45`,
  `service/interop/*` — display strings and safing.io links.

### Identifiers to KEEP (on-disk / wire IDs users already have)

Windows service registry key `PortmasterCore`, systemd unit `portmaster`,
config annotation keys (`safing/portbase:...`), the Go module path
(`github.com/safing/portmaster`), database/data directory names, cookie name
(keep or migrate both sides atomically).

### Desktop hot spots

`index.html` title, navigation titles (`navigation.ts/html`),
support-page text, i18n `helptexts.yaml`, Tauri `productName`/window/tray
titles, Chrome extension display name, `angular.json` build identifiers.

### Minimal safe rebranding path

1. Keep all on-disk/wire IDs (registry key, systemd unit, module path,
   annotation keys, data dirs).
2. Add one display-name constant in `base/info`; route `info.Set`,
   User-Agent, realms, notification/API titles through it.
3. Replace user-facing strings at the Go locations above; leave identifiers.
4. Desktop: titles, navigation, support text, help texts, Tauri product name.
5. Replace every `safing.io` URL and the built-in Safing update-signing keys
   — a rebranded build pulling Safing-signed updates still depends on Safing
   infrastructure.
6. Rename binaries only at packaging (output name); keep cobra `Use` and
   service names until a migration step exists.

## 2. Zero-logs audit: default external contacts

No telemetry, crash-reporting, Sentry, or NTP code found. The problem is
contact-by-default endpoints:

| # | Contact | Where | Config | Default | Verdict |
|---|---|---|---|---|---|
| 1 | Binary update index `https://updates.safing.io/stable.v3.json` | `service/configure/updates.go:11` | `AutoCheck` | **true** | contact-by-default |
| 2 | Intel/SPN-map index + artifact download | `service/configure/updates.go:24`, `service/updates/downloader.go:225` | `AutoCheck/AutoDownload/AutoApply` | **all true** | contact-by-default, silent download |
| 3 | User-Agent `Portmaster Core (GOOS GOARCH)` on 1-2 | `cmds/portmaster-core/main.go:87` | — | hardcoded | metadata leak |
| 4 | Online-status DNS probe `online-check.safing.io` | `service/netenv/online-status.go:43` | exported `DNSTestDomain` | hardcoded | contact-by-default |
| 5 | Captive-portal HTTP GET `http://192.0.2.1/` | `online-status.go:37` | `PortalTestURL` | hardcoded | contact-by-default (low) |
| 6 | Traceroute to `1.1.1.1` for location | `service/netenv/location.go:30` | none | hardcoded | contact-by-default |
| 7 | Default DoT resolvers Cloudflare/Quad9 | `service/resolver/config.go:33,143` | `dns/nameservers` | third-party | all DNS to a third party |
| 8 | Account server `api.account.safing.io` | `spn/access/client.go:20` | `spn/accountServer` | login-only | opt-in |
| 9 | SPN hubs | `spn/conf/mode.go:28` | login-gated | off unless login | opt-in |
| 10 | Notification links to safing.io | `service/compat/notify.go:41` etc. | — | click-only | trademark exposure |
| 11 | Prometheus push / Apprise webhooks | `base/metrics/config.go:42`, `base/apprise` | flags/URLs | empty | opt-in |

To meet the zero-logs promise: every default URL must be self-hosted or
user-configured with **no network activity until configured**; the
online-check domain must be user-settable; update indexes and signing keys
must be replaced together (self-hosted `cmds/updatemgr`).

Unverified: exact location of the 2 `Gate17` hits; default state of
filter-list downloads (`service/intel/filterlists/`); `spn/patrol/domains.go`
contents; logos/image assets.
