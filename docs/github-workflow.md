# GitHub Workflow

This repository keeps ordinary Go tooling as the source of truth and uses GitHub for review, CI, security alerts, and releases.

## Branches and Pull Requests

Use a small branch model:

```text
main       protected and always releasable
feature/*  short-lived feature branches
fix/*      short-lived fix branches
vX.Y.Z     semantic release tags
```

Recommended branch protection for `main`:

- Require pull requests before merging.
- Require the `Go CI` and `CodeQL` checks to pass.
- Require at least one review before merging when more than one maintainer is active.
- Disallow force pushes.

Avoid a long-lived `develop` branch unless the project needs release trains.

## Local Development

Use the same commands locally that CI uses:

```bash
make ci
```

For faster edit/test cycles:

```bash
make test-fast
make vet
make lint
```

Install optional scanner tools with:

```bash
make install-tools
```

## GitHub Authentication

Prefer SSH remotes for development:

```bash
git remote set-url origin git@github.com:<owner>/emailgpt.git
ssh-keygen -t ed25519 -C "your-email@example.com"
```

For HTTPS, use GitHub CLI or Git Credential Manager rather than storing tokens in shell scripts:

```bash
gh auth login
```

For private Go modules, configure `GOPRIVATE` so private module paths are not sent through the public Go proxy/checksum database:

```bash
go env -w GOPRIVATE=github.com/<owner>/*
```

## CI and Security

The `Go CI` workflow pins Go `1.26.4` and runs `make ci`, which includes formatting, `go vet`, race/coverage tests, `golangci-lint`, blocking `gosec`, blocking `govulncheck`, and a full package build.

The release workflow runs the same blocking `make ci` target before GoReleaser publishes release assets.

Dependabot tracks Go module and GitHub Actions updates. CodeQL runs separately and reports findings as GitHub code scanning alerts.

Use least-privilege workflow permissions. The normal CI workflow only needs `contents: read`; the release workflow uses `contents: write` because it creates GitHub releases.

## Releases

Application releases are tag-driven:

```bash
git tag v0.1.0
git push origin v0.1.0
```

The release workflow runs GoReleaser using the checked-in `.goreleaser.yaml`, builds platform archives, creates checksums, and publishes a GitHub release.

For public Go libraries, remember that v2 and later normally require semantic import versioning, such as `module github.com/<owner>/<repo>/v2`.
