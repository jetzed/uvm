# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.12.0] - 2026-12-27

- **Changed (Breaking):**
  - Standardized `catalog.json` (local cache and `catalog/catalog.json`) to `schema: 2` with a single unified `packages[]` array using explicit `kind` (`"cli"` | `"runtime"`) and `install_mode` (`"replace"` | `"side_by_side"`), removing the separate `uvm` / `repos` fields.

## [0.11.0] - 2026-12-27

- **Added:**
  - Portable-by-default execution mode ([ADR-0016](docs/adr/0016-portable-default-and-unified-catalog.md)): running outside the standard install directory automatically stores `machines/`, `runtimes/`, `cache/catalog.json`, and optional `config.yaml` beside the executable (zero marker files or env vars).
  - Full `apt`-style `uvm update` and `uvm upgrade [target] [--check | --dry-run]`: `uvm update` refreshes the unified `catalog.json` (recording both UVM CLI and runtime release state without modifying binaries); `uvm upgrade` upgrades UVM in place and all outdated installed runtimes (or pass `self` or `owner/repo` selectively), using HTTPS-only redirects, fail-closed SHA-256 verification (`digest` / `SHA256SUMS`), traversal/link guards, auto-cleaned temp dirs, and atomic swap (including Windows `.old` rename). See [ADR-0015](docs/adr/0015-self-update-command.md) and [ADR-0016](docs/adr/0016-portable-default-and-unified-catalog.md).
  - Renamed curated and cached catalog files to `catalog/catalog.json` and `catalog.json`.
- **Removed:**
  - Dead GPU selection helpers (`pkg/supervisor/gpu.go`, `gpu_windows.go`, `gpu_other.go`, `gpu_test.go`) left unused after schema v3 removed `graphics.gpu_preference`; retained `mergeEnv` in `launcher.go` and its test in `launcher_test.go`.
- **Changed (Breaking):**
  - Migrated `vm.yaml` contract from schema v2 to schema v3 (`profiles[]` with CSS-style `extends` inheritance, `default: true`, `arch`, `runtime`, `disks`, `firmware`, `env`, and raw QEMU `args[]`) per [ADR-0014](docs/adr/0014-vm-yaml-schema-v3-profiles.md).
  - Simplified `pkg/compiler` to expand raw `profile.Args` directly, removing typed subsystem compiler modules (`accel.go`, `audio.go`, `display.go`, `network.go`, `peripherals.go`, `storage.go`).
  - Isolated per-profile writable UEFI NVRAM variables under `profiles/<slug>/vars.fd` and extracted QMP endpoints from `-qmp` in `profile.Args`.
  - Updated `pkg/template/sample-minimal.yaml`, `pkg/template/vm.schema.json`, and unit tests across `cmd/uvm` and `pkg/*` for schema v3.
  - Documented in `AGENTS.md` that `Build & Test (macos-latest / Go 1.27)` runs as informational only.

## [0.10.0] - 2026-12-22

- **Added:**
  - Support for `.tar.gz` and `.tgz` portable runtime archives in `pkg/runtime/` (stdlib `archive/tar` and `compress/gzip`) with full ADR-0006 guards: SHA-256 verification, entry/byte caps, traversal and symlink/hardlink rejection, atomic directory swap, and shared archive matching in catalog refresh.
  - Cross-platform GitHub Actions release workflow (`.github/workflows/release.yml`) publishing 6 pure-Go archives (`windows`/`linux`/`darwin` × `amd64`/`arm64`), `SHA256SUMS`, an SPDX JSON SBOM (`anchore/sbom-action`), and GitHub build provenance attestations (`actions/attest-build-provenance`).
  - `.github/CODEOWNERS` assigning repository and control-plane ownership to `@jetzed/maintainers`.
  - Additional CI gates: `Lint (windows-latest)`, `Validate Workflows & Docs` (SHA-256-verified `actionlint` + cross-platform `scripts/mdlinkcheck`), and informational `macos-latest` (Go `1.27`) build/test coverage; wired `docs-check` and `workflows-check` into `Makefile`.
  - Offline `uvm schema` and specification link tip printed by `uvm create` for editors and AI tools.
  - Expanded `cmd/uvm` unit tests (`cmd/uvm/commands_test.go`, raising coverage from `18.1%` to `26.8%`).
- **Fixed:**
  - Annotated the two Win32 `WHvGetCapability` `unsafe.Pointer` arguments in `pkg/doctor/whpx_windows.go` for `gosec G103` (caught by Windows `golangci-lint v2.16.0`).
  - Synced `README.md`, `AGENTS.md`, `docs/specification.md`, and `docs/implementation-plan.md` with `.tar.gz`/`.tgz` support, `CODEOWNERS`, SBOM, and new CI gates.

## [0.9.1] - 2026-12-22

- **Fixed:**
  - Restored complete verbatim Apache License 2.0 text (202 lines, including Appendix) in `LICENSE` while keeping attribution in `NOTICE`.
  - Marked `.githooks/pre-commit` and `.githooks/commit-msg` executable (`100755`) for POSIX checkouts.
  - Fixed cross-platform Windows path assumption in `TestCompileLinuxVenus3D` (`filepath.Join`).
  - Resolved `golangci-lint` (`errcheck`, `revive`, `gosec`) findings across `pkg/` and `cmd/uvm/`, including `crypto/rand` usage, tighter directory/file modes (`0750`/`0600`), `ValidateMachineName` guard in `resolveVMDir`, `filepath.Rel` containment check on NVRAM destination copy, and narrow documented `//nolint:gosec` annotations for intentional user CLI paths.
  - Synced `AGENTS.md`, `README.md`, `docs/architecture.md`, and `docs/implementation-plan.md` with the 4-level runtime layout, `Cache` path, `vm.schema.json`, `NOTICE`, and completed ADR-0013 items.
- **Changed:**
  - Updated `.github/workflows/ci.yml` to reuse `go run ./scripts/fmtcheck` and pin `golangci-lint` to `v2.16.0`.

## [0.9.0] - 2026-12-22

- **Added:**
  - Curated external runtime catalog (`catalog/runtimes.json`) referenced by `runtime.DefaultCatalogURL` (overridable/disableable via `catalog_urls: []` in `config.yaml`) and `SECURITY.md` (ADR-0013).
  - VM-local runtime discovery (`<vmDir>/runtimes/` checked before shared store) and interactive install destination prompt (shared store vs. inside VM), plus cached runtime catalog (`runtime-catalog.json`, 7-day staleness tracking) and `uvm runtime update` / `uvm runtime list` commands (ADR-0012).
  - Optional `runtime_sources` and `catalog_urls` in lazy `config.yaml` (no hardcoded third-party repos in Go).
  - Optional `runtime.asset` (exact filename or glob), safe non-source `.zip` selection with explicit ambiguity errors, per-runtime `.uvm-meta.json` provenance files, and SHA-256 deduplication across releases (`pkg/runtime/meta.go`, ADR-0010).
  - Embedded JSON Schema Draft 2020-12 (`pkg/template/vm.schema.json`) exposed offline via `uvm schema`.
  - Portable `uvm start <path/to/vm.yaml>` and `--runtime-dir <dir>` support, lazy read-only `config.yaml` (`default_runtime`), and explicit TTY-only runtime selector with opt-in `vm.yaml` save (`cmd/uvm/interactive.go`).
  - Verified GitHub Releases runtime installer (`pkg/runtime/installer.go`) enforcing HTTPS-only redirects, fail-closed SHA-256 verification (GitHub Release asset `digest` or release checksum sidecar), zip-slip/symlink/size guards, and atomic directory swap with rollback backup, plus unit tests (`pkg/runtime/installer_test.go`).
  - Schema v2 contract validation (`config.SchemaVersion = "2"`) rejecting legacy schema `"1"`, missing runtimes, traversal segments, and invalid memory/disk sizes, formats, firmware, display, audio, pointer, keyboard, and port values.
  - Repository standards and automated gates: `AGENTS.md`, `Makefile`, `.editorconfig`, `.golangci.yml` (v2), `.githooks/`, `.github/dependabot.yml`, `.github/workflows/security-posture.yml`, tag-parity check in CI, and ADR-0006 through ADR-0008.
- **Changed:**
  - **Breaking:** Go module path migrated from `uvm` to `github.com/jetzed/uvm`; `gopkg.in/yaml.v3` migrated to `go.yaml.in/yaml/v3`; CI GitHub Actions pinned to exact 40-char commit SHAs; `LICENSE` expanded to full official Apache 2.0 text (ADR-0013).
  - **Breaking:** Runtime store layout expanded to 4 levels: `<runtimes>/<owner>/<repo>/<version>/<asset-stem>/` (ADR-0011) for package visibility and multi-asset collision safety across `pkg/runtime` and `pkg/doctor`.
  - **Breaking:** `runtime.flavor` now strictly requires `owner/repo`; flat-folder and silent system `PATH` fallbacks were removed from both `pkg/runtime` and `pkg/doctor` (ADR-0006, ADR-0010).
  - **Breaking:** `vm.yaml` schema bumped to `"2"` independently from CLI SemVer; `uvm create` now requires `<name>` and uses `--runtime` / `--runtime-version` / `-f` with zero hardcoded OS profiles or service ports (ADR-0001, ADR-0005, ADR-0007).
  - Windows `uvm setup` install path moved to `%LOCALAPPDATA%\Programs\uvm\` (`FOLDERID_UserProgramFiles`), with atomic binary replacement and environment-variable-based user `PATH` registration.
  - Windows default VM store moved to `%USERPROFILE%\uvm\machines\` (visible user data outside `AppData` and OneDrive-backed `Documents`; see ADR-0009), keeping runtimes and cache under `%LOCALAPPDATA%\uvm\`.
  - Updated `docs/examples/*.yaml` and README quick-start runtime reference from `cmspam/winq-emu` (which only ships `.exe` installers) to `omacom/try-omarchy-windows@v1.0.0` (which ships `winq-emu-alpha10-portable.zip` + SHA-256).
  - Upgraded Go toolchain baseline to `1.26` (`go.mod`) and CI matrix to `1.26`/`1.27` with hardened least-privilege workflows.
- **Fixed:**
  - QMP client (`pkg/supervisor/qmp.go`) now sets read/write deadlines and skips asynchronous QMP `event` frames while waiting for command replies.
  - `uvm list` now detects both `vm.yaml` and `vm.yml` consistently via `config.FindVMConfig`.
  - Escaped commas in `-name`, `process=`, VirtIO-9p `fsdev`/`mount_tag`, and `-serial` arguments; normalized CRLF files to LF so `gofmt` passes cleanly.
  - Note on historical `0.8.1`: `0.8.1` shipped new features/changes and would have been `0.9.0` under strict SemVer `0.y.z` practice; existing tags remain untouched to preserve tag immutability.
- **Removed:**
  - Removed hardcoded OS profile generator (`pkg/template/generator.go`), `--os` flag, and interactive OS wizard in favor of the single embedded minimal template (`pkg/template/sample-minimal.yaml`).

## [0.8.1] - 2026-11-29

- **Added:**
  - Pre-launch validation of configured `storage.isos` paths in `EnsureRuntimeAssets` (fails with clear path error on actual `uvm start`, prints `[DRY-RUN] Warning:` without blocking `--dry-run`).
  - Emulator binary and `qemu-img` discovery inside `uvm doctor` (scanning `%LOCALAPPDATA%\uvm\runtimes` / XDG runtime stores and `PATH`), plus a non-admin Windows `WinHvPlatform.dll` (`WHvGetCapability`) WHPX probe and comprehensive unit tests for `pkg/doctor`.
- **Changed:**
  - Added selective `omitempty` YAML tags on optional/empty fields in `pkg/config/types.go` so generated `vm.yaml` configs match the clean ~40-line style of `docs/examples/` while preserving `gl: false`, `isos: []`, and `logging.enabled: false`.
  - Updated `README.md` Go version badge (`1.23+`) and normalized LF line endings across `docs/architecture.md` and `docs/specification.md`.

## [0.8.0] - 2026-11-29

- **Added:**
  - Minimal validated starter examples in `docs/examples/linux.yaml` and `docs/examples/windows.yaml`, covered by unit tests (`TestDocsExamplesLoadAndCompile`) alongside `docs/specification.md` as the complete maximal schema reference.
- **Changed:**
  - Simplified `uvm create` to either launch the interactive setup wizard (when invoked without a machine name) or quickly scaffold `vm.yaml` with minimal flags (`--os <linux|windows>` and `-f/--force`), keeping `headless` mode and hardware tweaks cleanly declarative inside `vm.yaml`.
  - Standardized default hardware sweet spots for both `linux` and `windows` profiles to `2` vCPUs and `4G` RAM (`40G` Linux / `64G` Windows `qcow2` lazy disks).
  - Fixed table column pipe padding and alignment warnings in `README.md`.
- **Removed:**
  - Removed `pkg/template/sample.yaml`, `pkg/template/embedded.go`, and `GetSample()` from the compiled binary so `pkg/template/generator.go` is the single source of truth.
  - Removed the redundant `uvm init` alias, the `linux-server` profile preset, and hardware/override CLI flags (`--cores`, `--memory`, `--ram`, `--disk-size`, `--disk-format`, `--iso`, `--virtio-iso`, `--host`, `--headless`, `--qmp-port`, `-i`).

## [0.7.0] - 2026-11-29

- **Added:**
  - Host × Guest profile synthesizer (`pkg/template/generator.go`) generating tuned, editable `vm.yaml` configs across Windows, Linux, and macOS (`amd64`/`arm64`) for `linux`, `linux-server`, and `windows` guest profiles with safe compute/storage minimums.
  - NVMe virtual storage compilation (`disk.interface: nvme` via `-drive if=none,id=diskN` + `-device nvme`) for out-of-the-box Windows 10/11 installation without external storage drivers, plus `aarch64` `edk2-aarch64-code.fd` and comma-escaped multi-ISO CD-ROM mounting (`-drive file=...,media=cdrom,readonly=on`, USB optical on ARM64).
  - Safe lazy runtime provisioning (`pkg/supervisor/provision.go`) automatically creating missing relative disks (`qcow2`/`raw`) and copying per-machine UEFI NVRAM (`vars.fd`) on the first real `uvm start`, never on `--dry-run`, while refusing to auto-create missing external/absolute paths.
  - Smart `uvm create` / `uvm init` flags (`--os`, `--cores`, `--memory`/`--ram`, `--disk-size`, `--disk-format`, `--iso`, `--virtio-iso`, `--host`, `--headless`, `-i`/`--interactive`), interactive setup wizard when machine name is omitted, and post-create configuration summary.
  - Comprehensive unit tests covering NVMe/multi-ISO/ARM64 compiler paths, the 12-cell Host × Guest template matrix + Windows VirtIO upgrade path, lazy disk/NVRAM provisioning, and CLI argument/wizard parsing.
- **Changed:**
  - Switched default starter template (`pkg/template/sample.yaml`) and profile defaults to thin-provisioned `qcow2` (`disk.qcow2`, 40G) with safe Linux minimums (2 vCPUs, 4G RAM) and moved initial disk creation from `create`/`init` to first `start`.

## [0.6.0] - 2026-11-29

- **Added:**
  - Config-driven QMP endpoint (`qmp.host`, `qmp.port`, `qmp.socket`) supporting both TCP loopback and UNIX sockets in `vm.yaml`.
  - Free QMP port allocator (`44000-44799`) checking both OS socket availability and existing machine configurations during `init` / `create`.
  - Declarative compiler controls (`machine.*`, `acceleration.backend/kernel_irqchip/cpu_flags`, `graphics.gl`, `storage.disks[].interface/discard`, `network.model`, `peripherals.audio_backend/audio_rate/security_model`, and optional `process_name`).
  - Automatic disk image creation (`qemu-img`) and UEFI NVRAM copy provisioning in `uvm init` / `uvm create`, plus `--force` and `--qmp-port` flags.
  - Cross-platform `uvm doctor` support for macOS (`kern.hv_support`) and XDG/platform-appropriate binary path resolution in `uvm setup`.
  - Comprehensive unit tests covering `template`, `supervisor` (mock QMP & launcher), `runtime` port allocation, `compiler` cross-platform profiles, and CLI flag parsing.
- **Changed:**
  - Removed hardcoded `-accel whpx`, fixed `-smp` total vCPU calculation (`cores * sockets * threads`), and made `-name` process attribute opt-in via `process_name`.
  - Updated `uvm logs` and `LaunchOptions.LogFile` to support configurable relative and absolute file paths.
  - Aligned GitHub Actions CI matrix with Go `1.23` / `1.24`, split POSIX `-race` and Windows test jobs, and refreshed repository documentation.
- **Fixed:**
  - Fixed `uvm status` and `uvm stop` always targeting hardcoded `127.0.0.1:4444` instead of each VM's QMP endpoint.
  - Fixed `uvm start -c <file>` flag parsing bug where the config path was misread as the positional machine target.
  - Fixed `init`/`create` missing RFC 1123 name validation and silent overwrites of existing configs.
  - Fixed serial logging emitting `-serial` flags when `logging.enabled` was `false`.
- **Removed:**
  - Removed redundant `--debug` / `-d` flag, unused `DebugMode` field, dead `GlobalConfig` / `RegistriesConfig` structs, and deprecated `peripherals.serial_log`.

## [0.5.0] - 2026-11-29

- **Added:**
  - Dual logging architecture: optional QEMU hypervisor process log (`qemu.log`) and guest serial console stream (`serial0.log`).
  - Opt-in declarative logging configuration (`logging:` section in `vm.yaml`).
  - RFC 1123 machine name validation (1-63 alphanumeric characters, hyphens, and underscores).
  - Host process and window title identity via `-name <name>,process=uvm-<name>`.
  - Internal version reflection package (`pkg/version`) with build-time ldflags injection.
  - Documented machine configuration template (`sample.yaml`) with practical defaults.
  - CLI `uvm create` command alias alongside `uvm init`.
- **Changed:**
  - Enhanced CLI `uvm logs <machine>` with `--serial` (`-s`) flag to inspect guest kernel serial console.
  - Reverted artificial instance lock files in strict adherence to ADR-0002 (kernel-level QEMU block layer image locking).

## [0.4.0] - 2026-11-28

- **Added:**
  - Unified Command Line Interface (`uvm start`, `uvm stop`, `uvm status`, `uvm logs`, `uvm init`, `uvm list`).
  - Pre-flight hardware virtualization diagnostic engine (`uvm doctor`) verifying WHPX and KVM hypervisor capabilities.
  - Cross-platform GitHub Actions continuous integration workflow testing on Ubuntu and Windows with Go 1.22, 1.23, and 1.24.
  - Minimal virtual machine template generator (`uvm init <name>`).

## [0.3.0] - 2026-11-15

- **Added:**
  - Stateless QMP (QEMU Machine Protocol) client for ACPI powerdown and status telemetry over TCP/Unix sockets.
  - Portable emulator runtime resolver supporting isolated user-space runtimes in `%LOCALAPPDATA%\uvm\runtimes` and system PATH.
  - Dual execution supervisor supporting interactive synchronous console execution (CLI) and detached windowless execution (`w.exe` GUI).

## [0.2.0] - 2026-11-04

- **Added:**
  - Modular QEMU flag compiler compiling declarative configurations into verified emulator arguments.
  - CPU topology compiler (cores, sockets, threads, host CPU passthrough).
  - Memory allocator with dynamic VirtIO ballooning and free page reporting.
  - Hypervisor accelerator profiles (`raw-native`, `hyperv-safe`, `hyperv-perf`, `tcg`).
  - Venus 3D Vulkan/OpenGL acceleration and VirtIO GPU display pipeline.
  - VirtIO-Sound audio backend and VirtIO-Net user-mode port forwarding engine.
  - Parity test suite verifying compiled argument equivalence.
  - Declarative VM schema definition (`pkg/config/types.go`) and parser (`pkg/config/loader.go`).

## [0.1.0] - 2026-10-12

- **Added:**
  - Architecture Decision Records (ADRs 0001 through 0005) establishing decoupled templates, stateless QMP supervision, and native block layer locking.
  - Core architecture specification (`docs/architecture.md`) and CLI contract (`docs/specification.md`).
  - QEMU flag compiler hardware specification (`docs/qemu-flag-compiler-spec.md`).
  - Repository initialization with Apache License 2.0 and standard `.gitignore`.
