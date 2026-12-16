# Architecture

smgctl runs as a CLI or a terminal dashboard over the same gateway client and operation manager. The implementation is primarily in `internal/app`.

| Area | Source | Responsibility |
| --- | --- | --- |
| Entry point and CLI | [main.go](../cmd/smgctl/main.go), [cobra.go](../internal/app/cobra.go), [cli.go](../internal/app/cli.go) | Parse commands and options, enforce CLI read-only mode, and format output. |
| Dashboard | [bubbletea.go](../internal/app/bubbletea.go), [ui.go](../internal/app/ui.go), [roles.go](../internal/app/roles.go) | Handle key events, fetch and render snapshots, and display worker roles. |
| Gateway access | [config.go](../internal/app/config.go), [main.go](../internal/app/main.go), [mesh.go](../internal/app/mesh.go) | Resolve contexts and authentication, make HTTP requests, and assemble per-member data for mesh views. |
| Worker operations | [maintenance.go](../internal/app/maintenance.go), [operations.go](../internal/app/operations.go), [state.go](../internal/app/state.go) | Validate targets, plan and execute changes, track inventory, and reconcile uncertain outcomes. |
| Local persistence | [lock_linux.go](../internal/app/lock_linux.go), [statefile.go](../internal/statefile/statefile.go) | Serialize local mutations with Linux file locks and write JSON state atomically. |

## Read path

The CLI asks the manager for workers, loads, or models. The dashboard fetches the same data in Bubble Tea commands, applies results for the active context, and renders from its current snapshot. Mesh workers are grouped by URL with each member's registration retained. Preserve contexts and per-member errors when changing how views consume snapshots.

## Write path

The CLI or dashboard submits an operation through the manager. For cordon and uncordon, the manager acquires the relevant local locks and checks targets, registration details, credentials, and pending state before operating. For a mesh it prepares all members before making the first change, then executes sequentially and stops on failure. Cordon records the original registration before deregistration. Recovery compares local state with the gateway before confirming the outcome. [Cordon and recovery](recovery.md)

Gateway contexts and worker journals reference credentials by environment variable name. Resolve credential values only when needed and keep those values out of persisted specs, diagnostics, and presentation data. Views and report formats should consume snapshots. Mutations should continue through the manager so every caller uses the same validation, locking, and recovery behavior.

## Verify changes

Run `make test` for the Go tests and simulated gateway checks, including fleet behavior. Use `make real-test` for changes to gateway requests, worker lifecycle, or recovery. It uses SMG 1.15.0 and requires Docker Compose. [Contribution guide](../CONTRIBUTING.md)
