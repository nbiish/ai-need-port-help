# AI Configuration Assistant — Research & Design

The assistant lets users reconfigure their security posture through a chat
that asks clarifying questions, applies minimum-privilege changes, and
verifies them — assuming most users don't have the expertise to do it
manually. This document is the design foundation: the root cause of the
original problem, the conversation flow, integration points, provider
abstraction, and the risk model.

## 1. Root cause: why SSH Mac → Windows fails unless Portmaster is stopped

1. **`filter/blockInbound` defaults to `true`** (`service/profile/config.go:580`)
   — "Force Block Incoming Connections". Enforcement happens in
   `checkConnectionType` (`service/firewall/master.go:274-280`), which runs
   **before** rule evaluation (`checkEndpointLists`). A Force Block cannot be
   overruled by any rule (explicit in the option description, `config.go:578`).
2. The Mac's SYN to TCP/22 is silently **dropped** (not rejected with RST,
   `master.go:279`) — so SSH just times out, which is why the only working
   remedy appeared to be stopping Portmaster entirely.
3. Unattributed inbound connections land in the `_unsolicited` "Network Noise"
   profile (`service/profile/special.go:22`), which sets no overrides, so it
   inherits the global `filter/blockInbound = true`. (If sshd is running and
   attribution succeeds, the sshd app profile is the effective layer — same
   default.)

The fix, exactly: (a) set `filter/blockInbound = false` globally or on the
profile layer that is actually matching, and (b) add
`+ <subnet> tcp/22` to `filter/serviceEndpoints` (Incoming Rules). The UI
itself ships `"+ * tcp/22"` as a canned "Allow SSH" quick-setting
(`config.go:383`), but `+ *` (any source) is broader than a home-lab needs —
the assistant should default to the LAN subnet.

## 2. Conversation flow ("I need to SSH into my Windows box from my Mac")

Each question maps to a config field, mirroring the firewall's own decider
order (`master.go`):

1. **Target**: which subnet/IP may connect? Propose detected LAN subnets
   (`service/netenv`); default `+ 192.168.x.0/24 tcp/22`. Never default to
   `+ *` or `+ Internet`.
2. **Direction & port**: confirm incoming (Mac initiates) on TCP/22 → rule
   goes to `filter/serviceEndpoints` (Incoming), not `filter/endpoints`
   (Outgoing). A classic non-expert mistake to prevent.
3. **Scope**: 1 hour / until reboot / permanently. Temporary grants write the
   rule and schedule an auto-revert; the lease must be crash-safe (re-checked
   from the database on startup).
4. **Network trust**: home LAN vs café. On untrusted networks, narrow to the
   single Mac IP.
5. **Risk explanation**: (a) disabling `blockInbound` reopens *all* inbound
   unless a compensating `- *` is appended below the allow (the pattern the
   built-in special profiles use, `special.go:194`); (b) `Drop` is silent —
   the user saw timeouts, not refusals.
6. **Confirm**: show the dry-run preview (exact profile diff, rendered rules,
   target layer). Human applies.
7. **Apply**: write; re-read the profile back and display the merged
   effective config (verify by read-back, not exit code).
8. **Verify**: subscribe to connection records; look for inbound TCP/22 with
   verdict `Accepted` and the deciding key `filter/serviceEndpoints`. If
   still dropped, use `LayeredProfile.GetProfileSource` to report **which
   layer still sets the block** (first layer wins, so a global write can be
   shadowed by a profile layer).
9. **Rollback**: one-click revert to the step-6 snapshot; automatic for
   temporary grants.

## 3. Integration points

1. **`service/assistant/` module (recommended).** Same `mgr` module pattern
   as every subsystem (`service/profile/module.go`, `service/firewall/module.go`).
   Register config options via `base/config`, expose the chat via
   `base/api.RegisterEndpoint` like `service/profile/api.go`, front it in the
   UI through the existing plugin surface (`/ui/modules/{name}/`). All logic
   in Go; deterministic decision code, not model output.
2. **MCP server (`cmds/assistant-mcp/`)** for external agents: curated tools
   (`get_config`, `dry_run_rule_change`, `apply_profile_change`,
   `list_connections`, `get_network_state`), each mutating tool requiring a
   confirmation token minted by the dry-run step. No MCP support exists in
   the repo today; this is a new binary next to `cmds/hub`.
3. **UI plugin alone** — weakest; logic still needs the API. Use only as the
   chat front-end on top of (1).

Key constraint: the local API binds `127.0.0.1:817` and the WebSocket needs
`PermitAdmin`, so the assistant runs **on the host it configures**. See
`config-api-map.md` §5 for the privilege boundary and the needed
scoped-role design gap.

## 4. Provider abstraction (zero data retention)

```go
// service/assistant/provider
type Provider interface {
    Chat(ctx context.Context, req ChatRequest) (ChatResponse, error)
}
type ChatRequest struct {
    System  string
    History []Message
    Tools   []ToolSchema // structured tool-calling, never free-text commands
}
```

Implementations: `openai.go` (covers all OpenAI-compatible endpoints/gateways),
`anthropic.go`, `ollama.go` (local-first default). Selection via config:
`assistant/provider`, `assistant/model`, `assistant/endpoint` (empty = local).

Zero-log requirements:
- **Local-first default**; remote providers strictly opt-in with a one-time
  confirmation naming the endpoint.
- **No telemetry** — the codebase has none today; the assistant must not add
  update checks, usage counters, or any outbound call beyond the chosen
  provider.
- **Logs must not contain network metadata**: never log IPs, domains, app
  paths, or rule contents; log event types and profile IDs only.
- **Secrets**: provider API keys via the platform secrets mechanism, marked
  `Sensitive: true` like `core/apiKeys`.
- **Transcripts** stay local, user-purgeable, never uploaded.

## 5. Risk model & mandatory gates

| Risk | Mitigation |
|---|---|
| Prompt injection via app names/profile fields (attacker-influenceable strings: process paths, domains, profile names) | Treat all profile/network fields as untrusted data; never feed raw records into the system prompt; decisions live in deterministic Go code, not model output |
| Over-broad rules (the shipped quick-settings themselves include `+ Internet`, `+ *`) | Rule-width linter in Go: reject `+ Internet`, `+ *`, `/0` CIDRs and masks shorter than /24 without a second explicit confirmation; auto-append `- *` whenever `blockInbound` is turned off |
| Hallucinated config keys | All writes go through `config.SetConfigOption` (registry-validated); build tool schemas programmatically from the live registry so the model only ever sees valid keys; validate rule strings with the endpoints parser before preview |
| Layer confusion (`blockInbound` may be set at app/`_unsolicited`/global; first layer wins) | Dry-run resolves the effective value through the layered profile and names the winning layer; post-apply read-back |
| Silent drops (Drop, not RST) | Verify step queries connection records and reports the deciding option key |

**Mandatory gates for every mutation**: (1) schema-validating tool calls —
fixed tool set, typed args, no raw config from the model; (2) dry-run preview
of the exact diff; (3) human confirmation; (4) key allowlist — the assistant
may only touch `filter/serviceEndpoints`, `filter/blockInbound`,
`filter/blockLAN`, `filter/defaultAction`, `filter/endpoints` on non-internal
profiles; internal profiles and signed artifacts are out of bounds;
(5) atomic writes with snapshot + one-click rollback.
