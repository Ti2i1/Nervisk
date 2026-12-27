# Local management and recovery

Nervisk 0.2 uses one **steadynetd** process per data directory. That process owns collection, retention, alert state, the device API and the only writable SQLite connection pool. Desktop and web windows can close without stopping monitoring. Run the server as the same unprivileged user that owns the data and the credential store.

## Choose a launch mode

- **Desktop on demand** — keep `SteadyNet`, `steadynetd` and `steadyctl` in one trusted directory. Launch SteadyNet to attach or start the adjacent service on an available port. Use `SteadyNet -attach-only` for a supervised instance. Service flags on the desktop apply only when starting a new service. An existing service rejects attempts to change flags by attaching.
- **Foreground** — run `steadynetd -profile small -port 9731` or `steadynetd -no-web`. This is the preferred mode for a process supervisor. The loopback web listener defaults to port 9731. Choose `-port 0` for a temporary address.
- **Background on demand** — run `steadyctl start` for a detached local service using the default resource profile and an automatic port. This does not register a boot service. To change flags, stop that instance and launch the daemon explicitly.

Pass `-data DIRECTORY` to **every** command if you use a custom path. Put it before the CLI command. Default paths are `%APPDATA%\SteadyNet` and `$XDG_CONFIG_HOME/SteadyNet` (usually `~/.config/SteadyNet`). Preserve the original data directories. If you have two sets of historical data, open them as separate instances. No automatic history merge occurs.

## Command reference

Examples assume the binaries are on your PATH. From their directory, use `./steadyctl` on Linux or `.\steadyctl.exe` on Windows.

| Command | Effect |
| --- | --- |
| `steadyctl status` | Read health as JSON. Look at `status`, not only the process exit code. |
| `steadyctl devices` | Read the live network snapshot, including local device metadata. Keep it private. |
| `steadyctl open` | Open the default browser with read-only access. |
| `steadyctl open --operator` | Allow monitoring configuration, alarm acknowledgments and reviewed AI requests. |
| `steadyctl backup` | Checkpoint flow summaries and create a verified snapshot in the service's `backups` folder. Returns the path as a JSON string. |
| `steadyctl -data NEW_DIRECTORY restore SNAPSHOT` | Check the snapshot and create a new offline database. Refuse an existing destination. |
| `steadyctl stop` | Request graceful shutdown. Wait for the process to exit before replacing binaries or copying any live files. |

## Sessions and reconnects

The local management listener uses TLS 1.3 and a fresh identity and native bearer for each service process. Clients read `control.json` from the private data directory on each request. They trust only the current local certificate, bypass HTTP proxies, reject redirects and restrict destinations to IPv4 loopback. Keep the directory private. Never publish that file, copy it between accounts or add it to a support bundle.

The optional browser listener uses plain HTTP **only on 127.0.0.1**. A launch ticket expires after one minute and is valid once. The console clears the fragment before fetching any data, exchanges the ticket and keeps the scoped key in that tab's session storage. The startup log contains no bearer link. Reader and operator sessions are different capabilities within one trusted OS account. A local account that can read the descriptor is an administrator. Do not proxy, tunnel or expose either listener to the LAN. For a shared or untrusted workstation use `-no-web`.

The desktop reconnects after a service restart. A browser tab can recover on the same origin when the saved browser keys are less than 12 hours old at restart. This is a key reuse window, not a running-session timeout. A new port, a start with `-no-web`, or `-rotate-session` invalidates previous browser access. Run `steadyctl open` again. The active view retries reads at 1, 2, 4, 8, 16 and then 30 seconds. Hidden or paused views suspend polling. A failed write is never silently replayed. Check current state before retrying.

## Backup and restore drill

1. Before upgrading a 0.1 installation, shut it down and preserve its complete data directory and credential store. Opening the only copy in 0.2 upgrades the schema.
2. Run `steadyctl backup` on the 0.2 instance. Preserve the resulting standalone file on a different protected volume. Plan free space for the snapshot and growth of the WAL during the copy. A second simultaneous backup is refused.
3. Run `steadyctl -data /safe/new-instance restore /safe/snapshot.db`. Use a **trusted** standalone snapshot on a local disk supporting hard links. Integrity checks detect structural damage and missing tables. They do not authenticate the author.
4. Check the directory and restore credentials separately. Only start `steadynetd -data /safe/new-instance -no-web` after confirming the restored target list and network permissions. Starting a restored service resumes the configured checks. Stop the original instance first if both would poll the same devices.
5. Check `steadyctl -data /safe/new-instance status` and `steadyctl -data /safe/new-instance devices`. Test alarms and recent history before selecting the new directory permanently.

Snapshots include metrics, device configuration and local audit history. OS keyring entries, environment values, TLS private keys and session material are separate. Treat SQLite files and exported reports as sensitive. The database is unencrypted. Use local permissions and disk encryption. Backup files are operator-managed and do not expire with telemetry retention.

## Management API v1

The shared JSON API is rooted at `/api/v1/`. The native Go client in `internal/control` implements session discovery and TLS verification. Browser requests use the same routes except where noted. Management uses its own credentials. Use the [device API](INTEGRATIONS.md) for sensors and status-only external integrations.

| Method and route | Input or behavior |
| --- | --- |
| `GET health` | Service uptime, scheduler, disk, queue, write and collector counters. See [profiles](foundation/PROFILES.md). |
| `GET state`, `GET audit`, `GET integrations` | Required `mode` of `live` or `demo`. |
| `GET history` | `mode`, `port`, inclusive Unix seconds `start`, `end`, and `buckets` from 2 to 10,000. Check `source`, `valid` and `aggregated`. |
| `GET trend`, `GET report` | `mode`, `hours`. Trend also requires `device` and `metric`. |
| `GET events` | `mode`, `severity` from 0 to 7, optional `kind` and `search`. |
| `GET flows` | `mode`, `minutes` of 5, 15 or 60 and optional `exporter`. |
| `GET flow-history` | Live archive only. Inclusive Unix seconds `start`, `end` spanning up to 1,440 arrival minutes and optional `exporter`. Missing minutes stay absent. |
| `POST watch`, `POST watch/check` | `mode`, plus `config` for saved opt-in checks. |
| `POST targets`, `POST remove` | `target` for enrollment or `id` for removal. Only the native client can enroll SNMP credentials. |
| `POST ack`, `POST threshold`, `POST maintenance` | `mode` plus alarm `id`, port and `value`, or maintenance `window`. |
| `POST analyze` | Explicitly reviewed `preview`. Requires an enabled provider. |
| `POST ticket`, `POST session` | Native client requests a ticket with `readOnly`. Web client exchanges the single-use `ticket`. |
| `POST backup`, `POST stop` | Native administrator only. Empty object for a snapshot or `{"confirm":true}` for shutdown. Neither route is exposed to the desktop webview. |

Use `Content-Type: application/json` for POST. Unknown fields, trailing values and bodies over 4 KiB are rejected. Senders can see 400 (invalid), 401 (expired or missing credentials), 403 (role or origin), 404 (missing), 409 (conflict), 429 (busy), 500 (storage) or 503 (disabled). Each listener accepts up to 64 open connections and 16 concurrent API requests. Use bounded concurrency and backoff. The local API is still in development.
