<p align="center">
  <img src="frontend/public/mark.png" width="100" alt="">
</p>
<h1 align="center">Nervisk</h1>
<p align="center"><b>Local network monitoring for Windows and Linux</b></p>

<p align="center">
  <a href="https://github.com/Ti2i1/Nervisk/actions/workflows/foundation.yml"><img alt="Foundation checks" src="https://github.com/Ti2i1/Nervisk/actions/workflows/foundation.yml/badge.svg?branch=main"></a>
  <a href="STATUS.md"><img alt="0.2.0 development" src="https://img.shields.io/badge/0.2.0-foundation-2563eb"></a>
  <a href="docs/foundation/PROFILES.md"><img alt="Local first" src="https://img.shields.io/badge/data-local%20SQLite-00a5bf"></a>
  <a href="docs/INTEGRATIONS.md"><img alt="Optional device API" src="https://img.shields.io/badge/device%20API-optional-0caf80"></a>
  <a href="LICENSE"><img alt="MIT License" src="https://img.shields.io/badge/license-MIT-334155"></a>
</p>

**Nervisk** monitors your network from one local service. See which device stopped responding, how traffic changed on a switch port and whether an outage affects the gateway, DNS or Internet access. The desktop app, browser and CLI share the same data. You can monitor a LAN offline without a cloud account.

[Quick start](docs/QUICKSTART.md) · [Build](#build-from-source) · [Service and CLI](docs/MANAGEMENT.md) · [Resource profiles](docs/foundation/PROFILES.md) · [Feature matrix](STATUS.md) · [Changelog](CHANGELOG.md) · [Contributing](CONTRIBUTING.md) · [0.1 archive](https://github.com/Ti2i1/Nervisk/releases/tag/v0.1.0-alpha)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/overview-dark.png">
  <img src="docs/overview.png" width="100%" alt="Nervisk dashboard with simulated port traffic, a nine-device topology, two alarms and port utilization">
</picture>

<p align="center"><a href="docs/overview.png">Light theme</a> · <a href="docs/overview-dark.png">Dark theme</a> · <a href="docs/network-watch.png">Network watch</a> · <a href="docs/flows.png">Flows</a> · <a href="docs/integrations.png">Integrations</a></p>

> [!IMPORTANT]
> **0.2 is in development.** Nervisk keeps the original SteadyNet executable names, data directory and credential entries for compatibility. Back up the entire closed data directory and the OS credential store before upgrading. Database upgrades are transactional. An older executable cannot open the newer schema.

## Foundation changes

| Area | What changed on `main` |
| --- | --- |
| 🟢 Shared service | The desktop, browser and CLI share one collector. Close every window and polling continues. Reopen the console to reconnect. |
| 🔵 Polling | Up to 1,000 configured targets, 1–32 workers, one outstanding check per device, deadlines and retry backoff. |
| 🟢 Reliability | One database owner per file, consistent online backup and restore support in the storage layer, a low-disk reserve and authenticated service health. |
| 🟣 History | Seven days of raw port data and 30 days of total history by default. Older readings use hourly weighted averages. |
| 🟠 Flows | Recent rankings survive restarts. The standard profile retains per-exporter minute totals for 24 hours. Packet payloads are never archived. |

The admission ceiling is not a hardware rating. In a 16-second Windows simulation with 1,000 targets, inventory JSON p95 fell from 348 to 16 ms and peak goroutines from 1,009 to 20. Polling delay p95 rose from 7 to 11 ms. [Compare all five scenarios and their limits](docs/foundation/RESULTS.md) or run `python tests/load.py`. The [architecture decisions](docs/foundation/DECISIONS.md) explain the choice of Go, Wails, Svelte and SQLite.

## Start monitoring

1. Keep `SteadyNet`, `steadynetd` and `steadyctl` together. Open Nervisk by running `SteadyNet.exe` on Windows or `./SteadyNet` on Linux. The first session opens a simulated network. Select a port and drag across its graph to zoom.
2. Select **Live network** in the top bar. Open **Network watch**, choose an authorized local adapter and scan interval, and select **Start checks**.
3. Choose **Add target** beside a discovered host to give it a name and a dedicated check. Open **Devices** for sensors, maintenance and individual thresholds.

| View | What it shows |
| --- | --- |
| 🟢 **Network watch** | Local neighbors, last replies, missed checks, gateway latency, DNS and HTTPS status |
| 🔵 **Devices & discovery** | ICMP, HTTP(S), TCP and SNMP monitoring, LLDP/CDP reports, CPU, memory, temperature, optics and PoE |
| 🟣 **Traffic & flows** | Per-port receive and transmit rates, comparison periods, NetFlow v5/v9, IPFIX, sFlow v5 and CSV exports |
| 🟠 **Operations** | Alarm acknowledgments, maintenance windows, availability, syslog, SNMP traps and the change log |
| 🟦 **Integrations** | ESP32 telemetry, a read-only status feed and optional AI analysis of a reviewed snapshot |

### Lightweight monitoring

Under **Settings → Display refresh**, choose 5, 15 or 30 seconds. Hidden windows stop requesting updates. Local sampling and configured checks continue independently. The console renders up to 100 rows at once in **All ports** and reuses fixed traffic charts while you inspect them.

### Network watch

![Simulated connectivity checks and local device list](docs/network-watch.png)

The service refreshes the local neighbor cache every 15 seconds. Active LAN checks cover the selected private IPv4 segment, up to a /24. Internet checks use the system resolver and expect HTTP 204 over TLS. Saved checks continue while the display is paused. [How to interpret results](docs/QUICKSTART.md#network-watch)

<details>
<summary><b>View flow analysis</b></summary>

![Flow volumes, transport protocols and top talkers in the demo network](docs/flows.png)

</details>

### Device API and AI analysis

An ESP32 can report measurements and receive live network status in the same response. Each sender has its own key. A separate read-only key works for status displays. LAN access requires HTTPS. [Read the integration guide](docs/INTEGRATIONS.md) or [import the OpenAPI definition](docs/openapi.yaml).

**Integrations → AI analysis** lets you review aggregate counts and connection checks before sending them to a provider you configure. Both integrations are off by default.

<details>
<summary><b>View the integrations panel</b></summary>

![Device API and AI preview with both integrations off](docs/integrations.png)

</details>

## Install a development build

Extract the complete archive for your platform. Check its SHA-256 digest against the accompanying `SHA256SUMS`. Run the installer from the extracted directory as your regular user.

| Platform | Command |
| --- | --- |
| Windows PowerShell | `./install-user.ps1` |
| Linux | `sh install-user.sh` |

Each build gets a revision-specific directory and a Nervisk shortcut. Before switching versions, run `steadyctl backup` and `steadyctl stop` with the previous build. The Linux package includes an optional user service template. Installation creates the launcher and leaves service activation to you.

## Build from source

Use Go 1.27.5 or later, Node.js 24 or later and npm. Build the frontend first so Go can embed the client. The desktop uses Wails 2. Windows requires the WebView2 Runtime.

### Windows · PowerShell

```powershell
npm.cmd --prefix frontend ci
npm.cmd --prefix frontend run build
go run github.com/tc-hib/go-winres@v0.3.3 make --in packaging/winres.json --arch amd64
go build -trimpath -tags desktop,production -ldflags "-s -w -H windowsgui" -o bin/SteadyNet.exe .
go build -trimpath -o bin/ ./cmd/...
.\bin\SteadyNet.exe
```

For native Windows ARM64, use `--arch arm64` when generating the resources.

### Linux · Debian 13

```sh
sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
make setup ui
make service
make linux
./bin/SteadyNet
```

### Run the service without the desktop

Build the frontend and run `go build -trimpath -o bin/ ./cmd/...`. Start `steadynetd` for a foreground service. Use these commands from the binary directory, with `.\` in PowerShell or `./` on Linux.

| Command | Result |
| --- | --- |
| `steadyctl status` | Read health, disk space, queue length and write counters. |
| `steadyctl open` | Launch a read-only local browser session. Add `--operator` to change monitoring settings. |
| `steadyctl backup` | Save a verified database snapshot while monitoring continues. |
| `steadyctl stop` | Request a graceful shutdown, including a final flow checkpoint. |

The desktop starts the adjacent service on demand. Every client using the same account and `-data` directory connects to that owner. See [management and recovery](docs/MANAGEMENT.md) for private sessions, reconnects, offline restore and the optional `-no-web` mode.

## Verification

```sh
npm --prefix frontend run check
go test ./...
go vet ./...
```

Browser and receiver tests are described in [Contributing](CONTRIBUTING.md). Nervisk is an independent project licensed under the [MIT License](LICENSE).
