# Feature 001: Blocking CI Security Checks

## Status

Complete.

Implemented in:

- `Makefile`
- `.github/workflows/go-ci.yml`
- `.github/workflows/release.yml`
- `docs/security-scanning.md`
- `docs/github-workflow.md`
- `docs/configuration.md`
- `go.mod`

Verification completed:

- `go mod tidy`
- `make ci`
- `make security-report`
- `git diff --check`

## Problem

The project has useful security tooling, but the evaluation notes that security reporting can be non-blocking. A report-only target is useful locally, but CI and release paths should fail on high-confidence problems so regressions are not published.

## Goal

Add a blocking CI security path for pull requests, `main`, and releases.

## Non-Goals

- Do not make every advisory or low-confidence lint warning fail the build immediately.
- Do not remove non-blocking report generation.
- Do not require a commercial scanner.

## Proposed Behavior

Introduce distinct Make targets:

```make
ci: fmt-check vet lint test security-check

security-check:
	gosec ./...
	govulncheck ./...

security-report:
	-gosec ./...
	-govulncheck ./...
```

CI should call the blocking target. Local reporting can remain non-blocking for exploratory use.

## CI Scope

Required on:

- pull requests
- pushes to `main`
- release/tag workflow before GoReleaser publishes assets

## Acceptance Criteria

- CI fails if `gosec` exits non-zero in the blocking path.
- CI fails if `govulncheck` exits non-zero in the blocking path.
- A separate report target remains available for local diagnostics.
- README or security-scanning docs explain which checks are blocking.
- Existing `make test`, `make vet`, and `make build` behavior is preserved.

## Test Plan

- Run `make ci` locally.
- Confirm a deliberately failing `gosec` fixture fails `security-check`.
- Confirm `security-report` still completes and reports findings without failing the shell target.
- Confirm GitHub Actions uses the blocking target.

## Risks

Security scanners can introduce noisy failures. Start with current code passing, then treat new failures as release blockers.
