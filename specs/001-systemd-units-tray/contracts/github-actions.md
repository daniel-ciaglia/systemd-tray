# Contract: GitHub Actions Release Workflow

**File**: `.github/workflows/release.yml`
**Branch**: `001-systemd-units-tray`
**Date**: 2026-03-15

---

## Trigger Contract

```
on:
  push:
    tags:
      - 'v*.*.*'
```

- Workflow fires exactly once per semver tag push.
- Tags MUST follow `vMAJOR.MINOR.PATCH` (e.g., `v1.0.0`, `v0.3.1`).
- Pre-release tags (`v1.0.0-beta.1`) are also matched — acceptable for early releases.
- Manual workflow dispatch is NOT included; all releases are tag-driven.

---

## Permissions

```yaml
permissions:
  contents: write
```

Required for `softprops/action-gh-release@v2` to create the GitHub Release entry
and upload assets. The default `GITHUB_TOKEN` has `contents: read` only.

---

## Job: `release`

### Runner

```
runs-on: ubuntu-24.04
```

Pinned to `ubuntu-24.04` (not `ubuntu-latest`) for build reproducibility.
Ubuntu 24.04 (noble) provides GTK4 packages in its default apt repos.

### Environment (job-level)

```yaml
env:
  CGO_ENABLED: "1"
  GOARCH: "amd64"
  GOOS: "linux"
```

Inherited by all steps. Ensures every `go` and `task` invocation builds for
`linux/amd64` with CGO enabled. amd64 is the only supported target.

### Steps (ordered)

| Step | Action / Command | Notes |
|---|---|---|
| Checkout | `actions/checkout@v4` with `fetch-depth: 0` | Full history required for `git describe --tags` |
| Install system deps | `apt-get install -y libgtk-4-dev gobject-introspection pkg-config` | GTK4 CGO headers |
| Setup Go | `actions/setup-go@v6` with `go-version: '1.26'` | Caches module downloads |
| Install Task | `go install github.com/go-task/task/v3/cmd/task@latest` | Taskfile runner |
| Install golangci-lint | official install script | Pinned to latest stable |
| Install gofumpt | `go install mvdan.cc/gofumpt@latest` | Required by `task fmt` |
| Build release | `task release` | Runs clean → fmt → lint → build → tarball + sha256 |
| Upload release | `softprops/action-gh-release@v2` with `files: dist/*.tar.gz\ndist/*.sha256` | Creates GitHub Release |

### Artifact contract

| File | Description |
|---|---|
| `dist/systemd-tray-<version>-linux-amd64.tar.gz` | Release tarball |
| `dist/systemd-tray-<version>-linux-amd64.tar.gz.sha256` | SHA-256 checksum |

Tarball contents:
```
systemd-tray-<version>/
├── systemd-tray          # compiled binary
├── systemd-tray.desktop  # XDG launcher
├── systemd-tray.svg      # scalable app icon
├── com.example.systemd-tray.policy  # polkit action definition
├── README.md
└── LICENSE
```

---

## Job: `test` (separate, not part of release)

The `release` job does NOT run tests. A separate `test` job runs on every push and
pull request:

```
on: [push, pull_request]
```

- Runs only unit tests (`./tests/unit/...`) — integration tests require a live
  systemd session not available on hosted runners.
- Uses the same `ubuntu-24.04` runner and the same apt dependencies.
- The `release` job implicitly relies on the tag commit having passed this CI check.

---

## Version Detection Contract

`task release` internally runs `git describe --tags --always --dirty` to determine
the `VERSION` variable. This requires:
- `fetch-depth: 0` in `actions/checkout` (full tag history present).
- The triggering tag to be a proper annotated or lightweight tag reachable from HEAD.

If `git describe` returns a dirty suffix (e.g., `v1.0.0-dirty`), the release MUST
fail at the `task build` step via a Taskfile validation rule. Release artifacts MUST
only be built from a clean working tree.

---

## Security Contract

- The workflow uses `GITHUB_TOKEN` only (no external secrets required for release).
- No `--no-verify` or bypass flags are permitted.
- `softprops/action-gh-release@v2` is pinned to a specific version tag (not `@main`
  or `@latest`) to prevent supply-chain substitution.
- Third-party actions are pinned to their published version tags.

---

## Reproducibility Contract

- The runner (`ubuntu-24.04`) and Go version (`1.26`) are pinned.
- The output binary name and tarball name include the version string.
- The SHA-256 file MUST be uploaded alongside the tarball in every release.
- Rebuilding from the same tag on the same runner MUST produce a bit-for-bit identical
  tarball (no timestamps or random seeds in build artifacts).
