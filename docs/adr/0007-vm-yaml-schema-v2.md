---
status: accepted
date: 2026-12-21
---

# 7. Decouple vm.yaml Schema v2 from CLI Version and Reaffirm Agnostic Core

## Context

Previous iterations mixed distribution-specific defaults (`linux`/`windows` guest profiles, `winq-emu`/`alpha10` runtime defaults, `2222->22`/`3390->3389` port forwards) into Go code, contradicting [ADR-0001](0001-decouple-engine-from-templates.md) and [ADR-0005](0005-decouple-network-port-mapping.md). Additionally, breaking changes to `vm.yaml` (such as requiring `runtime.flavor: "owner/repo"`) occurred while `version` remained `"1"`.

## Considered Options

- **Option 1 (Chosen):** Bump `vm.yaml` schema `version` to `"2"` independently of CLI SemVer, reject `"1"` explicitly with migration guidance, remove hardcoded OS profiles/ports/runtime repos from Go code, and restore a single embedded minimal fallback (`pkg/template/sample-minimal.yaml`).
- **Option 2:** Keep hardcoded profiles/ports in `pkg/template/generator.go` and supersede ADR-0001 and ADR-0005. Rejected to keep the core engine strictly unopinionated.

## Decision

1. **Independent Schema Version:** `config.SchemaVersion = "2"`. `LoadVMConfig` rejects `"1"` or unknown schema versions with an actionable error.
2. **Strict ADR-0001 Compliance:** `pkg/template/generator.go` is removed. `pkg/template/embedded.go` embeds only `sample-minimal.yaml` (`os: "other"`, `acceleration.mode: "tcg"`, `network.mode: "nat"`, `network.ports: []`).
3. **Strict ADR-0005 Compliance:** Zero guest service ports are hardcoded anywhere in Go code or the embedded template.
4. **Neutral Engine Defaults:** `pkg/config/loader.go` and `pkg/compiler/` never branch on `cfg.OS` and never silently inject a default runtime repository or version tag.
5. **External Examples:** OS-specific configs live solely as documentation under `docs/examples/`.

## Consequences

- **Positive:** Full alignment between code, ADR-0001, ADR-0005, and schema validation; future breaking config changes have an explicit migration boundary.
- **Negative:** Users must customize `vm.yaml` (or copy from `docs/examples/`) and supply a real `runtime.flavor: "owner/repo"` before running `uvm start`.

## Sources (Verified 2026-12-21)

- Semantic Versioning 2.0.0: https://semver.org/spec/v2.0.0.html
- [ADR-0001](0001-decouple-engine-from-templates.md), [ADR-0005](0005-decouple-network-port-mapping.md).
