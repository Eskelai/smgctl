# smgctl roadmap

The next release focuses on everyday terminal use. An operator should be able to spot a degraded worker, inspect its registration and return to the same filtered list without leaving the keyboard.

These milestones show the intended sequence. Scope can change with operator feedback. Follow [GitHub Milestones](https://github.com/Eskelai/smgctl/milestones) for live progress and the [changelog](CHANGELOG.md) for shipped features.

## [v0.5.0 — Terminal experience](https://github.com/Eskelai/smgctl/milestone/1)

Make fleet health and worker details easy to inspect from a keyboard, including in an 80×24 terminal.

- [Responsive layouts (#1)](https://github.com/Eskelai/smgctl/issues/1)
- [Tabs and keyboard navigation (#2)](https://github.com/Eskelai/smgctl/issues/2)
- [Fleet summary (#3)](https://github.com/Eskelai/smgctl/issues/3)
- [Worker inspector (#4)](https://github.com/Eskelai/smgctl/issues/4)
- [Sorting and filtering (#5)](https://github.com/Eskelai/smgctl/issues/5)
- [Accessible themes (#6)](https://github.com/Eskelai/smgctl/issues/6)

## [v0.6.0 — Observability](https://github.com/Eskelai/smgctl/milestone/2)

Show how throughput, queue depth, cache use and individual ranks change during a session.

- [Session history (#7)](https://github.com/Eskelai/smgctl/issues/7)
- [Terminal charts (#8)](https://github.com/Eskelai/smgctl/issues/8)
- [PD rank comparison (#9)](https://github.com/Eskelai/smgctl/issues/9)

## [v0.7.0 — Fleet operations](https://github.com/Eskelai/smgctl/milestone/3)

Preview maintenance, follow per-member progress and recover from partial changes across gateways.

- [Mesh drift detection (#10)](https://github.com/Eskelai/smgctl/issues/10)
- [Maintenance previews (#11)](https://github.com/Eskelai/smgctl/issues/11)
- [Bulk selection (#12)](https://github.com/Eskelai/smgctl/issues/12)
- [Activity log (#13)](https://github.com/Eskelai/smgctl/issues/13)

## [v0.8.0 — Customization and extensibility](https://github.com/Eskelai/smgctl/milestone/4)

Make commands easier to find and let operators adapt the dashboard to their terminal and workflow.

- [Command palette (#14)](https://github.com/Eskelai/smgctl/issues/14)
- [Custom themes (#15)](https://github.com/Eskelai/smgctl/issues/15)
- [Keybindings (#16)](https://github.com/Eskelai/smgctl/issues/16)

## [v0.9.0 — Reliability and production hardening](https://github.com/Eskelai/smgctl/milestone/5)

Exercise failures, credential isolation and recovery with repeatable Linux tests before stabilizing the interface.

- [Crash recovery (#17)](https://github.com/Eskelai/smgctl/issues/17)
- [Credential isolation (#18)](https://github.com/Eskelai/smgctl/issues/18)
- [Partial mesh outages (#19)](https://github.com/Eskelai/smgctl/issues/19)
- [Large-fleet benchmarks (#20)](https://github.com/Eskelai/smgctl/issues/20)

## [v1.0.0 — Stable release](https://github.com/Eskelai/smgctl/milestone/6)

Define the supported CLI and data formats, prove upgrades from earlier releases and publish a tested compatibility matrix.

- [CLI and output contracts (#21)](https://github.com/Eskelai/smgctl/issues/21)
- [State upgrades (#22)](https://github.com/Eskelai/smgctl/issues/22)
- [Compatibility and release checks (#23)](https://github.com/Eskelai/smgctl/issues/23)

## Share feedback

Comment on the relevant issue or [open a feature request](https://github.com/Eskelai/smgctl/issues/new?labels=enhancement). Include the operation you were trying to perform, your smgctl and SMG versions, and the behavior you expected. For layout problems, include the terminal dimensions. Remove credentials and private gateway details from examples.
