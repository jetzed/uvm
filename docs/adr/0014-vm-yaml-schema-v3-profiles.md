# ADR-0014: `vm.yaml` Schema v3 with Inheritable Profiles and Raw QEMU Args

- **Status:** Accepted
- **Date:** 2026-12-27
- **Supersedes:** [ADR-0007](0007-vm-yaml-schema-v2.md) (Schema v2 field structure; retains independence from CLI SemVer and OS-agnostic core)

## Context

Schema v2 modeled QEMU options through nested typed structs (`hardware`, `acceleration`, `graphics`, `storage`, `network`, `peripherals`, `logging`, `qmp`) compiled by six specialized files under `pkg/compiler/`. In practice, power users needed arbitrary QEMU flags, per-profile variants (e.g. `base`, `light`, `debug`), and per-profile mutable NVRAM (`profiles/<profile>/vars.fd`) without repeatedly adding new wrapper fields to UVM.

## Decision

1. Bump `config.SchemaVersion` to `"3"` independently from CLI SemVer.
2. Replace the typed subsystem structs in `vm.yaml` with `profiles[]`, each supporting:
   - `name`, optional `extends` (CSS-style cascading inheritance with cycle/missing-parent detection), and optional `default: true`.
   - `arch`, `runtime`, `disks`, `firmware`, `env`, and raw QEMU `args[]`.
3. Simplify `pkg/compiler.Compile` to expand `profile.Args` directly into an argv slice via `config.SplitArg`.
4. Isolate per-profile writable UEFI NVRAM variables under `profiles/<slug>/vars.fd`.
5. Extract QMP endpoints directly from `-qmp` entries in `profile.Args` via `config.ExtractQMPFromArgs`.

## Consequences

- **Positive:** Zero impedance mismatch with upstream QEMU flags; clean multi-profile inheritance without duplicating VM definitions; significantly smaller compiler/config surface area.
- **Negative:** Breaking change for `vm.yaml` v2 files; users must migrate existing configs to `version: "3"` and `profiles[]`.
