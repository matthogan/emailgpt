# Security Scanning

`emailgpt` uses a small Go-focused quality and security stack rather than relying on one scanner to cover every risk.

## Local Commands

```bash
make test
make vet
make lint
make security-check
make security-report
```

Install the optional local tools with:

```bash
make install-tools
```

The local stack is:

| Need | Tool |
|---|---|
| Unit and integration correctness | `go test ./...` |
| Standard Go static checks | `go vet ./...` |
| General linting and maintainability checks | `golangci-lint run ./...` with `.golangci.yml` |
| Go-specific security pattern checks | `gosec ./...` |
| Reachable Go vulnerability checks | `govulncheck ./...` |
| GitHub-native semantic SAST | CodeQL workflow |

## CI Policy

The GitHub CI workflow fails on formatting, tests, vet, lint, security checks, vulnerability checks, and build failures.

CI and release workflows pin Go `1.26.4` so blocking `govulncheck` does not fail on known standard-library vulnerabilities fixed in later Go patch releases.

`golangci-lint` starts with high-signal checks: `govet`, `ineffassign`, `staticcheck`, and `unused`. Add noisier linters such as `errcheck` after the existing CLI output and close-path conventions are made explicit.

`make security-check` is the blocking security target. It runs `gosec ./...` and `govulncheck ./...`; a non-zero result fails CI and release workflows.

`make security-report` remains available as a local diagnostic target. It runs the same scanners in a non-blocking mode so findings can be explored without interrupting a shell workflow.

CodeQL runs as a separate workflow and reports findings through GitHub code scanning alerts.

## Optional Platforms

SonarQube or SonarCloud can be added later if the project needs a central dashboard, quality gates, PR decoration, and governance reporting. Semgrep is a good follow-up when custom policy-as-code rules are needed.
