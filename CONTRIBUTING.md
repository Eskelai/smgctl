# Contributing to smgctl

Use [GitHub Issues](https://github.com/Eskelai/smgctl/issues) to report bugs or discuss features. The [roadmap](ROADMAP.md) links to the milestones and planned work.

## Set up locally

Develop on Linux with Go 1.23 or later, Make, Python 3, and a C compiler for the Go race tests. The simulated gateway runs locally without a GPU or a live SMG deployment.

```sh
make build
make demo
make test
```

Run `make real-test` with Bash and Docker Compose when changing gateway requests, worker lifecycle operations, or recovery. It tests against SMG 1.15.0. Format edited Go files with `gofmt` and update the README or examples when operator-facing behavior changes.

## Work on a branch

Start each change from the current `master`. If you have write access, you can push the branch to this repository. Otherwise, use a fork and open the PR against `Eskelai/smgctl:master`.

```sh
git switch master
git pull --ff-only
git switch -c feat/worker-inspector
```

Keep each PR focused on one change. Describe what changed, link the relevant issue, and list the checks you ran. For visual changes, include [visual evidence](#visual-evidence).

Use a Conventional Commit title for the PR, such as `feat(tui): add worker inspector` or `fix(mesh): preserve member status on refresh`. Contributors can make as many commits as they need on their branch.

## Visual evidence

For visual changes, embed a screenshot, render, or GIF in the PR description. Capture the running app with simulated or test data. Include the terminal size when it affects the layout, and show both views if a before-and-after comparison helps explain the change.

For example, open an **80×24** terminal and start the demo.

```sh
make demo
```

Press `2` to open **Loads**. Capture the terminal with your screenshot tool and drag the image into the PR description under **Visual evidence**. Add a caption such as “Loads view at 80×24, simulated gateway.” Open the exported image at full size and check that the tabs, selected row, and bottom of the view are legible.

For scripted terminal captures, preserve the terminal grid and draw every glyph in a row on the same baseline. Draw cell backgrounds before text so they cannot clip neighboring glyphs.

## Squash and merge

After review and any applicable CI checks pass, use **Squash and merge** into `master`. Use the PR title as the squash commit subject so each PR adds one readable commit to the main history. Delete the feature branch after merging. Route routine changes to `master` through PRs.

## Release from a tag

`master` is the integration branch for reviewed work. A version tag identifies the exact commit that shipped. Use the latest tagged release for a stable download.

Maintainers prepare the versioned entry in [CHANGELOG.md](CHANGELOG.md) through a PR, then create and push a signed `vX.Y.Z` tag on the tested `master` commit. The release workflow publishes Linux amd64 and arm64 archives, SHA-256 checksums, and the matching changelog entry.
