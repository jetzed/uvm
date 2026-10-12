# 3. Stateless Process Supervision via QMP

Date: 2026-10-12
Status: Accepted

## Context

To manage machine lifecycles (`status`, `stop`), tools historically wrote the operating system Process ID to a file (`vm.pid`) inside the machine folder.

This approach introduces notorious reliability bugs:

1. **Stale PID Files:** If the host loses power or the process crashes, the `vm.pid` file remains on disk, causing tools to falsely report that the machine is running or refuse to boot.
2. **PID Recycling:** After a machine terminates, the host operating system eventually reassigns that numeric PID to an unrelated application (such as a text editor or browser). An automated `stop` command targeting that PID risks killing an innocent process.
3. **No Graceful Shutdown:** A PID cannot perform clean operating system shutdowns; sending a SIGTERM or `taskkill` risks corrupting unsaved guest data.

## Decision

We eliminate `vm.pid` files completely. UVM establishes a lightweight local QMP (QEMU Monitor Protocol) socket per machine:

1. **State Discovery:** To check status (`uvm status`), UVM connects to the local QMP socket and executes `query-status`:
   - If the connection succeeds, the machine is live and returns authoritative status (running, paused, memory usage).
   - If the connection is refused or not found, the machine is offline.
2. **Graceful ACPI Shutdown:** To stop a machine (`uvm stop`), UVM transmits `{"execute": "system_powerdown"}` over QMP. The guest kernel treats this as a physical power button event, flushing disk caches and unmounting filesystems cleanly.

## Consequences

### Positive

- Zero state garbage in machine directories: No PID files, no stale locks, and no cleanup routines required after host power loss.
- 100% immune to PID reuse bugs.
- Reliable, filesystem-safe graceful shutdown.

### Negative

- Requires allocating and tracking a local socket (TCP loopback port, named pipe, or UNIX socket) per machine instance.
