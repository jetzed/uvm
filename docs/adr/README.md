# Architecture Decision Records (ADRs)

This directory documents the significant architectural and engineering decisions made during the design and development of **UVM (Unified Virtual Machine Manager)**.

We follow the [MADR (Markdown Architecture Decision Records)](https://adr.github.io/madr/) format to capture problem context, considered alternatives, decisions reached, and resulting consequences.

## Index of Decisions

| ADR                                                       | Title                                                         | Date       | Status   |
| :-------------------------------------------------------- | :------------------------------------------------------------ | :--------- | :------- |
| [ADR-0001](0001-decouple-engine-from-templates.md)        | Decouple Engine from Templates                                | 2026-10-12 | Accepted |
| [ADR-0002](0002-rely-on-qemu-native-block-locking.md)     | Rely on QEMU Native Block Layer Locking                       | 2026-10-12 | Accepted |
| [ADR-0003](0003-stateless-process-supervision-via-qmp.md) | Stateless Process Supervision via QMP                         | 2026-10-12 | Accepted |
| [ADR-0004](0004-isolated-user-runtimes.md)                | Isolated User-Level Runtimes Without Global PATH Modification | 2026-10-12 | Accepted |
| [ADR-0005](0005-decouple-network-port-mapping.md)         | Decouple Network Port Mapping from Guest Application Services | 2026-10-12 | Accepted |
