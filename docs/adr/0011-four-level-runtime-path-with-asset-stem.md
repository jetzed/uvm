---
status: accepted
date: 2026-12-21
---

# 11. Four-Level Runtime Store Layout Including Asset Package Stem

Amends the 3-level runtime path in [ADR-0006](0006-repo-scoped-runtime-and-verified-downloads.md) and [ADR-0010](0010-asset-selection-meta-dedup-portable-and-tty-choice.md).

## Context

Under `<runtimes>/<owner>/<repo>/<version>/`, two practical issues remained:

1. Looking in File Explorer or `uvm doctor` showed only the repository release tag (e.g., `v1.0.0`), hiding which actual emulator package (e.g., `winq-emu-alpha10-portable`) was extracted inside.
2. If a single release tag publishes multiple distinct runtime archives (such as `x64` vs. `arm64` or `alpha10` vs. `alpha12`), storing them directly under `<version>/` causes collisions and overwrites.

## Decision

Store every installed runtime archive under a strict 4-level path:

`<runtimes>/<owner>/<repo>/<version>/<asset-stem>/`

(Example: `%LOCALAPPDATA%\uvm\runtimes\omacom\try-omarchy-windows\v1.0.0\winq-emu-alpha10-portable\`.)

1. `asset-stem` is derived by stripping `.zip` and validated via `config.ValidatePathSegment` plus `filepath.Rel` containment checks.
2. `ResolveEnvironment` checks matching `<asset-stem>` subdirectories under `<version>/` using optional `runtime.asset` (exact or glob). When more than one matches, it fails loudly asking for `runtime.asset`.
3. `pkg/runtime/meta.go` (`.uvm-meta.json` and SHA-256 deduplication) and `pkg/doctor` scan strictly the 4-level layout; flat and 3-level legacy directories are ignored.

## Consequences

- **Positive:** Clear human readability (release tag + package name side-by-side) and collision-free multi-asset support under the same release tag.
- **Negative:** Existing 3-level runtime directories must be moved into `<version>/<asset-stem>/` (with `.uvm-meta.json` inside) or re-downloaded.
