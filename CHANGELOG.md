# Changelog

## 0.2.0 development · Nervisk foundation

The development line keeps the SteadyNet application identifiers and existing data paths. The operating model and resource limits are documented in the [quick start](docs/QUICKSTART.md).

- Telemetry requests with duplicate Content-Type headers now return HTTP 415.
- Added a live target table to Network watch with status, latency and the last check time for each configured host or service.
- Limited the device API to 64 concurrent connections and five status reads per key per second.
- Added per-user installers, versioned shortcuts, package checksums and installation tests for the desktop, daemon and CLI.
- Updated the desktop and web console to show Nervisk, with new screenshots of the built-in demo in both themes. Existing installations keep their file and credential paths.
- Moved data ownership into the service. Added `steadyctl`, private TLS sessions, read-only browser access, one-time launch links, automatic reconnects and a verified online backup and offline restore workflow.
- Replaced one timer and goroutine per target with a bounded worker pool and a shared deadline queue. Added backoff, cancellation, failure classification, admission control and committed-result counters.
- Batched measurement writes and moved full inventory copies to readers. Kept published snapshots stable across failed writes.
- Added cross-process storage ownership, versioned schema changes, integrity-checked backup and restore functions, two read-only reporting connections and a configurable free-space reserve.
- Added weighted hourly port history, per-type retention and durable flow minutes. A clean shutdown flushes remaining aggregates.
- Added small, standard and large profiles, an authenticated service health endpoint and a bounded archive query.
- Updated the Go toolchain and networking dependencies. Added a synthetic benchmark matrix, race-tested failure cases and a separately runnable soak test.

### Upgrade notes

Schema 6 from the 0.1 line upgrades to schema 8. Keep a closed pre-upgrade copy for rollback. Never point an older executable at an upgraded database. Reverting the Git checkout alone cannot restore the old schema. Credentials in the OS keyring and externally supplied keys must be backed up separately.

## 0.1.0-alpha · SteadyNet

The [archived source release](https://github.com/Ti2i1/Nervisk/releases/tag/v0.1.0-alpha) preserves the [original feature set](docs/releases/v0.1.0-alpha.md). The last pre-foundation main commit is `e932ee38f74416eb74fa5795552c55e632bbd911`. It includes the Wails desktop application, optional loopback service, monitoring and discovery, flows, events, scoped device API and opt-in AI summary. Its original limits are documented in the [baseline](docs/foundation/BASELINE.md).
