# 4. Isolated User-Level Runtimes Without Global PATH Modification

Date: 2026-10-12
Status: Accepted

## Context

Virtualization environments frequently require specific emulator builds or pached distributions (such as WinQ-EMU with Vulkan Venus 3D passthrough).

Common installation practices either:

1. Require administrative installers (MSI / installer packages) that write globally to `C:\Program Files` and system PATH.
2. Overwrite or conflict with system-wide upstream QEMU packages.

This leads to version conflicts, DLL collisions, and broken toolchains when multiple hypervisors or QEMU versions coexist on one workstation.

## Decision

UVM adopts a portable, user-isolated runtime model:

1. **Explicit File Paths:** Runtimes are extracted into standardized user data directories:
   - Windows: `%LOCALAPPDATA%\uvm\runtimes\<flavor>-<version>\`
   - Linux: `$XDG_DATA_HOME/uvm/runtimes/<flavor>-<version>/`
2. **No PATH Pollution:** UVM never writes emulator binary directories to system or user PATH environment variables. It invokes executables directly via explicit canonical paths.
3. **Multi-Version Coexistence:** Multiple emulator distributions (e.g. `winq-emu-alpha10`, `upstream-9.0`, `custom-build`) can reside side-by-side without mutual interference.
4. **Zero Administrative Elevation:** Runtimes are downloaded, verified via SHA-256 checksums, and unpacked entirely within the user's unprivileged space.

## Consequences

### Positive

- Total isolation from system software and zero risk of breaking other QEMU installations.
- Clean portability and uninstallation (deleting the runtime directory removes it completely).
- No administrative permissions required for downloading or running custom emulators.

### Negative

- Users cannot invoke custom emulator binaries directly from a generic shell prompt without specifying the full path or using UVM.
