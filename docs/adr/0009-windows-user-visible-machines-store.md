---
status: accepted
date: 2026-12-21
---

# 9. Separate Windows User-Visible VM Store from AppData

## Context

On Windows, [ADR-0006](0006-repo-scoped-runtime-and-verified-downloads.md) separated the CLI executable (`%LOCALAPPDATA%\Programs\uvm\`, `FOLDERID_UserProgramFiles`) from application data (`%LOCALAPPDATA%\uvm\`, `FOLDERID_LocalAppData`). However, virtual machine bundles (`vm.yaml`, large disk images, NVRAM) are user-owned persistent data rather than disposable runtime caches or managed container engines (such as Docker Desktop or MSIX-sandboxed WSL packages).

Keeping VMs under `%LOCALAPPDATA%` hides multi-gigabyte images inside `AppData` and exposes them to app-data cleanup scripts. Moving them to `%USERPROFILE%\Documents\` risks triggering OneDrive Known Folder Backup on default Windows 11 configurations. Moving them to `%APPDATA%` would risk roaming profile sync.

## Considered Options

- **Option 1 (Chosen):** Place Windows VM bundles at `%USERPROFILE%\uvm\machines\` while keeping runtimes and cache under `%LOCALAPPDATA%\uvm\`. Keep Linux/macOS on XDG (`$XDG_DATA_HOME/uvm/machines/`).
- **Option 2:** Keep `%LOCALAPPDATA%\uvm\machines\` (WSL/Docker pattern). Rejected because UVM manages user-owned desktop VMs rather than ephemeral engine stores.
- **Option 3:** Use `%USERPROFILE%\Documents\UVM\`. Rejected because Windows 11 OneDrive Backup syncs `Documents` by default.

## Decision

1. **Windows CLI Binary:** `%LOCALAPPDATA%\Programs\uvm\` (`FOLDERID_UserProgramFiles`).
2. **Windows Runtimes & Cache:** `%LOCALAPPDATA%\uvm\runtimes\<owner>\<repo>\<version>\` and `%LOCALAPPDATA%\uvm\cache\` (`FOLDERID_LocalAppData`).
3. **Windows Machines Store:** `%USERPROFILE%\uvm\machines\<vm-name>\` (visible, outside `AppData`, outside OneDrive-backed `Documents`, following the `%USERPROFILE%\VirtualBox VMs\` precedent). Users may still store and launch VMs from any custom directory via `uvm start <path>`.
4. **POSIX Machines Store:** Unchanged (`$XDG_DATA_HOME/uvm/machines/`).

## Consequences

- **Positive:** User-owned VM disks stay visible for manual backup/inspection and safe from `%LOCALAPPDATA%` resets, roaming profiles, and default OneDrive sync.
- **Negative:** Existing machines created under `%LOCALAPPDATA%\uvm\machines\` must be moved manually to `%USERPROFILE%\uvm\machines\` (or launched by explicit directory path).

## Sources (Verified 2026-12-21)

- Microsoft Known Folders (`FOLDERID_LocalAppData` vs. `FOLDERID_RoamingAppData` vs. user files): https://learn.microsoft.com/en-us/windows/win32/shell/knownfolderid
- Windows VM store precedents (VirtualBox `%USERPROFILE%\VirtualBox VMs\`, Docker/WSL `%LOCALAPPDATA%`).
