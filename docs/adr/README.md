# Architecture Decision Records (ADRs)

This directory documents the significant architectural and engineering decisions made during the design and development of **UVM (Unified Virtual Machine Manager)**.

We follow the [MADR (Markdown Architecture Decision Records)](https://adr.github.io/madr/) format. Accepted ADRs are immutable; changes supersede prior records via a new ADR.

## Index of Decisions

| ADR | Title | Date | Status |
| :-- | :---- | :--- | :----- |
| [ADR-0001](0001-decouple-engine-from-templates.md) | Decouple Engine from Templates | 2026-10-12 | Accepted |
| [ADR-0002](0002-rely-on-qemu-native-block-locking.md) | Rely on QEMU Native Block Layer Locking | 2026-10-12 | Accepted |
| [ADR-0003](0003-stateless-process-supervision-via-qmp.md) | Stateless Process Supervision via QMP | 2026-10-12 | Accepted |
| [ADR-0004](0004-isolated-user-runtimes.md) | Isolated User-Level Runtimes Without Global PATH Modification | 2026-10-12 | Superseded by [ADR-0006](0006-repo-scoped-runtime-and-verified-downloads.md) |
| [ADR-0005](0005-decouple-network-port-mapping.md) | Decouple Network Port Mapping from Guest Application Services | 2026-10-12 | Accepted |
| [ADR-0006](0006-repo-scoped-runtime-and-verified-downloads.md) | Repo-Scoped Runtimes, Verified Downloads, and Windows CLI Install Path | 2026-12-21 | Accepted |
| [ADR-0007](0007-vm-yaml-schema-v2.md) | Decouple `vm.yaml` Schema v2 from CLI Version and Reaffirm Agnostic Core | 2026-12-21 | Superseded by [ADR-0014](0014-vm-yaml-schema-v3-profiles.md) |
| [ADR-0008](0008-repository-standards-and-ci-gates.md) | Repository Standards, Toolchain Support, and Automated CI Gates | 2026-12-21 | Accepted |
| [ADR-0009](0009-windows-user-visible-machines-store.md) | Separate Windows User-Visible VM Store from AppData | 2026-12-21 | Accepted |
| [ADR-0010](0010-asset-selection-meta-dedup-portable-and-tty-choice.md) | Asset Selection, Per-Runtime Metadata Dedup, Portable Mode, and Explicit TTY Choice | 2026-12-21 | Accepted |
| [ADR-0011](0011-four-level-runtime-path-with-asset-stem.md) | Four-Level Runtime Store Layout Including Asset Package Stem | 2026-12-21 | Accepted |
| [ADR-0012](0012-vm-local-runtimes-and-cached-catalog.md) | VM-Local Runtimes, Per-Package Metadata, and Cached Runtime Catalog | 2026-12-21 | Accepted |
| [ADR-0013](0013-module-identity-and-default-catalog.md) | Canonical Module Identity, Curated Catalog URL, and Pinned Supply Chain | 2026-12-22 | Accepted |
| [ADR-0014](0014-vm-yaml-schema-v3-profiles.md) | `vm.yaml` Schema v3 with Inheritable Profiles and Raw QEMU Args | 2026-12-27 | Accepted |
| [ADR-0015](0015-self-update-command.md) | Verified Three-Way Self-Upgrade (`uvm update` & `uvm upgrade`) | 2026-12-27 | Accepted |
| [ADR-0016](0016-portable-default-and-unified-catalog.md) | Portable-by-Default Execution Mode and Unified `catalog.json` | 2026-12-27 | Accepted |
