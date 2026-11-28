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
| - `vm.yaml` (Declarative definition)   |       | - `omarchy-venus3d.yaml`       |
| - `disk.raw` (Virtual disk image)      |       | - `windows11-safe-whpx.yaml`   |
| - `edk2-vars.fd` (NVRAM boot state)    |       | - `ubuntu-headless.yaml`       |
| - `serial.log` (Guest console output)  |       | - (Community Presets via Git)  |
|                                        |       |                                |
| (ZERO temporary lock or PID files)     |       |                                |
+----------------------------------------+       +--------------------------------+
```

### Key Principles

1. **Unopinionated Engine:** The Go binary contains **zero hardcoded presets**. Presets are simply reusable external YAML templates.
2. **Zero-State Garbage (Pure Machine Bundles):**
   - **No PID files (`vm.pid`):** Eliminates stale PID and PID reuse bugs entirely.
   - **No custom lock files (`vm.lock`):** Eliminates stale locks across sudden reboots or crashes.
   - The machine directory contains only pure state: `vm.yaml`, virtual disks, NVRAM variables, and optional logs.
3. **Native Block-Layer Locking:** UVM delegates disk concurrency protection directly to QEMU's native block driver (`file.locking=on` via Windows `LockFileEx` and Linux `fcntl OFD`). If two VMs attempt to mount the same disk in write mode, QEMU's kernel-level block driver immediately rejects the second instance.
4. **Stateless Control via QMP:** All runtime state inspection (`uvm status`) and power management (`uvm stop`) are performed over a lightweight local QMP (QEMU Monitor Protocol) socket:
   - If the socket connects, the machine is active; `query-status` reports exact VM state.
   - If the socket is unreachable, the machine is offline.
   - `uvm stop` issues an ACPI `system_powerdown` event for clean filesystem flushing.
5. **Firmware Efficiency:** Read-only UEFI code (`code.fd`) is shared directly from the runtime without wasting disk space. Only individual NVRAM variable files (`vars.fd`) are generated per machine.
6. **No Host Network Pre-Validation:** Host network devices (such as TAP adapters or Hyper-V switches) are initialized and validated directly by QEMU, avoiding brittle platform-specific host network probing.

---

## 2. Directory Hierarchy (Standard Compliant)

UVM strictly adheres to OS filesystem specifications (Windows Known Folders & Linux XDG Base Directory):

### Windows Hierarchy

- **Machines (`%LOCALAPPDATA%\uvm\machines\<name>\`):**
  - `vm.yaml`: Declarative VM specification.
  - `disk.raw` / `disk.qcow2`: Virtual disk image.
  - `edk2-i386-vars.fd`: NVRAM boot variables (540 KB).
  - `serial.log`: Guest console output log.
- **Runtimes (`%LOCALAPPDATA%\uvm\runtimes\<flavor>-<version>\`):**
  - Isolated emulator binaries (`bin/qemu-system-x86_64.exe`, `bin/qemu-system-x86_64w.exe`, `bin/qemu-img.exe`, read-only `edk2-x86_64-code.fd`, and DLLs).
- **Template Cache (`%LOCALAPPDATA%\uvm\templates\`):**
  - Downloaded YAML templates.
- **ISO Cache (`%LOCALAPPDATA%\uvm\cache\iso\`):**
  - Bootable installation ISOs.
- **Global Config (`%APPDATA%\uvm\config.yaml`):**
  - User-wide preferences, custom path overrides, and registry endpoints.

### Linux / macOS Hierarchy

- **Machines:** `$XDG_DATA_HOME/uvm/machines/<name>/` (default: `~/.local/share/uvm/machines/<name>/`)
- **Runtimes:** `$XDG_DATA_HOME/uvm/runtimes/<flavor>-<version>/`
- **Template Cache:** `$XDG_DATA_HOME/uvm/templates/`
- **ISO Cache:** `$XDG_CACHE_HOME/uvm/iso/` (default: `~/.cache/uvm/iso/`)
- **Global Config:** `$XDG_CONFIG_HOME/uvm/config.yaml` (default: `~/.config/uvm/config.yaml`)

---

## 3. Go Subsystem Architecture

The Go codebase is organized under `pkg/`:

```text
pkg/
├── config/             # YAML parser, validator, and schema definition
│   ├── types.go        # Go structs with YAML tags
│   └── loader.go       # File resolution (local dir vs centralized store)
│
├── compiler/           # Declarative Spec -> QEMU CLI Flag Translation
│   ├── compiler.go     # Master argument assembler (pure function)
│   ├── accel.go        # WHPX / KVM / TCG translation
│   ├── display.go      # Venus 3D / VirGL / VirtIO-2D / VGA / Headless
│   ├── audio.go        # VirtIO Sound / Intel HDA / Duplex
│   ├── network.go      # Port forwarding syntax builder, TAP, NAT
│   ├── storage.go      # VirtIO drives, discard/unmap, cache modes, UEFI pflash
│   └── peripherals.go  # VirtIO pinch/tablet, keyboard, ballooning, 9p share
│
├── supervisor/         # Process lifecycle and QMP control
│   ├── launcher.go     # Process execution (Sync CLI vs Detached w.exe)
│   └── qmp.go          # QEMU Monitor Protocol client (query-status, system_powerdown)
│
├── runtime/            # Runtime management
│   ├── resolver.go     # Locating requested runtime binary & shared firmware
│   └── installer.go    # HTTP download, SHA-256 verification, zip extraction
│
└── template/           # Template catalog & scaffolding
    ├── embedded.go     # Embedded minimal sample fallback (go:embed)
    ├── catalog.go      # Remote catalog client (HTTP GET index.json)
    └── scaffolder.go   # Scaffolding new VM directories from template
```
