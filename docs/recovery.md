# Cordon and recovery

Cordon saves the full original registration and deregisters the worker. The worker process continues running. In the Docker test, an HTTP SSE stream already running on the cordoned worker reaches [DONE], and new requests route to the other worker. Registration may change UUID or lose routing-side cache knowledge. SMG waits for its configured settle period before removal. Stream completion depends on the worker and upstream connection staying alive. Use a direct gateway address for administrative commands. For inventory import, cordon, patch, replace and delete, smgctl compares the resolved worker identity and visible configuration with the gateway's local-origin view and rejects discovery ownership markers and known DP/PD layouts. HA replica convergence and mutation through a load balancer are outside the verified behavior.

A worker created through smgctl has an authoritative local inventory record. To adopt a pre-existing worker, explicitly import the *complete current registration specification* (not a lossy gateway manifest), or pass `--spec` to cordon. The user must verify no hidden credentials or omitted configuration. Visible drift/identity changes invalidate stored inventory. The API does not expose all secrets; lossless restoration cannot be guaranteed for arbitrary workers. Secret-bearing specs are rejected. Records are written atomically with file+directory fsync and private permissions. A successful patch merges into valid authoritative inventory, otherwise inventory stays invalidated. An ambiguous mutation is never automatically replayed.

Local kernel file locks serialize mutations across processes using the same state directory. Locks release when a process exits or is killed. This is not a distributed lock, and other tools/administrators can race with it. Pause state only exists locally.

```sh
smgctl reconcile worker-01                   # may update local records only
smgctl reconcile worker-01 --confirm-absent  # only after verifying no pending registration
smgctl reconcile worker-01 --confirm-present # only after verifying identity/config and ownership
smgctl recover pending                    # inspect non-pause mutation marker
smgctl recover pending --confirm          # manually acknowledge resolved ambiguous operation
```

Cordon and resume retain their journal across crashes. Generic create/edit/delete retain a pending marker and block further mutations on ambiguity. Recovery deliberately requires operator confirmation for unknown outcomes. Gateway restarts or external changes can prevent recovery. Do not manually clear journals unless you understand the gateway's actual state.

## Local files

The JSON configuration defaults to `$XDG_CONFIG_HOME/smgctl/config.json` or `~/.config/smgctl/config.json`. Set `SMGCTL_CONFIG` to override the file path.

Inventory and recovery records live under `$XDG_STATE_HOME/smgctl` or `~/.local/state/smgctl`. Override the root with `--state-dir`. Contexts with the same gateway URL share records and a lock. Different hostnames for the same gateway can produce separate records.
