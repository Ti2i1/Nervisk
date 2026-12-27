# Architecture decisions

These are design commitments for the 0.2 foundation branch. The feature
matrix tracks which parts have passed tests.

## ADR 001 · Keep the current languages and storage engine

**Accepted.** Go already drives the protocols, embedded HTTP server, Wails
bridge, storage transactions and tests. The baseline uses one goroutine per
target and copies the full inventory on each result. A language change
would preserve those costs unless the algorithms changed too.

Keep Go for the service and native integration and keep Svelte and TypeScript
for the shared views. Use SQLite on a local disk with one owner, WAL,
transactions and version checks. Revisit a different backend only after a
repeatable workload shows an unresolved throughput or retention problem.
A single writer limits horizontal scaling. No external runtime, database,
AI service or Internet connection is required to monitor local targets.

## ADR 002 · One owner per data directory

**Accepted.** A process lock must precede schema changes and polling. The
daemon owns collection, credential lookup, alarm decisions, retention and
backups. Wails handles native dialogs. It uses the same management routes
as the CLI and the optional web client. Clients may reconnect, reload state
and repeat reads. They must never silently replay a failed mutation.

Keep management on loopback. Sender keys, local console credentials and
external AI keys grant different capabilities. Network management access
stays disabled pending a separate authenticated TLS deployment model.
SQLite files and lock files belong on a local filesystem. Each old data
directory remains independently selectable. Never merge histories by
guessing which duplicate targets or samples should win.

## ADR 003 · Isolate protocol work from scheduling and publication

**Accepted.** The contract for a check is a cancellable function taking a
validated target and returning a core reading. Protocol and vendor code
lives in collector packages. A collector has no direct access to SQLite,
the client or the scheduler. Use a fixed worker budget, at most one
outstanding check per target and explicit backpressure. Keep discovery,
incoming events and passive flows separate from regular target checks.

The monitor owns counter deltas, link reconciliation and the mapping
from observations to alarm decisions. Storage commits samples and alarm
transitions together. Missing evidence must stay distinguishable from a
healthy response, a simulated reading and measured zero traffic. Publish
immutable snapshots for concurrent readers. Keep queues, time windows
and high-cardinality summaries bounded and expose their limits.

## ADR 004 · Discover one local service without a credential in the startup log

**Accepted.** Each data directory identifies one owner. A private atomic
descriptor publishes its loopback address, certificate and an opaque native
session key. Windows requires the current user as owner with a protected
user-only DACL. Unix requires the same UID and no group or world access.
A new process creates a new TLS identity. Clients reread the descriptor,
trust only that certificate and never replay a failed write.

The optional browser listener has a different origin and separate reader
and operator keys. A native request mints a single-use, one-minute launch
ticket. At most 32 tickets can be outstanding. Browser access is local and
the account owning the data directory remains the administrative trust
boundary. Separate OS accounts, remote administration and delegated
identity are outside this decision. Management must stay on loopback.

## Boundary map

| Boundary | Code owner | Data exchanged |
| --- | --- | --- |
| Identity, units, thresholds and decisions | `internal/core` | Target, reading, device, link, decision |
| Active collection and hardware profiles | `internal/collector` | Validated target, transient secret, reading |
| Scheduling, counters, topology and alarms | `internal/monitor` | Measurements, snapshots and reports |
| Local connectivity and authorized discovery | `internal/watch` | Explicit watch config, observations |
| Bounded datagram ingress | `internal/ingest`, `events`, `flows` | Allowlisted messages and summaries |
| Transactions and schema | `internal/storage` | Typed records and time ranges |
| Lifecycle and management | `internal/application`, `control`, `httpui` | Start, drain, state and commands |
| Device senders and optional AI | `internal/integration` | Scoped telemetry and approved summaries |
| Presentation | Wails, `frontend` | Versioned JSON and native export dialogs |
