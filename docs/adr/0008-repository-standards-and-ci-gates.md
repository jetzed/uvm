---
status: accepted
date: 2026-12-21
---

# 8. Repository Standards, Toolchain Support, and Automated CI Gates

## Context

The repository had CRLF working-tree drift breaking `gofmt` on 15 Go files, EOL Go versions (`1.23`/`1.24`) in `go.mod` and CI, floating GitHub Actions tags (`@v4`/`@v5`), no `permissions:`/`timeout-minutes`/`concurrency:` in CI, no linter config, no dependency-update config, no single task entry point, no `AGENTS.md`, and silent version overriding on tag builds.

## Decision

1. **Supported Go Toolchain (N-2 Policy):** Target `go 1.26` in `go.mod` and test Go `1.26` and `1.27` in CI (the two actively supported major releases as of 2026-12-21).
2. **Single Task Entry Point:** `Makefile` wraps `fmt`, `fmt-check`, `vet`, `lint`, `test`, `test-race`, `build`, `vuln`, `secrets`, `install-hooks`, and `check`.
3. **Formatting & Linting:** `.editorconfig` + `.gitattributes` enforce UTF-8/LF; `.golangci.yml` uses schema `version: "2"` with `gosec`, `misspell`, `revive`, and `gofmt`.
4. **Hardened CI & Release Parity:** `.github/workflows/ci.yml` sets `permissions: contents: read`, `concurrency`, explicit `timeout-minutes`, checks `gofmt -l .`, runs `go test -race` (POSIX) / `-cover` (Windows), verifies git tag == `pkg/version/version.go` == `CHANGELOG.md` entry on `v*` tags, and runs `golangci-lint`.
5. **Freshness & Security Posture:** `.github/dependabot.yml` manages weekly `gomod` and `github-actions` updates; `.github/workflows/security-posture.yml` runs weekly read-only `govulncheck`.
6. **Local Hooks:** `.githooks/pre-commit` (gofmt, optional `gitleaks`, `go vet`) and `.githooks/commit-msg` (Conventional Commits), installed via `make install-hooks`.
7. **Agent Instructions & Review Interval:** Root `AGENTS.md` stands alone with a 1-month standards-review interval.
8. **Deferred Online Actions:**
   - Pin all GitHub Actions references currently marked `# TODO(pin-sha)` to exact 40-char commit SHAs once online.
   - Migrate deprecated `gopkg.in/yaml.v3` to its official maintained successor `go.yaml.in/yaml/v3` once online (`go get go.yaml.in/yaml/v3`).
   - Add `CODEOWNERS` only after explicit owner confirmation from the maintainer.

## Consequences

- **Positive:** Mechanically enforced formatting, static checks, tag integrity, security posture monitoring, and reproducible onboarding.
- **Negative:** SHA pinning and `go.yaml.in/yaml/v3` migration remain pending until run with network access.

## Sources (Verified 2026-12-21)

- Go Release History / Support Policy: https://go.dev/doc/devel/release
- `golangci-lint` v2 configuration schema: https://golangci-lint.run/docs/configuration/file/
- `go.yaml.in/yaml/v3` successor to `gopkg.in/yaml.v3`: https://pkg.go.dev/go.yaml.in/yaml/v3
- `AGENTS.md` cross-tool standard (AAIF / Linux Foundation).
