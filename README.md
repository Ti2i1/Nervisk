<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="frontend/public/mark.png">
    <img src="docs/steadynet.png" width="230" alt="SteadyNet — Stable Networks">
  </picture>
</p>

![Alpha](https://img.shields.io/badge/version-0.1.0%20alpha-e29221) ![Go](https://img.shields.io/badge/Go-1.27.5+-007d9c?logo=go&logoColor=white) ![Svelte](https://img.shields.io/badge/Svelte-5-e34b24?logo=svelte&logoColor=white) ![SQLite](https://img.shields.io/badge/storage-SQLite-25649a?logo=sqlite) [![MIT](https://img.shields.io/badge/license-MIT-218553)](LICENSE)

**SteadyNet** is a desktop network monitor with an optional loopback web service. Check which devices respond, trace a busy port, and distinguish a local gateway problem from a failed DNS or HTTPS check. SteadyNet stores measurements in a local SQLite database.

[Quick start](docs/QUICKSTART.md) · [Device API & AI](docs/INTEGRATIONS.md) · [OpenAPI](docs/openapi.yaml) · [Build from source](#build-from-source) · [Project status](STATUS.md) · [Contributing](CONTRIBUTING.md)

![Network overview with simulated traffic, topology and open alarms](docs/overview.png)

## Start monitoring

1. Launch **SteadyNet**. The first session opens a simulated network. Select a port and drag across its graph to zoom.
2. Select **Live network** in the top bar. Open **Network watch**, choose a local adapter and scan interval, and select **Start checks**.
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

## Build from source

Use Go 1.27.5 or later, Node.js 24 or later and npm. Build the frontend first so Go can embed the client. The desktop uses Wails 2. Windows requires the WebView2 Runtime.

### Windows · PowerShell

```powershell
npm.cmd --prefix frontend ci
npm.cmd --prefix frontend run build
go run github.com/tc-hib/go-winres@v0.3.3 make --in packaging/winres.json --arch amd64
go build -trimpath -tags desktop,production -ldflags "-s -w -H windowsgui" -o bin/SteadyNet.exe .
go build -trimpath -o bin/steadynetd.exe ./cmd/steadynetd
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

For a headless installation, build the frontend and run `go build -o bin/steadynetd ./cmd/steadynetd`. Start `steadynetd` and open the private session link printed in the terminal. Use separate `-data` directories for simultaneous desktop and service instances.

## Verification

```sh
npm --prefix frontend run check
go test ./...
go vet ./...
```

Browser and receiver tests are described in [Contributing](CONTRIBUTING.md). SteadyNet is an independent project licensed under the [MIT License](LICENSE).
