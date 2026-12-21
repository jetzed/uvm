# UVM Implementation Blueprint & Status

## Completed Foundation

- [x] `pkg/config/` — `vm.yaml` schema v2 types, neutral defaults, validation (including strict `owner/repo` and traversal protection).
- [x] `pkg/compiler/` — pure config-to-QEMU flag compiler with comma escaping, NVMe, multi-ISO, and ARM64 support.
- [x] `pkg/runtime/` — strict `<runtimes>/<owner>/<repo>/<version>/` resolver, verified GitHub Releases downloader (SHA-256 fail-closed, zip-slip/symlink/size guards, atomic swap), and QMP port allocator.
- [x] `pkg/supervisor/` — process launcher, lazy disk/NVRAM provisioning, ISO validation, and QMP client (deadlines + async event skipping).
- [x] `pkg/doctor/` — WHPX/KVM/HVF probes and 3-level isolated runtime discovery.
- [x] `pkg/template/` — single embedded minimal fallback (`sample-minimal.yaml`, ADR-0001/ADR-0005/ADR-0007).
- [x] `cmd/uvm/` — `create`, `start`, `stop`, `status`, `logs`, `list` (`vm.yaml`/`vm.yml`), `doctor`, `setup` (`%LOCALAPPDATA%\Programs\uvm\` on Windows), `version`.
- [x] Repository gates — `AGENTS.md`, `Makefile`, `.editorconfig`, `.golangci.yml` (v2), `.githooks/`, hardened CI with tag parity, Dependabot, weekly security-posture workflow, ADR-0006 through ADR-0008.

## Deferred / Pending

- [ ] Pin GitHub Actions `# TODO(pin-sha)` entries to exact commit SHAs when online.
- [ ] Migrate deprecated `gopkg.in/yaml.v3` to `go.yaml.in/yaml/v3` when online.
- [ ] Add `CODEOWNERS` after explicit maintainer confirmation.
- [ ] Optional remote template catalog downloader (`uvm template list`).
