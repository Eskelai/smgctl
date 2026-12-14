# Cordon and recovery

Cordon saves the full original registration and deregisters the worker. The worker process continues running. In the Docker test, an HTTP SSE stream already running on the cordoned worker reaches [DONE], and new requests route to the other worker. Registration may change UUID or lose routing-side cache knowledge. SMG waits for its configured settle period before removal. Stream completion depends on the worker and upstream connection staying alive. Use a direct gateway address for administrative commands. For inventory import, cordon, patch, replace and delete, smgctl compares the resolved worker identity and visible configuration with the gateway's local-origin view and rejects discovery ownership markers and known DP/PD layouts. HA replica convergence and mutation through a load balancer are outside the verified behavior.

A worker created through smgctl has an authoritative local inventory record. To adopt a pre-existing worker, explicitly import the *complete current registration specification* (not a lossy gateway manifest), or pass `--spec` to cordon. Check for omitted settings. If registration needs an engine key, use `cordon --api-key-env ENGINE_KEY` on each pause. Visible drift/identity changes invalidate stored inventory. The API does not expose all secrets; lossless restoration cannot be guaranteed for arbitrary workers. Secret-bearing specs are rejected. Records are written atomically with file+directory fsync and private permissions. A successful patch merges into valid authoritative inventory, otherwise inventory stays invalidated. An ambiguous mutation is never automatically replayed.

Local kernel file locks serialize mutations across processes using the same state directory. Locks release when a process exits or is killed. This is not a distributed lock, and other tools/administrators can race with it. Pause state only exists locally.

```sh
smgctl reconcile worker-01                   # may update local records only
smgctl reconcile worker-01 --confirm-absent  # only after verifying no pending registration
smgctl reconcile worker-01 --confirm-present # only after verifying identity/config and ownership
smgctl recover pending                    # inspect non-pause mutation marker
smgctl recover pending --confirm          # manually acknowledge resolved ambiguous operation
```

Cordon and resume retain their journal across crashes. Generic create/edit/delete retain a pending marker and block further mutations on ambiguity. Recovery deliberately requires operator confirmation for unknown outcomes. Gateway restarts or external changes can prevent recovery. Do not manually clear journals unless you understand the gateway's actual state.

## Partial mesh operations

Use direct member addresses. Each member resolves the selector locally and the resolved worker URLs must agree. smgctl acquires each local lock and checks journals and prerequisites before sending the first mutation. A mesh operation shares one timeout across the members. Increase `--timeout` for longer drains.

If a command stops partway through, inspect the per-member progress and run `smgctl --context fleet get workers -o wide`. Select the affected member directly. For example, if east finished and west timed out, run `smgctl --context west reconcile w1` and check west's logs and registration before deciding whether to confirm the outcome. Reconcile can update the local journal. Complete any remaining work on individual members. A fresh fleet-wide command requires all members to be in the expected starting state.

For key-backed resumes, a missing environment variable leaves the journal paused. Supply the variable and retry. A metadata warning after a successful registration calls for checking the live worker, its engine key and probes. The check looks for previously observed engine label names or, when those are unavailable, new engine labels or model information. It cannot prove successful inference.

## Local files

The JSON configuration defaults to `$XDG_CONFIG_HOME/smgctl/config.json` or `~/.config/smgctl/config.json`. Set `SMGCTL_CONFIG` to override the file path.

Inventory and recovery records live under `$XDG_STATE_HOME/smgctl` or `~/.local/state/smgctl`. Override the root with `--state-dir`. Contexts with the same gateway URL share records and a lock. Different hostnames for the same gateway can produce separate records.
