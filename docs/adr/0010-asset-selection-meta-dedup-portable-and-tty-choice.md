---
status: accepted
date: 2026-12-21
---

# 10. Asset Selection, Per-Runtime Metadata Dedup, Portable Mode, and Explicit TTY Choice

Amends [ADR-0006](0006-repo-scoped-runtime-and-verified-downloads.md) regarding interactive user choice (still strictly prohibiting silent `PATH` or flat-folder fallbacks).

## Context

Real-world testing against `omacom/try-omarchy-windows` surfaced four gaps:

1. Selecting the first `portable` `.zip` (or first `.zip`) risked grabbing unrelated archives (such as `*-source.zip`) or guessing silently when multiple binaries exist in one release.
2. Identical runtime archives (`winq-emu-alpha10-portable.zip`, identical SHA-256) are carried across multiple releases (`v0.18.0`, `v0.19.0`, `v1.0.0`), causing redundant downloads.
3. Users testing UVM as a single portable binary want `uvm start path/to/vm.yaml` and optional `--runtime-dir` without creating global files in `%LOCALAPPDATA%`.
4. AI tools and editors need a single machine-readable schema (`vm.schema.json`) without duplicating `AGENTS.md` inside every VM directory.

## Decision

1. **Deterministic Asset Selection (`runtime.asset`):** Add optional `runtime.asset` (exact filename or glob pattern) to schema v2. When omitted, `pickZipAsset` excludes non-runtime archives (`-source`, `-src`, `-debug`, `-symbols`, etc.), selects uniquely if one `.zip` remains (narrowing to `portable` if needed), and fails loudly listing candidates if ambiguous.
2. **Per-Runtime Metadata (`.uvm-meta.json`) & SHA-256 Dedup:** Instead of a central `index.json` that drifts on manual folder edits, each installed runtime directory stores `.uvm-meta.json` (`owner`, `repo`, `version`, `asset`, `sha256`, `installed_at`). Before downloading, `EnsureRuntime` scans `<runtimes>/<owner>/<repo>/*/.uvm-meta.json` and reuses any existing directory matching the verified SHA-256 and target architecture.
3. **Portable Single-Binary UX & Lazy `config.yaml`:** `uvm start` accepts a direct `vm.yaml` file path and `--runtime-dir <dir>`. Optional `config.yaml` (`%LOCALAPPDATA%\uvm\config.yaml` on Windows, `$XDG_CONFIG_HOME/uvm/config.yaml` on POSIX) is read lazily for `default_runtime` only if it already exists — UVM never creates it automatically.
4. **Explicit TTY Selection (Zero Silent Fallbacks):** Non-TTY runs remain strictly fail-fast. When stdin is a TTY and runtime is unset/placeholder or unavailable, `uvm start` presents discovered installed runtimes, optional `PATH` QEMU binaries, or custom input. Selections apply only to the current run unless the user explicitly answers `y` to update `vm.yaml` (preserving comments via `yaml.Node`).
5. **Embedded JSON Schema (`uvm schema`):** Canonical Draft 2020-12 schema lives at `pkg/template/vm.schema.json` and is printed offline by `uvm schema`. No `AGENTS.md` files are placed inside VM directories.

## Consequences

- **Positive:** Eliminates ambiguous archive downloads, prevents duplicate downloads across identical releases, enables zero-footprint portable execution, and gives editors/AI a single live schema source of truth.
- **Negative:** Interactive prompts require a TTY; automated pipelines must configure `runtime.flavor` (and `runtime.asset` when ambiguous) or `runtime.executable` explicitly.

## Sources (Verified 2026-12-21)

- JSON Schema Draft 2020-12: https://json-schema.org/draft/2020-12/schema
- [ADR-0006](0006-repo-scoped-runtime-and-verified-downloads.md), [ADR-0007](0007-vm-yaml-schema-v2.md), [ADR-0009](0009-windows-user-visible-machines-store.md).
