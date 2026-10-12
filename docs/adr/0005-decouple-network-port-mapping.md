# 5. Decouple Network Port Mapping from Guest Application Services

Date: 2026-10-12
Status: Accepted

## Context

Virtual machines host diverse operating systems and workloads (Linux desktop, Windows 11, databases, web services).

The legacy implementation incorporated hardcoded assumptions around specific guest services (e.g. reserving port 2223 specifically for SSH and port 3390 specifically for RDP).

Tightly coupling the VM manager to specific in-guest applications creates architectural confusion:

1. A VM manager is responsible for hardware virtualization and port forwarding, not for managing guest application processes.
2. Users running non-SSH workloads (e.g., HTTP servers, custom APIs, or machines with disabled networking) should not have application-specific helpers forced upon them.

## Decision

UVM treats all network port forwardings neutrally as generic, declarative transport mappings:

1. **Declarative Port Schema:** `vm.yaml` exposes standard network port bindings:

   ```yaml
   network:
     mode: "nat-portfwd"
     ports:
       - host: 2223
         guest: 22
         protocol: "tcp"
   ```

2. **Generic Forwarding Translation:** The compiler compiles these mappings directly into standard QEMU `hostfwd` arguments without enforcing what protocols or applications run behind them.
3. **Native Error Logging:** Any port binding conflicts (e.g., host port already occupied) are reported naturally through QEMU's runtime error stream.

## Consequences

### Positive

- Strict adherence to the Single Responsibility Principle: UVM manages virtual hardware, not guest software.
- Clean and consistent schema across all types of guest operating systems.
- Complete user flexibility to forward any TCP/UDP port without pre-configured conventions.

### Negative

- Users must know which port maps to which service within their specific guest OS instead of relying on a dedicated `uvm ssh` command.
