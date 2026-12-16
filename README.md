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
smgctl get workers --watch --interval 2s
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

### Bearer proxies and member identity

For a proxy that authenticates every request, set the scope on its context.

```sh
smgctl config set-context proxy --server https://proxy.example.net --token-env SMG_TOKEN --auth-scope all
smgctl --context proxy get models
smgctl --context proxy get loads
```

The default `auto` omits Bearer credentials on `/v1/models`, `/loads` and `/health`. `all` includes them on every gateway request. Basic authentication already covers every path. If the gateway returns `X-Upstream`, the CLI prints it on stderr so JSON and YAML stay parseable. The dashboard shows the responding backend for the active view.

### Inspect a mesh

Create a context for each direct gateway, then group them. Each member keeps its own credentials, CA, inventory, worker IDs and pause journals.

```sh
smgctl config set-context east --server https://east.example.net --token-env EAST_TOKEN
smgctl config set-context west --server https://west.example.net --token-env WEST_TOKEN
smgctl config set-context fleet --members east,west
smgctl --context fleet get workers -o wide
smgctl --context fleet get workers -o json
smgctl --context fleet tui
```

Worker lists group registrations by exact URL. For example, `east=ready west=absent` shows a worker missing from the west registry. JSON keeps the full per-member rows in `members` with `null` for an absent registration. A failed member read fails the snapshot. Model and load rows identify their source member.

A worker at `http://proxy/w1` appears as `proxy/w1` unless it has a name label. Use `w1` when unique, or the full URL to disambiguate. The worker type column uses rank roles from `engine_load.loads`. Type `:pd` and press Enter to inspect prefill and decode ranks grouped by role.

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
| `:workers`, `:paused`, `:pd`, `:loads`, `:models`, `:ctx` | Switch views |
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

### Restore a worker that requires an API key

Pass the worker key variable name on **each cordon**. Keep the key value out of the manifest. Set the variable in the environment of the process that runs `uncordon`. For a worker managed outside smgctl, supply the original registration with `--spec` or import it on each direct member first.

```sh
smgctl --context fleet cordon w1 --spec worker.yaml --api-key-env ENGINE_KEY
# After maintenance, make ENGINE_KEY available to this shell.
smgctl --context fleet uncordon w1
```

The journal stores the variable name. Only the outgoing registration request receives the resolved `api_key`. An empty or missing key stops resume before registration. After SMG reports ready, smgctl checks for engine metadata for up to three seconds. A warning means the registration completed but engine discovery needs investigation. Verify model metadata and probes before relying on the worker.

Mesh contexts support CLI cordon and uncordon. The dashboard is read-only for a mesh. Select a direct member for other changes or recovery. Both commands check all member targets before starting, then run in order and stop on the first failure. Earlier changes persist. [Recover a partial operation](docs/recovery.md#partial-mesh-operations).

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

## Roadmap

The [v0.5.0 milestone](https://github.com/Eskelai/smgctl/milestone/1) focuses on the terminal dashboard, from small SSH sessions to wide fleet views.

[Roadmap through v1.0](ROADMAP.md) · [Milestones](https://github.com/Eskelai/smgctl/milestones) · [Feature requests](https://github.com/Eskelai/smgctl/issues?q=is%3Aissue%20is%3Aopen%20label%3Aenhancement)

[Report a bug](https://github.com/Eskelai/smgctl/issues/new?template=bug_report.yml) · [Request a feature](https://github.com/Eskelai/smgctl/issues/new?template=feature_request.yml)

## Development

See the [contribution guide](CONTRIBUTING.md) for local setup, branch and PR conventions, and the release process.

- `make test` runs Go race tests, vet, CLI smoke tests and a terminal session against a simulated gateway. Install a C compiler and Python 3.
- `make real-test` uses Bash and Docker Compose to run SMG 1.15.0, two CPU mock engines and a file-discovery gateway.

Release tags beginning with `v` build Linux amd64 and arm64 archives with SHA-256 checksums.

See the [changelog](CHANGELOG.md) for release history.

## License

[MIT](LICENSE)
