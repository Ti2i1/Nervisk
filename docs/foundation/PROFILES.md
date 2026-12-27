# Resource profiles and health

Select a daemon profile with `-profile small`, `-profile standard` (default)
or `-profile large`. This is a starting point for measurement on your host.
There is no minimum hardware certification. A resource profile is not a
memory or CPU hard limit.

| Option | small | standard | large |
| --- | ---: | ---: | ---: |
| `-workers` | 4 | 8 | 16 |
| `-max-targets` | 1000 | 1000 | 1000 |
| `-cache-mib` (writer) | 4 | 8 | 32 |
| `-reserve-mib` (free disk) | 128 | 128 | 128 |
| `-raw-days` | 7 | 7 | 7 |
| `-archive-days` (total port history) | 14 | 30 | 90 |
| `-sensor-days` | 7 | 7 | 30 |
| `-event-days` | 7 | 7 | 30 |
| `-health-days` | 90 | 90 | 90 |
| `-alarm-days` (closed alarms) | 90 | 90 | 90 |
| `-flow-hours` (archive budget) | 12 | 24 | 168 |

All options are independent of argument order. Use `-poll-timeout 8s` or
`-max-backoff 2m` to override the default 20 second deadline and five minute
retry cap. The target period minus one second is also a deadline. An initial
failure retries on the next scheduled turn. Repeated failures double the
delay up to the cap, never shortening a longer configured interval.
Successful polls restore normal cadence. No device has more than one
outstanding check. Queued work has one slot per allowed target and two
result slots per worker, plus a batch of at most 32 readings.

Two reporting connections can each cache a quarter of the writer budget
(minimum 512 KiB). State reads copy the current inventory, so actual peak
usage also depends on port count and concurrent responses. Profiles are
startup options. Keep the same flags in the service configuration. A limit
below the stored inventory is rejected. Back up before shortening retention.
Age and the existing 20,000-event count limit both apply to received events.
The internal audit log is separate.

The authenticated management route `GET /api/v1/health` returns uptime,
Go heap and goroutine counts, the last local sample, check and receiver
counters, current queue occupancy, most recent dispatch delay, write
failures, free space and effective storage settings. Heap bytes exclude
other process memory. Measure RSS separately. A device outage alone does
not change service health. A sample older than 15 seconds, a failed polling
commit, stopping or low space marks the service degraded. HTTP 200 means
the route responded. Inspect `status` for service health.

The free-space check runs at startup and every 30 seconds. Below the
reserve, telemetry writes are rejected and older state is retained.
Configuration mutations still require a successful transaction. The
reserve is a sampling threshold, so a volume can fill between checks.
Database errors are surfaced and never acknowledged as successful samples.
After space becomes available, collection resumes with new measurements.
Failed measurements are not replayed. Archive points carry `aggregated`
and a valid observation count. Only complete archived buckets inside a
requested range are included. A wider query can combine those with raw
samples using weighted averages. Demo series are labeled `simulated`.
