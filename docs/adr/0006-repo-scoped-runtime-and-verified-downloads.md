---
status: accepted
date: 2026-12-21
---

# 6. Repo-Scoped Runtimes, Verified Downloads, and Windows CLI Install Path

Supersedes [ADR-0004](0004-isolated-user-runtimes.md).

## Context

ADR-0004 established isolated per-user emulator runtimes under `<runtimes>/<flavor>-<version>/` and required SHA-256 verification without global `PATH` pollution. Two gaps surfaced:

1. Flat `<flavor>-<version>` names collide across forks and do not unambiguously identify an upstream source repository for automated downloads.
2. On Windows, `uvm setup` previously installed the `uvm.exe` CLI binary into `%LOCALAPPDATA%\uvm\bin\`, mixing executables into `FOLDERID_LocalAppData` (application data) instead of Microsoft's per-user executable folder `FOLDERID_UserProgramFiles` (`%LOCALAPPDATA%\Programs\`).

## Considered Options

- **Option 1 (Chosen):** Require strict `owner/repo` runtime identifiers stored at `<runtimes>/<owner>/<repo>/<version>/`, remove `PATH` and flat-folder fallbacks, download portable `.zip` release assets over HTTPS with fail-closed SHA-256 verification, and install `uvm.exe` to `%LOCALAPPDATA%\Programs\uvm\`.
- **Option 2:** Hybrid mode supporting both `owner/repo` and flat/system `PATH` fallback. Rejected to eliminate ambiguity and guarantee reproducible runtime selection.
- **Option 3:** Manual runtime placement only. Rejected because automated verified download was already underway in the repository.

## Decision

1. **Strict Repo-Scoped Store:** Runtimes live exclusively at `<runtimes>/<owner>/<repo>/<version>/` (or an explicit `runtime.executable` override). Neither `ResolveEnvironment` nor `uvm doctor` falls back to flat folders or system `PATH`.
2. **Input Safety:** `owner`, `repo`, and `version` segments are validated against a strict safe slug regex rejecting `.`, `..`, path separators, and control characters, plus `filepath.Rel` containment checks.
3. **Fail-Closed Verified Downloads:** `pkg/runtime/installer.go` queries GitHub Releases over HTTPS only (including redirect checks), requires a valid 64-hex SHA-256 digest from the GitHub Release asset `digest` field or a release checksum sidecar (`SHA256SUMS`, `sha256sums.txt`, `checksums.txt`, `<asset>.sha256`), refuses unverified archives, guards against zip-slip/symlinks/zip bombs, and swaps directories atomically with rollback backup.
4. **Windows CLI Install Path:** `uvm setup` installs `uvm.exe` into `%LOCALAPPDATA%\Programs\uvm\` (`FOLDERID_UserProgramFiles`) using atomic temp-file rename and updates user `PATH` via environment-variable passing (`$env:UVM_BIN_DIR`) rather than string interpolation. Data remains in `%LOCALAPPDATA%\uvm\`.

## Consequences

- **Positive:** Unambiguous fork isolation, reproducible runtime discovery, cryptographic download verification, and Microsoft Known Folders compliance on Windows.
- **Negative:** Existing flat runtime folders and `PATH`-only QEMU installs are ignored until referenced via `runtime.executable` or placed under `<runtimes>/<owner>/<repo>/<version>/`.

## Sources (Verified 2026-12-21)

- GitHub Releases API asset `digest` field: https://docs.github.com/rest/releases/assets#get-a-release-asset
- Windows Known Folders (`FOLDERID_UserProgramFiles`): Microsoft deployment conventions (`%LOCALAPPDATA%\Programs\`).
