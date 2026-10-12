# 1. Decouple Engine from Templates

Date: 2026-10-12
Status: Accepted

## Context

The legacy VM runner script hardcoded specific operating system presets ("Linux", "Windows") and constrained hardware configurations to rigid numeric levels (e.g., Graphics 0-4, Audio 0-4, Accelerator 0-3).

This approach created multiple engineering bottlenecks:

1. Adding or modifying hardware combinations required recompiling or altering the core code.
2. Users could not adjust granular flags (e.g., dual monitors, custom memory allocations, or specialized PCI passthrough) without hacking the script.
3. The binary was opinionated, mixing the mechanism of VM orchestration with the policy of specific OS distribution choices.

## Decision

We decouple the core Go engine from all operating system presets:

1. **Unopinionated Core Engine:** The Go binary contains zero hardcoded distribution configurations. It serves purely as an agnostic flag compiler, process supervisor, and runtime resolver.
2. **Configuration as Data:** Every VM is completely defined by its declarative `vm.yaml`. Presets are distributed as standalone, reusable YAML files hosted in an external catalog.
3. **Embedded Minimal Fallback:** The binary embeds exactly one ultra-safe, minimal fallback template (`sample-minimal.yaml`) to ensure offline usability and zero-dependency initialization.
4. **Uncapped Extensibility:** An `extra_args` array in the schema allows users to inject raw QEMU flags directly when needed.

## Consequences

### Positive

- The core binary remains stable and rarely requires updates when new OS distributions or configurations emerge.
- The community can develop, version, and share templates independently.
- Users have full freedom to customize every QEMU parameter without constraints.

### Negative

- Initializing advanced machines requires network access to fetch templates if they are not already cached locally.
