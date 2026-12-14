# Changelog

## [v0.4.0](https://github.com/Eskelai/smgctl/releases/tag/v0.4.0) · 2026-12-15

Manage a worker across multiple SMG gateways with one command. Mesh operations check every member before starting and stop at the first failure. Completed changes persist. Use a direct context for recovery.

- Use `--auth-scope all` to send Bearer credentials on every gateway request. The CLI and dashboard show `X-Upstream` when available.
- Added mesh contexts, per-member inspection and sequential CLI cordon and uncordon with preflight checks.
- Added `cordon --api-key-env NAME` for credentialed resume and a warning when a ready registration lacks engine metadata.
- Added worker URL path selectors, rank-derived worker types, a `:pd` dashboard view and explicit PD mutation exclusions.
- Documented worker watch mode and added a two-member regression suite.

[Usage and installation](https://github.com/Eskelai/smgctl/blob/v0.4.0/README.md) · [Recovery guide](https://github.com/Eskelai/smgctl/blob/v0.4.0/docs/recovery.md)

## [v0.3.0](https://github.com/Eskelai/smgctl/releases/tag/v0.3.0) · 2026-12-14 UTC

First experimental Linux release for SMG 1.15.0. Includes the CLI and terminal dashboard, Bearer and HTTP Basic contexts, worker registration and editing, journaled cordon and recovery, live worker and load monitoring, and Gruvbox Dark and Classic themes. Linux amd64 and arm64 archives include SHA-256 checksums on the release page.
