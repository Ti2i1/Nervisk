# SteadyNet · Project status

**0.1.0 alpha** · [Getting started](docs/QUICKSTART.md) · [Build instructions](README.md#build-from-source)

## Available

- 🟢 **Continuous monitoring** — Scheduled target polling, passive neighbor refresh, opt-in LAN echo checks, gateway, DNS and HTTPS checks.
- 🔵 **Desktop and service** — Windows and Linux, Wails 2, local browser access and a shared English console with light and dark themes.
- 🟣 **Telemetry** — Interface counters, seven-day sensor trends, ICMP jitter, optics, power, cooling and selected Cisco profiles.
- 🟠 **Operations** — LLDP/CDP matching, availability reports, maintenance, alarms, flow analysis, syslog, SNMPv1/v2c traps and exports.
- 🟦 **Integrations** — Separate device API with scoped keys, sender availability, sensor trends and on-demand AI analysis of aggregate status.

## Open work

- Validate the device API on physical ESP32 hardware and verify the selected AI provider with a user-approved test snapshot.
- Validate device profiles on physical switches and measure long-running resource use at larger sites.
- Expand vendor coverage, notification routing, escalation and SNMPv3 trap support.
- Evaluate configuration history and device management workflows.
- Repeat native desktop checks on physical ARM64 hardware.

## Implementation

`internal/core` defines the shared data model. `internal/collector` polls individual targets. `internal/watch` maintains the LAN and connection checks. `internal/monitor` coordinates measurements, alarm transitions and history. `internal/storage` owns SQLite persistence. `internal/integration` handles the device listener and manual AI analysis. The desktop bridge and local HTTP service share the Svelte client in `frontend/src`.

Results from simulated devices demonstrate workflows. Use measurements from your network for operational decisions.
