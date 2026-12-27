# Nervisk 0.2 foundation baseline

Nervisk is the working name. The original application identifiers and data paths still use SteadyNet. See the [before and after measurements](RESULTS.md) and [MIT license](../../LICENSE).

## Starting point

On 2026-12-27 the clean local feature checkout at `7770461` and upstream `main` at
`e932ee38` had the same tree (`890612ea`). These observations describe that tree.
The instrumented baseline adds an injectable poll function and an atomic count
of waiters. It leaves the polling algorithm unchanged.

| Area | Evidence in the original implementation | Consequence |
| --- | --- | --- |
| Desktop and service | Both entry points call `application.Open`, open the same default path and start their own registry. SQLite has WAL and one connection **per process**. | Separate directories are an operating recommendation. There is no process ownership check. |
| Polling | `monitor.Registry.add` rejects enrollment at 256. `schedule` starts a timer and goroutine per target. The semaphore has eight slots, released before storage. | No shared retry policy. Completed work can accumulate behind publication. |
| Discovery | `watch/network.go` selects the local IPv4 /24 within larger subnets. `watch/scan.go` uses at most eight workers. | No general IPv6 discovery. Active checks need explicit operator configuration. |
| Storage | `storage.migrate` uses schema 6. `Engine.Bootstrap` and `Run` pass seven days and 90 days into `Prune`. | Port samples, events and sensor data have a different lifetime from hourly health and closed alarms. No verified backup path. |
| Traffic | `flows.Collector` keeps 60 minute buckets in memory and accepts 5, 15 or 60 minute queries. | Flow history disappears on restart. |
| Integrations | The separate device API and explicit AI analysis are in `internal/integration`. Management uses Wails calls or a loopback bearer token. | Existing sender credentials are distinct from console access. Hardware and external AI were not exercised. |

The initial Windows amd64 checks passed with Go 1.27.4 and Node 26.13.0.
They covered module verification, Go tests, vet, daemon compilation, Svelte
type checks and the three Python UI, receiver and device API tests. npm audit
reported zero issues. With desktop and production build tags, govulncheck
reported six reachable advisories in the standard library and x/net
(GO-2026-7052, 7051, 7049, 7038, 6866 and 6860). This is a dependency
report. It does not establish exploitability in this application.

## Reproduce

Run from the root with Python 3 and Go. Test databases live in Go temporary
directories. There are no external probe targets, credentials or LAN scans.

```sh
python tests/load.py > results.jsonl
python tests/load.py --case 10 8 30 10 --seconds 86400 > soak.jsonl
```

The four case parameters are devices, ports per device, seconds between
checks and NetFlow v5 datagrams per second. The default matrix runs for
16 seconds per case with GOMAXPROCS set to four unless overridden. Each
case starts a new process, seeds an isolated database, then starts the real
registry, local sampling, passive watch, state publication, SQLite and an
optional loopback UDP receiver. The injected collector waits 2 ms and
returns increasing counters. The 1,000-device case seeds the database
directly to reach beyond the original admission limit. It does not prove
that the original product could enroll that many devices.

* Each JSON line records one progress or completion snapshot. A successful
  process exit and a final `complete` entry are both required. Partial runs
  are not endurance results. The lab stops above 2 GiB of database files.
* RSS, Go heap, database plus WAL and shared memory are sampled every second.
  Peak queue depth and goroutine count are sampled every 100 ms. Short spikes
  may be missed. Database growth compares the seeded and final closed files.
* CPU seconds divided by elapsed seconds gives cores consumed. The process
  includes the synthetic sender and the test instrumentation. It excludes
  the browser, Wails, OS and build tooling.
* Query p95 measures the live snapshot and JSON serialization once per second.
  Poll delay p95 measures excess start-to-start time above the interval.
  Histograms floor to whole ms and saturate at 60,001 ms. Zero can mean no
  second sample. First sweep records when every target has begun its first
  poll. Reopen measures SQLite open, engine creation and target loading.
* Flow gap is sent datagrams minus observed records, including shutdown timing.
  There is one record per datagram. Application drop counters are separate.
  A short simulation cannot verify sustained rates, physical switches, power
  loss recovery, or the 4 GB ARM hardware budget.

## Windows amd64 baseline

The table uses the second full matrix on a Windows machine with 64 GiB
of RAM, four Go execution slots and no concurrent build. An exploratory
run overlapped Linux compilation and showed large latency spikes. Each
case below represents one short run. See the [original counters](before.jsonl).
The queue column counts only checks blocked on collector admission. It
does not include results waiting to acquire the registry lock.

| Targets | Ports each | Interval s | Flows/s | RSS MiB | CPU cores | Peak goroutines | DB growth KiB | JSON p95 ms | Poll delay p95 ms | Peak waiting | Flow gap | Reopen ms |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 0 | 0 | 5 | 0 | 62.1 | 0.004 | 5 | 0 | 0 | 0 | 0 | 0 | 6 |
| 10 | 8 | 5 | 10 | 20.4 | 0.013 | 18 | 20 | 0 | 0 | 0 | 0 | 5 |
| 100 | 24 | 5 | 100 | 31.1 | 0.040 | 109 | 624 | 5 | 0 | 0 | 0 | 6 |
| 256 | 48 | 10 | 500 | 55.5 | 0.094 | 265 | 1504 | 291 | 0 | 0 | 0 | 6 |
| 1000 | 8 | 5 | 1000 | 56.0 | 0.324 | 1009 | 1696 | 348 | 7 | 20 | 0 | 9 |
