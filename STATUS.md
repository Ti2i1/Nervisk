# Nervisk · Feature matrix

[Quick start](docs/QUICKSTART.md) · [Architecture](docs/foundation/DECISIONS.md) · [Baseline](docs/foundation/BASELINE.md) · [Resource profiles](docs/foundation/PROFILES.md)

This page describes the 0.2 development line. **Ready** means a specific path has automated or recorded local evidence. **Partial** means only part of the stated scope exists. **Unverified** identifies a deployment or hardware claim that needs independent testing.

## Current implementation

| Area | State | Evidence and limits |
| --- | --- | --- |
| Local collection and periodic checks | 🟢 Ready | Local counters, passive neighbors, opt-in gateway, DNS and HTTPS checks. See `internal/watch` and `internal/collector`. |
| Scheduler | 🟢 Ready | A deadline queue, fixed workers, admission limits, backoff, timeout and shutdown tests in `internal/monitor`. |
| Configuration and database ownership | 🟢 Ready | OS locks reject a second process. Schema upgrades, failed migrations and verified backup and restore run against isolated files in `internal/storage`. |
| Historical measurements | 🟢 Ready | Weighted hourly port aggregates, sensor bins, hourly availability and type-specific retention. The chart UI still offers a subset of the API ranges. |
| Flow receivers | 🟢 Ready | Synthetic NetFlow v5/v9, IPFIX and sFlow v5 coverage. The most recent hour can be restored. Older summaries retain totals by exporter. A hard stop can lose unflushed records. |
| Discovery and inventory | 🟡 Partial | Private IPv4 discovery on a selected local segment up to /24. No comprehensive IPv6 discovery, VLAN, MAC, ARP or routing table inventory. |
| Device and service checks | 🟡 Partial | ICMP, HTTP(S), TCP, SNMP v1/v2c/v3 and connectivity checks. Per-target DNS, SSH, WMI, Redfish and IPMI remain open. |
| Profiles, topology and sensors | 🟡 Partial | Configured links, LLDP/CDP reconciliation, port counters, selected hardware, optical and PoE sensors. Vendor and physical coverage varies. |
| Operations and reporting | 🟡 Partial | Syslog, v1/v2c traps, maintenance, availability, alarms and audit records. SNMPv3 traps, correlation, notification routing, SLA and capacity reports remain open. |
| Desktop, service and management | 🟡 Partial | One owner serves the Wails client, CLI and optional browser. A real daemon lifecycle test verifies shared state, backup, recovery and browser reconnect. Platform installation and long-running sessions still need field validation. |
| Device API and external AI | 🟡 Partial | Separate sender and status keys. Optional provider requests use a reviewed summary. No hardware or provider credentials are needed for tests. |
| Configuration management | ⚪ Missing | Terminal, backups of device configurations, diffs, approval and rollback. Device monitoring stays read-only. |
| Streaming and distributed collection | ⚪ Missing | gNMI, streaming adapters, independent site collectors, plugin SDK and delegated device management. |
| Infrastructure adapters | ⚪ Missing | Proxmox, Docker, VMware and Hyper-V. |
| Continuous integration | 🟢 Ready | [Windows x64, Linux x64 and Linux ARM64](https://github.com/Ti2i1/SteadyNet/actions/workflows/foundation.yml) run the Go tests and build the desktop. Windows ARM64 is cross-compiled. Linux x64 also runs the race detector, fuzz smoke tests and Chromium. |
| Hardware and endurance | 🔵 Unverified | Physical ESP32, SFPs, switches, 4 GB ARM boards, native ARM64 desktop behavior and sustained high-rate exporters require testing. A cross-build is compile evidence only. |

## Ordered backlog

1. **Package and validate the shared service.** Test the installed desktop and the service supervisor on supported operating systems. Add restart and upgrade drills on small machines.
2. **Verification and releases.** Extend the [five measured scenarios](docs/foundation/RESULTS.md) to multiple clients and longer exporter bursts. Validate the system-wide RAM budget on physical 4 GB hardware.
3. **Secure integrations.** Add replay protection, sender timestamps, optional client certificates and role boundaries. Require explicit scopes for multi-site access.
4. **Protocol coverage.** Validate device profiles on hardware before expanding discovery and adding new collectors. Preserve unknown readings across outages.
5. **Operations and automation.** Build on event correlation, SLA, notifications and audit trails. Require a preview, authorization, approval and recovery plan before device writes.

The [changelog](CHANGELOG.md) distinguishes checked-in changes from published releases.
