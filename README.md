# UVM — Unified Virtual Machine Manager

[![Go Version](https://img.shields.io/badge/Go-1.22%2B-blue.svg)](https://golang.org)
[![Platform](https://img.shields.io/badge/Platform-Windows%20%7C%20Linux%20%7C%20macOS-lightgrey.svg)](https://github.com)
[![License](https://img.shields.io/badge/License-Apache%202.0-green.svg)](LICENSE)

> **UVM (Unified Virtual Machine Manager)** is a lightweight, cross-platform CLI tool designed to orchestrate and manage modern virtual machines across multiple hypervisors and custom emulator runtimes with native performance, zero state garbage, and zero friction.

---

## 🌟 Highlights

- **Multi-Runtime Orchestration:** Seamlessly switch between upstream QEMU, specialized forks (such as **WinQ-EMU** with Vulkan Venus 3D passthrough), and native hypervisors (`whpx` on Windows, `kvm` on Linux, `hvf` on macOS) via `acceleration.backend`.
- **Portable & Zero-Install CLI:** Single self-contained binary (`uvm` / `uvm.exe`) that resolves isolated user-space runtimes or system QEMU from `PATH`.
- **Pure Stateless Bundles (Zero State Garbage):** Eliminates artificial lock files (`.lock`) and PID files (`.pid`). Machine directories stay 100% clean, persistent, and crash-proof.
- **Native Block-Layer Concurrency:** Trusts QEMU's native kernel-level image locking (`file.locking=on`) to prevent split-brain disk corruption while enabling concurrent multi-VM execution.
- **Stateless Control via QMP:** Integrates QEMU Monitor Protocol for clean ACPI powerdown (`uvm stop`) and real-time status inspection (`uvm status`) without OS process table guessing.
- **Declarative Machine Bundles (`vm.yaml`):** Each VM is a clean, self-contained bundle containing configuration, disk images, and NVRAM state.
- **Hardware Acceleration Profiles:** First-class support for:
  - **Venus 3D (Vulkan)** & VirGL (OpenGL) hardware passthrough
  - VirtIO Sound Duplex & Intel HDA
  - Multi-touch pinch/zoom gestures via VirtIO Tablet
  - Dynamic Memory Ballooning with `free-page-reporting`
- **Standardized Storage Hierarchy:** Strict separation between repository source code, system runtimes, ISO caches, and machine disks conforming to Windows Known Folders and Linux XDG specifications.

---

## 📂 Standard Directory Hierarchy

UVM strictly follows OS standard filesystem conventions:

| Component         | Windows (`%LOCALAPPDATA%\uvm`)                    | Linux (`$XDG_DATA_HOME/uvm`)                      |
| :---------------- | :------------------------------------------------ | :------------------------------------------------ |
| **Runtimes**      | `%LOCALAPPDATA%\uvm\runtimes\<flavor>-<version>\` | `~/.local/share/uvm/runtimes/<flavor>-<version>/` |
| **Machines**      | `%LOCALAPPDATA%\uvm\machines\<vm-name>\`          | `~/.local/share/uvm/machines/<vm-name>/`          |
| **Binary Install**| `%LOCALAPPDATA%\uvm\bin\`                        | `~/.local/bin/` (or `$XDG_BIN_HOME`)              |

---

## 🚀 Quick Start

### 1. Self-Installation & Environment Check

```bash
# Install CLI binary into user bin directory
uvm setup

# Verify host hypervisor capabilities (WHPX / KVM / HVF)
uvm doctor
```

### 2. Create a New Machine

```bash
# Interactive wizard (press Enter to accept safe defaults)
uvm create

# Non-interactive Linux VM (2 vCPU, 4G RAM, 40G qcow2 thin-provisioned)
uvm create my-arch
# (Alias: uvm init my-arch)

# Windows 10/11 VM ready for out-of-the-box install (NVMe + e1000e + 64G qcow2)
uvm create win11 --os windows --ram 8G --disk-size 80G --iso C:\ISO\Win11.iso

# Windows VM with VirtIO driver ISO attached (enables full VirtIO stack)
uvm create win11 --os windows --iso C:\ISO\Win11.iso --virtio-iso C:\ISO\virtio-win.iso
```

> `uvm create` writes only an editable `vm.yaml` config file (no disk space consumed upfront). Relative disks (`disk.qcow2`) and UEFI NVRAM files are provisioned lazily on the first `uvm start` — never during `--dry-run`.

### 3. Start, Stop & Monitor

```bash
# Boot VM (first actual start lazily creates disk.qcow2 & copies NVRAM; --dry-run previews flags)
uvm start my-arch

# Query real-time status via per-machine QMP config
uvm status my-arch

# Graceful ACPI shutdown via QMP
uvm stop my-arch

# View hypervisor logs (when logging.enabled: true in vm.yaml)
uvm logs my-arch

# View guest serial console stream (serial0.log)
uvm logs my-arch --serial
```

---

## 📑 Documentation

- [Architecture & Design Principles](docs/architecture.md)
- [Architecture Decision Records (ADRs)](docs/adr/README.md)
- [QEMU Flag Compiler & Hardware Specification](docs/qemu-flag-compiler-spec.md)
- [CLI Specification & Configuration Schema](docs/specification.md)
- [Templates & Remote Catalog](docs/templates.md)
- [Go Implementation Blueprint](docs/implementation-plan.md)
- [Changelog & Release Notes](CHANGELOG.md)

---

## 📜 License

Licensed under the [Apache License, Version 2.0](LICENSE).
