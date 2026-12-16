# Operate workers

## Register and update workers

Start with a disposable gateway. Edit [worker.yaml](../examples/worker.yaml) to match the worker URL reachable from SMG and its actual model ID.

```yaml
url: http://worker-01:8000
worker_type: regular
runtime_type: sglang
connection_mode: http
models:
  - id: mock-model
priority: 50
health:
  drain_settle_secs: 3
```

From the repository root, register the worker and apply [patch.yaml](../examples/patch.yaml), which raises its priority to 80.

```sh
smgctl create -f examples/worker.yaml
smgctl patch worker worker-01 -f examples/patch.yaml
smgctl describe worker worker-01
```

`patch` supports priority, cost, labels and health. `smgctl edit worker worker-01` opens a partial JSON document in `$VISUAL`, `$EDITOR` or vi. For model or overload changes, use `smgctl replace worker worker-01 -f full-worker.yaml` with the complete desired registration. Replacement can trigger re-registration. Keep credentials out of manifests.

## Maintenance and recovery

**Cordon deregisters the worker from SMG.** The worker process keeps running. smgctl saves the registration locally and uses it to register the worker again on uncordon. Use the same gateway URL and state directory for both commands.

```sh
smgctl cordon worker-01
# Perform maintenance and verify that the worker is healthy.
smgctl uncordon worker-01
```

For an existing worker created outside smgctl, import the complete original registration first with `smgctl inventory import -f full-worker.yaml`. Verify all settings, including those omitted by the gateway API. A restored worker may receive a new UUID and lose routing cache history.

### Restore a worker that requires an API key

Pass the worker key variable name on **each cordon**. Keep the key value out of the manifest. Set the variable in the environment of the process that runs `uncordon`. For a worker managed outside smgctl, supply the original registration with `--spec` or import it on each direct member first.

```sh
smgctl --context fleet cordon w1 --spec worker.yaml --api-key-env ENGINE_KEY
# After maintenance, make ENGINE_KEY available to this shell.
smgctl --context fleet uncordon w1
```

The journal stores the variable name. Only the outgoing registration request receives the resolved `api_key`. An empty or missing key stops resume before registration. After SMG reports ready, smgctl checks for engine metadata for up to three seconds. A warning means the registration completed but engine discovery needs investigation. Verify model metadata and probes before relying on the worker.

Mesh contexts support CLI cordon and uncordon. The dashboard is read-only for a mesh. Select a direct member for other changes or recovery. Both commands check all member targets before starting, then run in order and stop on the first failure. Earlier changes persist. [Recover a partial operation](recovery.md#partial-mesh-operations).

Use regular, locally managed workers. Discovery-managed workers and known DP/PD layouts are excluded from maintenance operations. See [cordon and recovery](recovery.md) for interrupted operations, local locks and deployment limits.

## Destructive operations

Check `smgctl config current-context` and `smgctl get workers -o wide` before proceeding. Each command below requires explicit confirmation.

**Permanently deregister one worker** without saving a pause record.

```sh
smgctl delete worker worker-01 --yes
```

**Flush caches across the entire fleet** on the selected gateway.

```sh
smgctl cache flush --all --yes
```
