# Packet Interception: Linux, Windows, and the macOS Plan

How the enforcement layer works today and what it takes to port it to macOS.
All citations from this tree. macOS rows marked [inference] were not verified
against current Apple documentation; entitlement policy changes often.

## Linux

**nfqueue is the enforcement path; eBPF is auxiliary only.** Both start
unconditionally in `startInterception`
(`service/firewall/interception/interception_linux.go:15`):

- nfqueue + iptables (go-iptables): all verdicts, reroutes, drops
  (`nfqueue_linux.go:403`).
- eBPF connection listener: informational packets for new connections
  (`ebpf/connection_listener/`).
- eBPF bandwidth monitor: `BandwidthUpdate` every 1s (`ebpf/bandwidth/`).

Queues: v4-out 17040, v4-in 17140, v6-out 17060, v6-in 17160
(`nfqueue_linux.go:417`). Verdict = accept + mark; the filter chain enforces:

| Mark | Meaning | Action |
|---|---|---|
| 0 | no verdict | DROP |
| 1700/1701/1702 | accept / block / drop | RETURN / REJECT / DROP |
| 1709-1712 | permanent verdicts | saved to conntrack connmark |
| 1799 | RerouteToNameserver | DNAT to 127.0.0.17:53 |
| 1717 | RerouteToTunnel | DNAT to port 717 |
| 1719 | RerouteToSplitTun | DNAT to port 719 |

Permanent verdicts live in conntrack, not Go. Startup flushes conntrack and
disconnects existing connections (TODO noted in code). Rules use
`--queue-bypass` so packets pass unchecked if userspace dies. No kernel-version
floor is stated in-repo; practical floor is set by the CO-RE eBPF programs.

## Windows

- Driver: WFP callout driver written in **Rust** (`windows_kext/driver/`).
  Outbound first packets are pended at the ALE authorize-connect layer while
  Portmaster decides — `connect()` blocks until the verdict. Inbound handled
  at the packet layer (absorbed, reinjected).
- IPC: **not a named pipe** — `CreateFile` on a device object, overlapped I/O
  (`windows_kext/kextinterface/kext.go:196`). Framing `[infoType uint8][size
  uint32][payload]`; types: log line, connection v4/v6, connection end,
  bandwidth stats. PID attribution comes from the driver.
- Verdicts: Undecided 0 … RerouteToNameserver 8, RerouteToTunnel 9,
  RerouteToSplitTun 11 (`kextinterface/command.go`).
- Two driver generations selected at runtime (`interception_windows.go:18`):
  v1 (`windowskext/`) and v2 (`windowskext2/`).
- Install: service control manager, `SERVICE_KERNEL_DRIVER` — requires
  Administrator; the core service runs elevated. The `.sys` is a downloadable
  binary artifact fetched by the updater (amd64 only).
- `windows_core_dll/` is not enforcement: it is an ETW trace session that
  attributes DNS queries to PIDs.

## The Go contract a new platform must implement

There is **no exported interception interface**. Selection is by build tag. A
darwin implementation is `interception_darwin.go` in package `interception`
supplying four unexported functions:

```go
func startInterception(packets chan packet.Packet) error   // interception_linux.go:15
func stopInterception() error                              // :36
func ResetVerdictOfAllConnections() error                  // :41
func UpdateVerdictOfConnection(conn *network.Connection) error // :46
```

The real interface is `packet.Packet` (`service/network/packet/packet.go:231`):
`Accept/Block/Drop/PermanentAccept/PermanentBlock/PermanentDrop/
RerouteToNameserver/RerouteToTunnel/RerouteToSplitTun`, plus info, direction,
payload, and address-matching methods. `packet.Base` is the embeddable
starting point (as used by `nfq/packet.go` and `windowskext2/packet.go`).
`packet.Info` must be populated including **PID** for per-process rules.

Shared sinks: `interception.Packets` (chan, cap 1000) and
`interception.BandwidthUpdates` (`module.go:47-50`). `EmergencyStop(timeout)`
must be honored — OS integration may hold connections waiting for a verdict
that never comes.

Adjacent darwin gaps: `service/network/proc/findpid.go` (no darwin
equivalent), the loopback alias resolver at 127.0.0.17, DNS-monitor PID
source, network-change watchers.

## macOS options

| | A. NE content filter (`NEFilterDataProvider`) | B. utun transparent proxy | C. BPF/pf divert |
|---|---|---|---|
| Verdict mapping | good (per-flow allow/drop) | full byte control | full |
| Packaging | System Extension, Developer ID + notarization | NE packet tunnel (same entitlement family) | needs root |
| Entitlement | `com.apple.developer.networking.networkextension` — restricted, Apple approval | same family | none |
| UX | GUI approval prompts, no silent headless install outside MDM | one VPN-config approval | none if root |
| Process attribution | **provided** (flow source audit token) | hard (correlate 5-tuples) | hard, race-prone |
| UDP / IPv6 | supported | supported | supported |
| Reroutes (DNS/tunnel/splittun) | **not native** (no NAT) | native | native (pf divert deprecated — not viable) |

### Recommendation: A — Network Extension content filter in a System Extension

The only approach giving per-connection verdicts with PID attribution without
owning a userspace network stack, and the only sanctioned filter on current
macOS.

Gaps to close: reroutes (RerouteToNameserver/Tunnel/SplitTun need in-flow
rewriting or companion providers), Block→Drop collapse, a provider-side
permanent-verdict cache, the darwin process layer, packaging (notarized
System Extension + GUI app to activate it), and `EmergencyStop` crash safety.

Effort (one experienced macOS+Go engineer, [inference]): **~3-5 months to
parity minus reroutes; +1-2 months for reroutes.** Blockers in order: (1)
Apple Network Extension entitlement (paid account + approval), (2) GUI
approval requirement, (3) no DNAT primitive, (4) no darwin process-socket
layer.

Fallback if the entitlement is unavailable: leave interception disabled and
surface it loudly, or run a local DNS/SOCKS proxy mode without system-wide
enforcement — a material downgrade that should be stated, not implied.
