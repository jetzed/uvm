# AGENTS.md

Standalone engineering instructions for humans and AI coding agents working in `uvm`.

Standards last reviewed: 2026-12-21
Review interval: 1 month

> **Session-start review rule:** Compare today's date with `Standards last reviewed` + `Review interval` (offline). If overdue, mention it once briefly, continue the user's task, and only run a review if approved. If postponed, record the postponement date and wait another interval before asking again.

## 1. Stack & Single Command Entry Point

- **Language / Runtime:** Go (`go 1.26` in `go.mod`; CI tests Go `1.26` and `1.27`).
- **Task Entry Point:** `Makefile`
  - `make check` — full local gate (`fmt-check`, `vet`, `test`, `build`, `docs-check`).
  - `make fmt` / `make fmt-check` — format or check formatting with `gofmt`.
  - `make vet` — run `go vet ./...`.
  - `make lint` — run `golangci-lint run ./...` (config: `.golangci.yml`, schema v2).
  - `make test` / `make test-race` — run unit tests (`-race` on POSIX/CGO).
  - `make vuln` — run `govulncheck ./...`.
  - `make secrets` — run `gitleaks detect --source . --redact`.
  - `make install-hooks` — activate `.githooks/` (`core.hooksPath`).
- **CLI Binary:** `./cmd/uvm` (Windows self-install: `%LOCALAPPDATA%\Programs\uvm\`, Linux: `$XDG_BIN_HOME` or `~/.local/bin/`).

## 2. Layout & Boundaries

- `cmd/uvm/` — CLI routing, flag parsing, and `uvm setup` (calls into `pkg/*`).
- `pkg/config/` — `vm.yaml` schema v3 types, profiles/inheritance (`profiles.go`), neutral defaults, validation, path rules (`ParseRepoFlavor`, `ValidatePathSegment`).
- `pkg/compiler/` — pure function expanding `config.ProfileConfig.Args` into QEMU CLI flags.
- `pkg/runtime/` — strict 4-level runtime resolver (`<runtimes>/<owner>/<repo>/<version>/<asset-stem>`), verified GitHub Releases installer, `.uvm-meta.json` dedup, QMP port allocation.
- `pkg/supervisor/` — process launcher, lazy disk/NVRAM provisioning, ISO validation, QMP client (TCP/Unix, deadlines, async event skipping).
- `pkg/doctor/` — host hypervisor probes (WHPX/KVM/HVF) and 4-level isolated runtime checks.
- `pkg/template/` — single embedded minimal OS-agnostic fallback template (`sample-minimal.yaml`) and JSON Schema (`vm.schema.json`).
- `pkg/updater/` — SemVer 2.0.0 comparator and three-way verified self-upgrader (`uvm update` / `uvm upgrade`, ADR-0015).
- `pkg/version/` — SemVer constant matching git tags and `CHANGELOG.md`.
- `docs/adr/` — immutable Architecture Decision Records (MADR format); supersede accepted records with a new ADR rather than editing them.
- `docs/examples/` — external non-embedded example configs validated by tests.

## 3. Invariants (Never Violate)

- **Never** commit secrets, keys, state files, VM images, logs, `.pid`, or `.lock` files.
- **Never** edit accepted ADRs (`0001`–`0016`); supersede with a new numbered ADR.
- **Never** introduce OS-specific presets or hardcoded guest service ports into Go code or `pkg/template/sample-minimal.yaml` (ADR-0001, ADR-0005, ADR-0007).
- **Never** fall back to flat `<flavor>-<version>` folders or system `PATH` when locating QEMU or `qemu-img` (ADR-0006).
- **Never** extract downloaded runtime archives without verified SHA-256 checksums, HTTPS-only redirects, zip-slip/symlink/size guards, and atomic directory swap (ADR-0006).
- **Never** bypass hooks/checks, delete/skip failing tests, or loosen lint rules to turn CI green.
- **Never** rewrite published git tags or bump `patch` for new features/breaking changes.
- **Never** force-push, merge, tag, or push without explicit user approval.

## 4. How to Make a Change

1. Read relevant ADRs in [docs/adr/README.md](docs/adr/README.md) before altering architecture or contracts.
2. Verify new dependencies, versions, and tool flags live against official upstream docs before adding them.
3. Bump `config.SchemaVersion` independently from CLI SemVer whenever the `vm.yaml` contract breaks.
4. Keep `docs/examples/`, [README.md](README.md), and [docs/specification.md](docs/specification.md) in sync with code.
5. Run `make check` (and `make lint` / `make vuln` / `make secrets` when installed) before calling work done.

## 5. Enforced vs. Guidance

- **Mechanically enforced:** `gofmt`, `go vet`, unit tests (`-race` in POSIX CI), tag-to-`version.go`-to-`CHANGELOG.md` parity in CI, `golangci-lint` (Ubuntu and Windows CI), `actionlint` (CI), Markdown link check (CI & `make docs-check`), weekly `govulncheck` (CI), `.githooks/pre-commit` and `.githooks/commit-msg` (after `make install-hooks`), `gitleaks` (when installed), schema v3 & runtime path/checksum validation tests.
- **Guidance only:** architectural intent in prose, manual host-side GitHub settings (branch/tag protection, required checks, push protection), and code review conventions.

## 6. Recorded Exclusions & Deferred Items

- **CODEOWNERS:** `.github/CODEOWNERS` assigns repository and control-plane ownership to `@jetzed/maintainers`.
- **No containers / deployment pipelines:** N/A (single portable CLI binary).
- **No remote template catalog downloader yet:** deferred (see `docs/templates.md`).
- **Non-blocking `macos-latest` CI job:** `Build & Test (macos-latest / Go 1.27)` runs as informational only (not required on `protect-main`) due to runner queue timeouts and no current macOS priority; do not make it required without approval.

## 7. Standards Review Procedure

Re-verify every decision in [docs/adr/0008-repository-standards-and-ci-gates.md](docs/adr/0008-repository-standards-and-ci-gates.md) and [docs/adr/0013-module-identity-and-default-catalog.md](docs/adr/0013-module-identity-and-default-catalog.md) against current official upstream sources; report only meaningful changes (EOL/deprecation, successor, security, major standard shifts); apply changes only with approval via a new ADR; then update `Standards last reviewed`.

## 8. Deeper Docs

- [README.md](README.md) — quick start and directory layout.
- [docs/architecture.md](docs/architecture.md) — subsystem design.
- [docs/specification.md](docs/specification.md) — full `vm.yaml` schema v3 and CLI contract.
- [docs/adr/README.md](docs/adr/README.md) — ADR index.
