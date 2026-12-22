# UVM Implementation Blueprint & Status

## Completed Foundation

- [x] `pkg/config/` — `vm.yaml` schema v2 types, neutral defaults, validation (including strict `owner/repo` and traversal protection).
- [x] `pkg/compiler/` — pure config-to-QEMU flag compiler with comma escaping, NVMe, multi-ISO, and ARM64 support.
- [x] `pkg/runtime/` — strict 4-level `<runtimes>/<owner>/<repo>/<version>/<asset-stem>/` resolver, verified GitHub Releases downloader (SHA-256 fail-closed, zip-slip/symlink/size guards, atomic swap), `.uvm-meta.json` dedup, cached runtime catalog, and QMP port allocator.
- [x] `pkg/supervisor/` — process launcher, lazy disk/NVRAM provisioning, ISO validation, and QMP client (deadlines + async event skipping).
- [x] `pkg/doctor/` — WHPX/KVM/HVF probes and 4-level isolated runtime discovery.
- [x] `pkg/template/` — single embedded minimal fallback (`sample-minimal.yaml`, ADR-0001/ADR-0005/ADR-0007) and offline `vm.schema.json`.
- [x] `cmd/uvm/` — `create`, `start`, `stop`, `status`, `logs`, `list` (`vm.yaml`/`vm.yml`), `doctor`, `setup` (`%LOCALAPPDATA%\Programs\uvm\` on Windows), `runtime update`/`list`, `schema`, `version`.
- [x] Repository gates — `AGENTS.md`, `Makefile`, `.editorconfig`, `.golangci.yml` (v2), `.githooks/`, `.github/CODEOWNERS` (`@jetzed/maintainers`), hardened CI (Ubuntu/Windows/macOS, Windows lint, `actionlint`, Markdown link check, SHA-pinned GitHub Actions, tag parity), cross-platform release workflow with SPDX SBOM and build provenance attestations, Dependabot, weekly security-posture workflow, `SECURITY.md`, full Apache 2.0 `LICENSE` + `NOTICE`, `go.yaml.in/yaml/v3`, and ADR-0006 through ADR-0013.

## Deferred / Pending

- [ ] Optional remote template catalog downloader (`uvm template list`).
