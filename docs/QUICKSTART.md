# Nervisk 0.2 · Quick start

## Launch

On Windows, start **SteadyNet.exe** with the WebView2 Runtime installed. On Linux, run **./SteadyNet** with GTK 3 and WebKitGTK 4.1. Keep **steadynetd** and **steadyctl** next to the native Wails application. It connects to the current user's service or starts it automatically. Closing the desktop leaves monitoring running. Use `steadyctl status` to inspect the service and `steadyctl stop` to shut it down.

For browser access, run `steadyctl open` for read-only access or `steadyctl open --operator` for configuration. A manually started `steadynetd` uses port 9731 on 127.0.0.1 by default. An automatic launch uses an available port. Use `-no-web` to disable the browser entirely. See [service and CLI](MANAGEMENT.md).

Select **Demo network** to explore simulated devices. Press **Ctrl+K** to find a device or port. Switch to **Live network** to see local interfaces and configured targets. Allow two samples for a rate to appear. Local counters update every five seconds. Pausing the display leaves collection running. To reduce display work, select **Settings → Display refresh** and choose 15 or 30 seconds. A hidden console resumes with a fresh reading when it becomes visible.

## Integrations

Open **Integrations** to check device API availability and inspect the AI snapshot. Both features start disabled. The [integration guide](INTEGRATIONS.md) explains how to generate a device key, test the API locally and configure an external AI provider. Device reports appear under **Live network → Devices**. The AI preview uses the currently selected source and stays frozen until you select **Refresh preview**.

## Network watch

1. Open **Network watch**. The local neighbor cache refreshes every 15 seconds. Cached addresses may be stale.
2. Select an authorized private IPv4 network and a 1, 5 or 15 minute interval. Nervisk checks the local /24 portion of a larger subnet or the full smaller subnet, excluding the adapter, network and broadcast addresses.
3. Choose whether to check Internet access. Select **Start checks**. Settings persist across restarts. Use **Check now** for a fresh reading or **Stop checks** to return to passive discovery.

Gateway checks use ICMP on the selected adapter. Internet checks use the system DNS resolver and an HTTPS request to www.google.com/generate_204 every 30 seconds. A redirect or unexpected response may indicate a captive portal. A failed check can also mean the endpoint is blocked. Missing DNS results leave HTTPS status unknown.

One missed echo shows a warning. Two misses turn the indicator red. Devices can block ping while other services work. Last replies and the most recent 60 Internet checks are held in memory. Active checks continue in the background when you switch views. The demo displays independent simulated results.

## Targets and credentials

In live mode, **Network watch → Monitored targets** shows each configured check separately from the gateway, DNS and Internet tests. Select a target to see details. A successful check confirms reachability from the monitoring service at the time shown.

- For a VPS, use HTTPS with its DNS name and a health endpoint. Use TCP for a specific service port. A successful TCP connection does not verify login or application health.
- For a remote FRITZ!Box, use its private address over an existing authorized VPN route. Use ICMP if the router answers echo requests, or check a service already available over the VPN. Avoid exposing the administration interface to the Internet. A failed check can also indicate a VPN outage.

Use **Devices → Add target** to add one host or service. Enter a name, site, IP address or DNS name, check type and polling interval. Start with 30 to 60 seconds for switches. Use **Connected to** to record a parent.

- HTTP and HTTPS issue a GET request to a path without a query or fragment. Status codes 200–399 count as reachable. Redirects are not followed. HTTPS uses system certificate trust.
- TCP checks whether a connection opens on the specified port.
- ICMP uses three echo requests per poll. Operating system permissions can affect results.
- SNMP credentials entered in the desktop app use Windows Credential Manager or Linux Secret Service. Prefer a read-only SNMPv3 account with authPriv, SHA-256 and AES-128. SNMPv1 and v2c transmit the community in plain text.

For a service installation, save a target definition as target.json.

```json
{
  "name": "Core-01", "site": "Site A", "protocol": "snmp",
  "host": "192.0.2.10", "port": 161, "interval": 60,
  "version": "3", "user": "monitor", "profile": "CORE"
}
```

Supply STEADYNET_CORE_AUTH and STEADYNET_CORE_PRIVACY in the process environment at import and runtime. For v1 or v2c use STEADYNET_CORE_COMMUNITY. Stop the owner before running `steadynetd -import target.json` with the same data directory as the service. Import accepts one JSON object up to 8 KiB. Keep credentials outside the file.

## Discovery and inventory

**Discovery** shows LLDP and CDP reports from enrolled SNMP targets. Filter by protocol, site, port, address or match type. Both protocols may report the same link. Verify the management address before adding a new neighbor. Resolve ambiguous names and addresses in inventory. Credentials are specific to each target.

**Devices** shows hardware, software, serial numbers and port counters where available. Select **Sensors** for CPU, memory, storage, temperature, cooling, power, PoE and optical readings. Coverage depends on the MIBs and the device profile. Status-only sensors have no numeric chart. Trend bins preserve minimum, maximum and weighted mean over seven days. The seven-day view uses 30-minute bins.

## Traffic and operations

Select a port, drag across a time interval to zoom and enable **Previous period** to compare. Gaps indicate missing samples or counter resets. Utilization uses the busier direction. An alarm opens at the threshold and clears more than three percentage points below it. Acknowledgment records operator review. Maintenance suppresses new alarms and excludes checks from availability. Existing alarms remain visible. Missing and unknown results do not affect the success ratio.

## Flow analysis

```sh
./steadynetd -flows 127.0.0.1:2055 -exporters 127.0.0.1
```

The example accepts local packets only. For a switch, configure the local management address and permitted exporter addresses. Restrict UDP to a trusted network. NetFlow v5, v9 and IPFIX use reported delta octets. Templates for v9 and IPFIX need source, destination and delta octets and expire after 30 minutes. sFlow v5 estimates volume from sampled headers. Multiple exporters may count the same traffic. Use the exporter filter to isolate one source.

The rolling hour uses receipt time. The service checkpoints changed minute buckets every 15 seconds and flushes once more on a clean shutdown. An abrupt stop may lose data since the last successful checkpoint. Older archive entries contain exporter totals without endpoint rankings. Each minute tracks up to 2,048 combinations of exporter, format, addresses, protocol and destination port. The receiver accepts up to 2,000 datagrams per second, each up to 9,216 bytes. Reported drops exclude losses before the receiver. Export CSV for rankings and minute totals.

## Events

```sh
./steadynetd -syslog 127.0.0.1:5514 -event-sources 127.0.0.1
```

Syslog accepts common UTF-8 RFC 3164 and 5424 messages with priority. Structured data is omitted. Messages are limited to 1,024 bytes. Filter sensitive content at the sender. The journal groups repeats by sender and receipt minute and displays up to 200 matching entries.

For SNMPv1/v2c traps, add `-traps 127.0.0.1:1162` and supply a separate STEADYNET_TRAP_COMMUNITY through the environment. The receiver stores the notification OID and optional interface index. SNMPv3 traps and informs are unsupported. Both receivers share up to 64 individual allowed sender addresses in `-event-sources`.

## Data and limits

By default, metrics.db lives in the SteadyNet folder under the user configuration directory. Override it with `-data`. All clients of one service share the same directory. Separate services need separate directories. Run `steadyctl backup` to save a consistent snapshot. Never copy a live SQLite file in isolation. Back up the credential store separately. Protect the unencrypted SQLite files with local permissions and disk encryption.

The standard profile keeps seven days of raw port and sensor readings, 30 days of port history including hourly aggregates, 24 hours of flow totals and 90 days of closed alarms and hourly availability. The console lists all open and the latest 200 closed alarms. There are up to 1,000 configured targets, eight concurrent checks by default and up to 512 interfaces per SNMP target. Select a [resource profile](foundation/PROFILES.md) and test your own hardware.

The management API requires console authentication. Use `GET /api/v1/health` for queue occupancy, service health, free space and write failures. Use `GET /api/v1/flow-history?start=…&end=…` for persisted non-empty arrival minutes. Supply inclusive Unix seconds spanning at most 1,440 minute buckets. The optional `exporter` filter takes a single IP address. Device API keys cannot access these routes.
