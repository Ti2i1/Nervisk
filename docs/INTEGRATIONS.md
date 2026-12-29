# Device API and AI analysis

[Nervisk](../README.md) · [OpenAPI 3.1](openapi.yaml) · [Quick start](QUICKSTART.md)

Both integrations are optional. Supply device flags and AI environment variables to the single service that owns the data directory. The desktop can forward flags when starting a new service. Restart the owner to apply changes. See [management](MANAGEMENT.md) for local client roles.

| Client | Credential | Access |
| --- | --- | --- |
| ESP32 or another sensor node | One secret per device ID | Read aggregate live status and upload its own measurements |
| Dashboard or external analysis tool | Separate read-only status key | Read aggregate live status |
| External AI provider | Provider key held by Nervisk | Receive a user-approved snapshot and return text |

## Try a device on the local computer

From the repository root, run these commands in PowerShell after [building](../README.md#build-from-source). They generate a random key in the current process, start a separate local test instance and submit a sample. Close other test instances using port 9740 first.

```powershell
$env:STEADYNET_DEVICE_ROOM1_KEY = .\bin\steadynetd.exe -generate-key
$testData = Join-Path $env:TEMP ("steadynet-test-" + [guid]::NewGuid())
$flags = @("-port", "0", "-data", $testData, "-api", "127.0.0.1:9740", "-api-devices", "room1")
$service = Start-Process .\bin\steadynetd.exe -ArgumentList $flags -PassThru -WindowStyle Hidden
$headers = @{ Authorization = "Bearer $env:STEADYNET_DEVICE_ROOM1_KEY" }
$api = "http://127.0.0.1:9740/api/v1"
```

Wait for `steadyctl status` to succeed in the test directory, then open a scoped browser session on this computer. Use the same shell for both requests.

```powershell
.\bin\steadyctl.exe -data $testData status
.\bin\steadyctl.exe -data $testData open
Invoke-RestMethod "$api/status" -Headers $headers
$sample = @{ temperatureC = 22.6; humidityPct = 47; rssiDbm = -56 } | ConvertTo-Json
Invoke-RestMethod "$api/telemetry" -Method Post -Headers $headers -ContentType application/json -Body $sample
```

Open **Live network → Devices → room1 → Sensors**. The first point appears immediately. After the test, stop the test process and clear the temporary key.

```powershell
.\bin\steadyctl.exe -data $testData stop
$service.WaitForExit(20000)
Remove-Item Env:STEADYNET_DEVICE_ROOM1_KEY
Remove-Variable headers
```

## Connect an ESP32 over a LAN

1. Choose a stable lowercase ID, such as `room1`. Generate a unique key with `steadynetd -generate-key` and provision the same key on the device and in the host's `STEADYNET_DEVICE_ROOM1_KEY` environment variable. Save it in your secret manager. Generating a new value at every launch would disconnect the device.
2. Install a TLS certificate and private key on the Nervisk host. The certificate must cover the name or IP used by the client. Configure the client with the issuing CA and a valid clock for certificate verification.
3. Start the service with the host's actual private IP. Restrict the port to intended clients using the host firewall.

```sh
steadynetd -api 192.168.1.20:9740 -api-devices room1 \
  -api-cert /etc/steadynet/server.crt -api-key-file /etc/steadynet/server.key
```

4. Send the following request to `https://192.168.1.20:9740` about every 30 seconds. Replace the placeholder with the device key. The HTTP library should set the content length.

```http
POST /api/v1/telemetry HTTP/1.1
Host: 192.168.1.20:9740
Authorization: Bearer <device-key>
Content-Type: application/json

{"temperatureC":22.6,"humidityPct":47,"rssiDbm":-56}
```

A successful POST returns the same live summary as `GET /api/v1/status`. Use that response to update the display in one round trip. A display-only client can use the separate `STEADYNET_STATUS_KEY` with GET. With only this variable set, omit `-api-devices`.

- The listener accepts a specific private or loopback IP. Plain HTTP is limited to loopback. LAN clients need TLS 1.2 or newer. Browser origins and query parameters are rejected.
- Use up to 32 IDs separated by commas, such as `-api-devices room1,rack_2`. Each ID begins with a lowercase ASCII letter and uses up to 31 lowercase letters, digits or underscores. The corresponding key is `STEADYNET_DEVICE_<UPPERCASE_ID>_KEY`. Each key must have 32–128 characters from `A-Z a-z 0-9 . _ ~ -`.
- Change a key and restart to revoke it. Keep the ID to retain history. Removing an ID from the startup configuration closes its outstanding alarms. Historical readings expire normally.
- Never commit keys, provider credentials, private certificates or session links. A device key cannot access the admin console, change thresholds or request paid AI analysis.

## Measurements and status

Send exactly one Content-Type header with the value application/json. Send a JSON object up to 1,024 bytes with one or more distinct numeric fields. Send all currently available values in each report. Missing fields are omitted from the latest reading. Zero is a valid measurement.

| Field | Unit | Inclusive range |
| --- | --- | --- |
| `temperatureC` | °C | −100 to 200 |
| `humidityPct` | % RH | 0 to 100 |
| `voltageV` | V | 0 to 1,000 |
| `rssiDbm` | dBm | −150 to 0 |
| `freeHeapBytes` | bytes | 0 to 4,294,967,296, whole numbers only |

The key selects the sender. Nervisk assigns timestamps and units. It records sensor history for seven days. A sender starts as unknown. After 90 seconds without a report, the next watchdog check marks it offline and opens an availability alarm unless it is in maintenance. The watchdog runs every five seconds. The next valid report restores the device and resolves the alarm. A missed report can also mean a lost connection or a rejected request.

Example status response from the device API, which always uses live data even when the console displays the demo network.

```json
{"version":1,"mode":"live","time":1798400000,"devices":2,"online":2,"offline":0,"unknown":0,"maintenance":0,"ports":3,"activePorts":1,"alarms":0,"critical":0,"gateway":"disabled","dns":"disabled","internet":"disabled","internetCheckedAt":0}
```

Times are Unix seconds. `time` is the latest network update. `internetCheckedAt` is zero until an Internet check has run. Check states are `up`, `down`, `warning`, `unknown` or `disabled`. A disabled or unknown check gives no evidence of an outage. Devices with warnings count as online. Maintenance is a subset of the device count. Active alarms include acknowledged incidents until they resolve.

For errors, inspect the HTTP code and JSON `error` field. Fix invalid data (400), unknown keys (401), read-only keys (403) or content types (415) before retrying. Follow the Retry-After header on 429. The listener accepts up to 64 concurrent connections. Each key allows five status reads per one-second window. Wait one second for status or five seconds for telemetry. Use backoff on network or storage failures. The device API accepts one successful report per sender every five seconds at most.

## External AI provider

Choose a provider supporting HTTPS Chat Completions with Bearer authentication, system and user messages, `max_tokens` and a non-streaming `choices[0].message.content` response. Set these variables on the host running Nervisk.

| Environment variable | Value |
| --- | --- |
| `STEADYNET_AI_URL` | The provider's complete HTTPS chat completions URL without credentials, query or fragment |
| `STEADYNET_AI_MODEL` | The model ID from your provider |
| `STEADYNET_AI_KEY` | A separate provider secret, supplied through the process environment |

Restart the monitoring service and open **Integrations → AI analysis** from the desktop or an operator session. Check the provider, model and snapshot, then select **Send for analysis**. Start in demo mode to test the workflow with simulated data. The provider may charge for each request. Clear all three variables and restart to disable it.

Nervisk sends a fixed instruction plus the exact JSON preview. The data consists of counts, check states, timestamps and the source mode. Device names, IP and MAC addresses, sensor readings, alarm text and logs stay local. The provider receives the connection metadata associated with an HTTPS request. Review its retention policy before using live data.

The preview is frozen for up to five minutes. Each preview can be used once. Only one request runs at a time, with a 35-second timeout, no redirects and no automatic retries. Responses appear as plain text in the console. They cannot trigger actions. Verify the advice against actual measurements.
