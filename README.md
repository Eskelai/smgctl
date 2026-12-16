# smgctl

[![Latest release](https://img.shields.io/github/v/release/Eskelai/smgctl)](https://github.com/Eskelai/smgctl/releases/latest)
[![Linux tests](https://img.shields.io/github/actions/workflow/status/Eskelai/smgctl/ci.yml?branch=master&label=Linux%20tests)](https://github.com/Eskelai/smgctl/actions/workflows/ci.yml?query=branch%3Amaster)
[![MIT license](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

Inspect and maintain [Shepherd Model Gateway](https://lightseek.org/smg/v1.15.0/reference/api/admin) workers from your terminal. Use the dashboard for live worker, load, and model views, or use the CLI to script registration and maintenance.

**Experimental. Linux amd64 and arm64. Tested with SMG 1.15.0.**

![Terminal demo showing a worker cordoned, listed under paused workers, and restored](docs/demo.gif)

## Try it

Install with Go 1.23 or later, or download a [Linux release](https://github.com/Eskelai/smgctl/releases). Use the address of your SMG gateway and put its Bearer token in `SMG_TOKEN` if required.

```sh
go install github.com/Eskelai/smgctl/cmd/smgctl@latest
smgctl --server https://smg.example.net --read-only tui
```

From a checkout, run `make demo` with Go 1.23 or later, Make, and Python 3 to try the dashboard with a simulated gateway and five local workers. Press `?` for controls.

## What you can do

| Task | Where to start |
| --- | --- |
| Inspect workers, models, and load | Use the dashboard or watch from the CLI. [Get started](docs/getting-started.md) |
| Inspect multiple gateways | Use a mesh context. The dashboard is read-only for a mesh. [Inspect a mesh](docs/getting-started.md#inspect-a-mesh) |
| Register, patch, cordon, or uncordon workers | Use a direct gateway for worker edits. The CLI supports cordon and uncordon across a mesh. [Operate workers](docs/operations.md) |
| Resume after interrupted maintenance | Read the local journal and reconcile against the affected gateway. [Cordon and recovery](docs/recovery.md) |

## Roadmap

The [v0.5.0 milestone](https://github.com/Eskelai/smgctl/milestone/1) focuses on the terminal dashboard, from small SSH sessions to wide fleet views.

[Roadmap through v1.0](ROADMAP.md) · [Milestones](https://github.com/Eskelai/smgctl/milestones) · [Feature requests](https://github.com/Eskelai/smgctl/issues?q=is%3Aissue%20is%3Aopen%20label%3Aenhancement)

[Report a bug](https://github.com/Eskelai/smgctl/issues/new?template=bug_report.yml) · [Request a feature](https://github.com/Eskelai/smgctl/issues/new?template=feature_request.yml)

## Development

See the [contribution guide](CONTRIBUTING.md) for local setup, branch conventions, and releases. Read the [architecture guide](docs/architecture.md) to find where to make a change.

See the [changelog](CHANGELOG.md) for release history.

## License

[MIT](LICENSE)
