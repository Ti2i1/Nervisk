# Foundation measurements · Windows amd64

**2026-12-27.** The same synthetic workloads ran on Windows amd64 with 64 GiB of RAM, four Go execution slots, the standard worker budget and a new local database per case. The [baseline](BASELINE.md) used the original scheduler with instrumentation at `66fc9e4`. The second matrix used `e144b9b`. Neither run used a physical switch or a 4 GB machine.

## Before → after

| Targets | Ports each | Interval s | Flows/s | RSS MiB | CPU cores | Goroutines | DB KiB | JSON p95 ms | Delay p95 ms | Queue | Flow gap | Reopen ms |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 0 | 0 | 5 | 0 | 62.1 → 62.8 | 0.004 → 0.001 | 5 → 16 | 0 → 0 | 0 → 1 | 0 → 0 | 0 → 0 | 0 → 0 | 6 → 14 |
| 10 | 8 | 5 | 10 | 20.4 → 20.3 | 0.013 → 0.007 | 18 → 19 | 20 → 52 | 0 → 0 | 0 → 0 | 0 → 0 | 0 → 0 | 5 → 17 |
| 100 | 24 | 5 | 100 | 31.1 → 28.4 | 0.040 → 0.026 | 109 → 20 | 624 → 652 | 5 → 5 | 0 → 6 | 0 → 0 | 0 → 0 | 6 → 15 |
| 256 | 48 | 10 | 500 | 55.5 → 51.8 | 0.094 → 0.073 | 265 → 20 | 1504 → 1544 | 291 → 21 | 0 → 16 | 0 → 8 | 0 → 0 | 6 → 18 |
| 1000 | 8 | 5 | 1000 | 56.0 → 56.5 | 0.324 → 0.108 | 1009 → 20 | 1696 → 2044 | 348 → 16 | 7 → 11 | 20 → 656 | 0 → 0 | 9 → 20 |

[Original counters](before.jsonl) · [Foundation counters](after.jsonl) · [Profiles](PROFILES.md)

Each cell compares one 16-second sample per build. Measurements include local sampling, the synthetic collector and UDP sender, storage and one inventory JSON query per second. They exclude the Wails webview, browser, CLI and OS. The scheduler-only endurance run was active at low load in a different process during the second matrix. Do not treat these as hardware capacity limits or as evidence of steady-state memory use. Each matrix began with the idle case, which showed more RSS than the ten-target case.

- **1,000 targets.** Both runs started 4,000 scheduled checks. JSON p95 fell from 348 to 16 ms. Peak goroutines fell from 1,009 to 20. CPU seconds per second fell from 0.324 to 0.108. RSS was similar at 56.0 and 56.5 MiB. The first sweep completed in 352 and 307 ms respectively.
- **Costs.** At 1,000 targets, polling delay p95 increased from 7 to 11 ms, database growth rose from 1,696 to 2,044 KiB and reopen took 20 ms instead of 9 ms. Archive persistence and the new storage path perform additional work. Reopen measures SQLite open, engine creation and loading targets, not a fully painted desktop. The 256-target case used 48 ports per device and recorded the highest after-change delay at 16 ms.
- **Queue.** Both cases start all checks together. The original counter sampled only goroutines blocked on collector admission. The new one samples all waiting entries in a bounded ready queue. The numbers are not directly comparable. 656 queued checks at startup is a reason to run longer staggered-load trials. No target was missed.
- **Loss.** Each simulated NetFlow v5 datagram held one record. All five runs on each build reported a zero gap and zero application drops. The largest second run observed 16,000 of 16,000 sent records. After a clean close the lab verified that the restored recent count matched the received count. Other exporter mixes, hard power loss and sustained saturation remain unverified.

## Reproduce the comparison

```sh
python tests/load.py > current.jsonl
python tests/compare.py docs/foundation/before.jsonl current.jsonl
python tests/compare.py docs/foundation/before.jsonl docs/foundation/after.jsonl --check docs/foundation/RESULTS.md
```

The comparison rejects incomplete coverage, a different scenario matrix, inconsistent counters and mismatched durations. See the [baseline protocol](BASELINE.md#reproduce) for sampling intervals and the 2 GiB test database guard.

## Endurance

A separate 24-hour run of the scheduler milestone `43ebcb7` started on 2026-12-27 at 14:11 UTC. Its isolated configuration uses 10 devices, 8 ports each, a 30-second polling interval and 10 synthetic flows per second. At 28,910 seconds the progress record showed 9,637 polls, 286,402 sent and received records, no reported errors, a peak of 51 goroutines and a peak RSS of 93.5 MiB. **In progress at this checkpoint.** This earlier build does not exercise the later persistent flow archive, CLI or shared service.

```sh
python tests/load.py --case 10 8 30 10 --seconds 86400 > soak.jsonl
```

The duration can be extended to 259,200 seconds. Treat a run as complete only after a final `complete` record and a successful exit. Review database growth, RSS trend, dispatch delay and loss before changing production budgets.
