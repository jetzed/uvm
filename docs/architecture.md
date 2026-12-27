# UVM Architecture & System Design

## 1. Core Philosophy

UVM (**Unified Virtual Machine Manager**) separates mechanism from policy and trusts native OS/QEMU primitives:

1. **Unopinionated Core (ADR-0001, ADR-0005, ADR-0007):** Zero hardcoded OS presets, runtime repositories, or guest service ports exist in Go code. `uvm create <name>` copies the single embedded minimal fallback (`pkg/template/sample-minimal.yaml`).
2. **Pure Machine Bundles (ADR-0002, ADR-0003):** No `.pid` or `.lock` files. Concurrency safety uses QEMU's native block locking (`file.locking=on`); state inspection and graceful ACPI shutdown use QMP.
3. **Strict Repo-Scoped Verified Runtimes (ADR-0006, ADR-0011):** Emulator binaries resolve exclusively from `runtime.executable` or `<runtimes>/<owner>/<repo>/<version>/<asset-stem>/` (no silent flat-folder, 3-level, or `PATH` fallback). Missing runtimes are downloaded from GitHub Releases over HTTPS with fail-closed SHA-256 verification, `.uvm-meta.json` provenance, SHA-256 dedup, and atomic swap.
4. **Lazy Provisioning:** Read-only UEFI code (`code.fd`) is shared from the runtime. Missing relative disks and per-machine NVRAM variables are created on the first real `uvm start`, never on `--dry-run`.

## 2. Standard Directory Hierarchy

### Windows (Microsoft Known Folders)

- **CLI Binary (`FOLDERID_UserProgramFiles`):** `%LOCALAPPDATA%\Programs\uvm\uvm.exe`
- **User-Visible Machines (ADR-0009):** `%USERPROFILE%\uvm\machines\<name>\` (`vm.yaml`, disks, NVRAM, optional logs — outside `AppData` and OneDrive-backed `Documents`)
- **App-Managed Data (`FOLDERID_LocalAppData`):**
  - `%LOCALAPPDATA%\uvm\runtimes\<owner>\<repo>\<version>\<asset-stem>\` (isolated emulator binaries, firmware, `.uvm-meta.json`)
  - `%LOCALAPPDATA%\uvm\cache\`

### Linux / macOS (XDG Base Directory)

- **CLI Binary:** `$XDG_BIN_HOME/uvm` (default: `~/.local/bin/uvm`)
- **Machines:** `$XDG_DATA_HOME/uvm/machines/<name>/`
- **Runtimes:** `$XDG_DATA_HOME/uvm/runtimes/<owner>/<repo>/<version>/<asset-stem>/`
- **Cache:** `$XDG_CACHE_HOME/uvm/`

## 3. Go Subsystem Architecture

```text
cmd/uvm/            # CLI routing, flag parsing, atomic self-install (`uvm setup`), `runtime`/`schema` commands
pkg/
├── config/         # Schema v3 types, profiles/inheritance, neutral defaults, validation, ParseRepoFlavor
├── compiler/       # Pure profile.Args -> QEMU argv expander
├── runtime/        # Strict 4-level resolver, verified installer, .uvm-meta.json dedup, catalog cache, QMP ports
├── supervisor/     # Process launcher, lazy provisioning, ISO checks, hardened QMP client
├── doctor/         # WHPX/KVM/HVF probes and 4-level isolated runtime discovery
├── template/       # Embedded minimal fallback (sample-minimal.yaml) and vm.schema.json
└── version/        # SemVer constant matching git tags and CHANGELOG.md
```
