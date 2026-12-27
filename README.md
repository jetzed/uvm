# UVM — Unified Virtual Machine Manager

[![Go Version](https://img.shields.io/badge/Go-1.26%2B-blue.svg)](https://go.dev)
[![Platform](https://img.shields.io/badge/Platform-Windows%20%7C%20Linux%20%7C%20macOS-lightgrey.svg)](#standard-directory-hierarchy)
[![License](https://img.shields.io/badge/License-Apache%202.0-green.svg)](LICENSE)

> **UVM (Unified Virtual Machine Manager)** is a lightweight, cross-platform CLI tool for orchestrating QEMU-based virtual machines using declarative `vm.yaml` bundles (schema v3 profiles + raw QEMU args), isolated verified runtimes, native block-layer locking, and stateless QMP control.

---

## Highlights

- **Strict Repo-Scoped Runtimes:** Resolves emulators exclusively from `<runtimes>/<owner>/<repo>/<version>/` (or explicit `runtime.executable`), with fail-closed SHA-256 verification when fetching portable `.zip`, `.tar.gz`, or `.tgz` releases from GitHub Releases over HTTPS (no flat-folder or `PATH` fallback).
- **Agnostic Core Engine (ADR-0001 / ADR-0005 / ADR-0014):** Zero hardcoded OS presets or guest service ports in Go code; `uvm create` scaffolds a single neutral, embedded `sample-minimal.yaml`.
- **Pure Stateless Bundles:** No `.lock` or `.pid` files. Concurrency safety uses QEMU's native block locking (`file.locking=on`); lifecycle status and graceful shutdown use QMP (`query-status`, `system_powerdown`).
- **Lazy Provisioning:** Missing relative disks and per-machine UEFI NVRAM files are initialized on the first real `uvm start`, never on `--dry-run`. Configured ISOs are validated before launch.

---

## Standard Directory Hierarchy

| Component | Windows | Linux / macOS |
| :-------- | :------ | :------------ |
| **CLI Binary (`uvm setup`)** | `%LOCALAPPDATA%\Programs\uvm\` (`FOLDERID_UserProgramFiles`) | `$XDG_BIN_HOME` (default `~/.local/bin/`) |
| **Runtimes** | `%LOCALAPPDATA%\uvm\runtimes\<owner>\<repo>\<version>\<asset-stem>\` | `$XDG_DATA_HOME/uvm/runtimes/<owner>/<repo>/<version>/<asset-stem>/` |
| **Machines** | `%USERPROFILE%\uvm\machines\<vm-name>\` | `$XDG_DATA_HOME/uvm/machines/<vm-name>/` |
| **Cache** | `%LOCALAPPDATA%\uvm\cache\` | `$XDG_CACHE_HOME/uvm/` |

> **Portable-by-default (ADR-0016):** When running outside the standard install directory above, UVM operates in portable mode automatically—storing `machines/`, `runtimes/`, `cache/catalog.json`, and optional `config.yaml` directly beside the executable with zero OS-folder writes. Run `uvm setup` to install/upgrade into the standard user directory.

> **CI note:** Automated CI runs tests on `ubuntu-latest`, `windows-latest`, and `macos-latest`, lints on both Ubuntu and Windows (`golangci-lint`), validates workflows (`actionlint`), and checks local Markdown links. Releases publish cross-platform archives, `SHA256SUMS`, an SPDX JSON SBOM, and GitHub build provenance attestations.

---

## Quick Start

```bash
# Install/upgrade running binary into standard per-user executable folder
uvm setup [--force]

# Refresh unified catalog.json (UVM + runtimes, no binary changes, apt-style)
uvm update

# Upgrade UVM and outdated installed runtimes (or selective: 'self' / 'owner/repo')
uvm upgrade --check
uvm upgrade
uvm upgrade self
uvm upgrade omacom/try-omarchy-windows

# Verify host hypervisor (WHPX / KVM / HVF) and isolated runtime store
uvm doctor

# Create a minimal schema v3 VM bundle (optionally specify runtime repo, tag, and asset glob)
uvm create my-vm --runtime omacom/try-omarchy-windows --runtime-version v1.0.0 --runtime-asset "winq-emu-*-portable.zip"

# Preview compiled QEMU arguments (accepts VM name, directory, or direct path to vm.yaml)
uvm start my-vm --dry-run
uvm start my-vm --profile light --dry-run
uvm start ./vm.yaml --runtime-dir ./runtimes --dry-run

# Refresh & inspect the cached runtime catalog (7-day staleness tracking)
uvm runtime update
uvm runtime list

# Print machine-readable JSON Schema v3 offline (for editors and AI tools)
uvm schema

# Launch VM (first real start creates disk.qcow2 & copies per-profile UEFI NVRAM if missing)
uvm start my-vm

# Inspect status / gracefully shut down via QMP
uvm status my-vm
uvm stop my-vm

# View hypervisor or guest serial logs under profiles/<profile>/
uvm logs my-vm
uvm logs my-vm --serial
```

---

## Development

```bash
# Run formatting check, vet, unit tests, and build
make check

# Activate local git hooks (.githooks/pre-commit and commit-msg)
make install-hooks

# Scan repository and history for secrets (requires gitleaks)
make secrets
```

---

## Documentation

- [Architecture & System Design](docs/architecture.md)
- [Architecture Decision Records (ADRs)](docs/adr/README.md)
- [QEMU Flag Compiler Reference](docs/qemu-flag-compiler-spec.md)
- [CLI & `vm.yaml` Schema v3 Specification](docs/specification.md)
- [External Example Configs (`linux.yaml` / `windows.yaml`)](docs/examples/linux.yaml)
- [Templates & External Catalog Plan](docs/templates.md)
- [Implementation Blueprint](docs/implementation-plan.md)
- [Agent Instructions (`AGENTS.md`)](AGENTS.md)
- [Changelog](CHANGELOG.md)

---

## License

Licensed under the [Apache License, Version 2.0](LICENSE). See [NOTICE](NOTICE) for copyright attribution.
