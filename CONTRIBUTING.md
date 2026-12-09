# Contributing

## Setup

Go 1.27+ and git. `make run` builds and starts the app, `make check` runs
everything CI runs.

## Layout

| path | what |
|---|---|
| `cmd/agentalaya` | command line entry point |
| `internal/session` | agent-independent model and the `Provider` interface |
| `internal/provider/claude` | reads Claude Code sessions |
| `internal/app` | combines providers with git and process info |
| `internal/tui` | the interface (Bubble Tea) |
| `internal/columns` | every table column; add new ones here |
| `internal/config`, `internal/gitinfo`, `internal/terminal` | what they say |

To support another agent, implement `session.Provider` in
`internal/provider/<name>` and register it in `cmd/agentalaya/main.go`.

## Rules

- Providers are **read-only** towards the agent's data. `scripts/guard.sh`
  enforces it.
- The repository is public: test data must be made up. Never paste real
  conversations or paths.
- Text from transcripts is untrusted: pass it through `session.Clean` before
  printing it.
- Run external commands with an argument list, not through a shell.

## CI

Every push and pull request runs:

| job | checks |
|---|---|
| lint | `go.mod` tidy, golangci-lint, read-only and personal-data guard |
| test | `go vet` and race-detector tests on Linux and macOS |
| vulnerabilities | govulncheck |
| build | all release binaries (macOS and Linux, amd64 and arm64) |

Dependabot proposes dependency and action updates weekly.

## Releasing

```sh
git tag v0.1.0
git push origin v0.1.0
```

The release workflow runs the full CI again and, if it passes, publishes the
binaries and checksums to GitHub Releases.
