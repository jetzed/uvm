# UVM Architecture & System Design

## 1. System Philosophy: Separation of Mechanism and Policy

UVM (**Unified Virtual Machine Manager**) is engineered around the core Unix philosophy: **Separate mechanism from policy, and trust native subsystem primitives.**

```text
+-------------------------------------------------------------------------+
|                              USER INTERFACE                             |
|        CLI (`uvm start`, `uvm stop`, `uvm status`, `uvm logs [--serial]`) |
+------------------------------------+------------------------------------+
                                     |
+------------------------------------v------------------------------------+
|                         UVM CORE ENGINE (Go)                            |
|  - Process Supervisor:                                                  |
|      * QMP Socket Controller (query-status, system_powerdown)           |
|      * Windowless Detached Spawning (`w.exe`)                           |
|      * Live Stderr / Startup Failure Reporting                          |
|  - QEMU Flag Compiler:                                                  |
|      * Pure function: `vm.yaml` -> Validated QEMU CLI arguments         |
|  - Runtime Resolver:                                                    |
|      * Isolated user-level runtimes (`%LOCALAPPDATA%\uvm\runtimes`)     |
+------------------------------------+------------------------------------+
                                     |
         +---------------------------+---------------------------+
         |                                                       |
+--------v-------------------------------+       +---------------v----------------+
|       MACHINE INSTANCE (Pure Data)     |       |     REMOTE TEMPLATE CATALOG    |
| - `vm.yaml` (Declarative definition)   |       | - (Reusable YAML configs)      |
| - `disk.qcow2` / `disk.raw` (Disk)     |       |                                |
| - `edk2-vars.fd` (NVRAM boot state)    |       |                                |
| - `qemu.log` / `serial0.log` (Opt-in)  |       |                                |
|                                        |       |                                |
| (ZERO temporary lock or PID files)     |       |                                |
+----------------------------------------+       +--------------------------------+
```

### Key Principles

1. **Transparent Config, Zero Runtime Magic:** `uvm create` synthesizes a Host × Guest tuned `vm.yaml` with safe minimum defaults (or from user flags / interactive wizard). Once written, the compiled QEMU flags depend exclusively on the declarative `vm.yaml` with zero hidden runtime overrides.
2. **Zero-State Garbage (Pure Machine Bundles):**
   - **No PID files (`vm.pid`):** Eliminates stale PID and PID reuse bugs entirely.
   - **No custom lock files (`vm.lock`):** Eliminates stale locks across sudden reboots or crashes.
   - The machine directory contains only pure state: `vm.yaml`, virtual disks, NVRAM variables, and optional logs.
3. **Native Block-Layer Locking:** UVM delegates disk concurrency protection directly to QEMU's native block driver (`file.locking=on` via Windows `LockFileEx` and Linux `fcntl OFD`). If two VMs attempt to mount the same disk in write mode, QEMU's kernel-level block driver immediately rejects the second instance.
4. **Stateless Control via QMP:** All runtime state inspection (`uvm status`) and power management (`uvm stop`) are performed over a lightweight local QMP (QEMU Monitor Protocol) socket:
   - If the socket connects, the machine is active; `query-status` reports exact VM state.
   - If the socket is unreachable, the machine is offline.
   - `uvm stop` issues an ACPI `system_powerdown` event for clean filesystem flushing.
5. **Lazy Provisioning & Firmware Efficiency:** Read-only UEFI code (`code.fd`) is shared directly from the runtime without wasting disk space. Missing relative disks (`disk.qcow2`) and per-machine NVRAM variables (`vars.fd`) are initialized lazily on the first real `uvm start` (never on `--dry-run`), and UVM refuses to auto-create missing external/absolute paths.
6. **No Host Network Pre-Validation:** Host network devices (such as TAP adapters or Hyper-V switches) are initialized and validated directly by QEMU, avoiding brittle platform-specific host network probing.

---

## 2. Directory Hierarchy (Standard Compliant)

UVM strictly adheres to OS filesystem specifications (Windows Known Folders & Linux XDG Base Directory):

### Windows Hierarchy

- **Machines (`%LOCALAPPDATA%\uvm\machines\<name>\`):**
  - `vm.yaml`: Declarative VM specification.
  - `disk.raw` / `disk.qcow2`: Virtual disk image.
  - `edk2-i386-vars.fd`: NVRAM boot variables (540 KB).
  - `qemu.log` / `serial0.log`: Optional hypervisor and guest serial logs (opt-in via `logging.enabled`).
- **Runtimes (`%LOCALAPPDATA%\uvm\runtimes\<flavor>-<version>\`):**
  - Isolated emulator binaries (`bin/qemu-system-x86_64.exe`, `bin/qemu-system-x86_64w.exe`, `bin/qemu-img.exe`, read-only `edk2-x86_64-code.fd`, and DLLs).

### Linux / macOS Hierarchy

- **Machines:** `$XDG_DATA_HOME/uvm/machines/<name>/` (default: `~/.local/share/uvm/machines/<name>/`)
- **Runtimes:** `$XDG_DATA_HOME/uvm/runtimes/<flavor>-<version>/`
- **CLI Binary:** `$XDG_BIN_HOME/uvm` (default: `~/.local/bin/uvm`)

---

## 3. Go Subsystem Architecture

The Go codebase is organized under `pkg/`:

```text
pkg/
├── config/             # YAML parser, RFC 1123 validator, and schema types
│   ├── types.go        # Go structs with YAML tags
│   ├── loader.go       # Config loading, defaults, and OS standard paths
│   └── validator.go    # Identifier, CPU topology, accel, and port validation
│
├── compiler/           # Declarative Spec -> QEMU CLI Flag Translation
│   ├── compiler.go     # Master argument assembler
│   ├── accel.go        # Platform-aware WHPX / KVM / HVF / TCG translation
│   ├── display.go      # Venus 3D / VirGL / VirtIO-2D / VGA / Headless
│   ├── audio.go        # VirtIO Sound / Intel HDA / AC97 with backend controls
│   ├── network.go      # Port forwarding syntax builder, TAP, NAT, NIC model
│   ├── storage.go      # Drives, interfaces, discard, formats, UEFI pflash
│   └── peripherals.go  # Tablet/pinch, keyboard, ballooning, 9p share, serial
│
├── supervisor/         # Process lifecycle, lazy provisioning, and QMP control
│   ├── launcher.go     # Process execution (Sync CLI vs Detached GUI) & opt-in log
│   ├── provision.go    # Lazy qcow2/raw disk & UEFI NVRAM provisioning on first start
│   ├── qmp.go          # QEMU Monitor Protocol client (query-status, system_powerdown)
│   └── banner.go       # Hardware summary terminal banner
│
├── runtime/            # Runtime & QMP port allocation
│   └── resolver.go     # Locating QEMU/qemu-img, firmware dir, free QMP ports
│
├── doctor/             # Host hypervisor pre-flight checks
│   └── doctor.go       # WHPX (Windows), /dev/kvm (Linux), HVF (macOS)
│
├── template/           # Host x Guest profile generator & embedded starter YAML
│   ├── generator.go    # Dynamic Host x Guest config builder & YAML renderer
│   ├── embedded.go     # go:embed sample.yaml
│   └── sample.yaml     # Documented starter template
│
└── version/            # SemVer release & build metadata
    └── version.go      # Version, GitCommit, BuildDate reflection
```
