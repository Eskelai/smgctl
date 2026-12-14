# smgctl

Manage [Shepherd Model Gateway](https://lightseek.org/smg/v1.15.0/reference/api/admin) workers from the command line or a live terminal dashboard. Inspect load, take a worker out of rotation for maintenance, and restore its registration when it's ready.

**Experimental · Linux only (amd64 and arm64) · Tested with SMG 1.15.0**

![Terminal demo showing worker-02 being cordoned, listed under paused workers, and restored to ready](docs/demo.gif)

## Try the dashboard

On Linux with Go 1.23+, Make and Python 3, run the demo from a source checkout.

```sh
git clone https://github.com/Eskelai/smgctl.git
cd smgctl
make demo
```

The demo starts a simulated gateway and five local workers using temporary state. It runs without a GPU or an existing SMG deployment. Select a worker with `j`, press `c` and confirm with `y`. Type `:paused` and press Enter, then press `u` and `y` to restore it. Press `q` to quit.

## Install

### With Go 1.23+

```sh
go install github.com/Eskelai/smgctl/cmd/smgctl@latest
smgctl version
```

Add your Go binary directory to `PATH` if needed. From a checkout, use `go install ./cmd/smgctl` or `make build` to build a local `./bin/smgctl`.

### From a Linux release

Download the archive for your CPU and `SHA256SUMS` from the same [GitHub release](https://github.com/Eskelai/smgctl/releases). Use `amd64` for x86-64 or `arm64` for AArch64. Run these commands in the download directory.

```sh
arch=amd64
archive="smgctl-linux-${arch}.tar.gz"
grep -F "  ./${archive}" SHA256SUMS | sha256sum -c - &&
  tar -xzf "$archive" smgctl &&
  install -Dm755 smgctl "$HOME/.local/bin/smgctl"
"$HOME/.local/bin/smgctl" version
```

Add `$HOME/.local/bin` to `PATH` to run `smgctl` from any directory.

## Connect to a gateway

Use a direct HTTPS gateway address. For a one-off session, set `SMG_TOKEN` in your environment if authentication is required.

```sh
smgctl --server https://smg.example.net --read-only tui
```

Save a named context to reuse the address and token variable across sessions. The config stores the variable name. Use `--ca-file` with `set-context` for a private CA.

```sh
smgctl config set-context lab --server https://smg.example.net --token-env SMG_TOKEN
smgctl config use-context lab
smgctl get workers -o wide
smgctl get workers -l pool=gpu -o json
smgctl describe worker worker-01
smgctl get models
smgctl get loads --watch --interval 2s
```

Press Ctrl+C to stop watching. Use `--context lab` to select a saved context for one command. Use an exact URL or UUID when a worker name is ambiguous. Worker and load listings support `-o json` and `-o yaml`.

### Password-protected gateways

For a gateway behind HTTP Basic authentication, save a username and the name of a password environment variable. This Bash example reads the password without echoing it or putting it in shell history.

```bash
read -rsp 'Gateway password: ' SMG_PASSWORD
echo
export SMG_PASSWORD
smgctl config set-context protected --server https://smg.example.net \
  --username operator --password-env SMG_PASSWORD
smgctl --context protected get workers
smgctl --context protected --read-only tui
unset SMG_PASSWORD
```

Use HTTPS. The CLI and dashboard read the password when opening the context. The config stores only the username and variable name for Basic authentication. Use `--context` with saved credentials. Passing `--server` overrides the context and uses `SMG_TOKEN`.

For an SMG Bearer key, use `--token-env` as shown above. A context accepts one authentication method.

## Themes

The dashboard defaults to **Gruvbox Dark**. Choose the original palette with `smgctl tui --theme classic` or set `export SMGCTL_THEME=classic` in your shell profile. The flag takes precedence over the environment.

```sh
smgctl --theme gruvbox tui
SMGCTL_THEME=classic make demo
```

## Dashboard controls

Run `smgctl tui` for interactive management or `smgctl --read-only tui` for inspection.

| Key | Action |
| --- | --- |
| `j` / `k` or arrows | Move selection |
| Enter | Inspect a worker or select a context |
| `/` | Filter the current view |
| `:workers`, `:paused`, `:loads`, `:models`, `:ctx` | Switch views |
| `a` / `e` | Add a worker or patch the selection |
| Ctrl+S | Validate and review a JSON or YAML manifest |
| `c` / `u` | Cordon or uncordon |
| `R` | Reconcile local recovery state |
| Ctrl+D | Request deletion |
| `y` / Esc at a prompt | Confirm or cancel |
| `r` / `?` / `q` | Refresh, help or quit |

A dash indicates missing metrics. The loads view shows each DP rank separately. The snapshot time records gateway polling, so engine measurements may be older.

## Register and update workers

Start with a disposable gateway. Edit [worker.yaml](examples/worker.yaml) to match the worker URL reachable from SMG and its actual model ID.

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

From the repository root, register the worker and apply [patch.yaml](examples/patch.yaml), which raises its priority to 80.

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

Use regular, locally managed workers. Discovery-managed workers and known DP/PD layouts are excluded from maintenance operations. See [cordon and recovery](docs/recovery.md) for interrupted operations, local locks and deployment limits.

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

## Development

- `make test` runs Go race tests, vet, CLI smoke tests and a terminal session against a simulated gateway. Install a C compiler and Python 3.
- `make real-test` uses Bash and Docker Compose to run SMG 1.15.0, two CPU mock engines and a file-discovery gateway.

Release tags beginning with `v` build Linux amd64 and arm64 archives with SHA-256 checksums.

## License

[MIT](LICENSE)
