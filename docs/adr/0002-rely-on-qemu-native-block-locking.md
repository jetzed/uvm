# 2. Rely on QEMU Native Block Layer Locking

Date: 2026-10-12
Status: Accepted

## Context

Running two virtual machines against the same virtual disk image concurrently causes split-brain filesystem corruption and unrecoverable data loss.

The legacy PowerShell implementation attempted to prevent this using a Windows WMI process table scan (`Get-CimInstance Win32_Process | Where-Object { ... -like "*$diskFileName*" }`).

This mechanism had critical flaws:

1. **False Positives & Blocked Concurrency:** Matching solely on the base filename prevented running two distinct VMs in different directories if their disk images shared a common filename (e.g., both named `disk.raw`).
2. **Platform Dependency:** WMI queries are Windows-specific and do not work on Linux or macOS.
3. **Race Conditions:** Process table lookups are not atomic and suffer from time-of-check to time-of-use (TOCTOU) race conditions.

## Decision

We eliminate all artificial external lock files (`.lock`) and custom process table inspections. Instead, we rely entirely on QEMU's native block layer image locking (`file.locking=on`).

QEMU natively acquires kernel-level byte-range locks on the image file descriptor:

- On Windows: Win32 `LockFileEx` byte-range locks.
- On Linux: POSIX Open File Description (OFD) locks (`fcntl(F_OFD_SETLK)`).

If two distinct VMs or processes attempt to mount the same disk in write mode, QEMU's native block driver immediately rejects execution:
`Failed to get "write" lock. Is another process using the image?`

UVM simply captures this standard error and displays it clearly to the user.

## Consequences

### Positive

- Fully concurrent multi-machine execution: Any number of independent VMs can run simultaneously without interference.
- Zero state garbage: No stale lock files are left behind if a machine, host, or emulator crashes or loses power.
- Atomic kernel-enforced safety with cross-platform consistency.

### Negative

- UVM relies on QEMU's process exit code and stderr to report collision errors rather than performing a pre-flight dry-run check.
