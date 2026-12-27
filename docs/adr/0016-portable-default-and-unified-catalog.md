# ADR-0016: Portable-by-Default Execution Mode and Unified `catalog.json`

- **Status:** Accepted
- **Date:** 2026-12-27

## Context

UVM is distributed as a portable single-binary archive (`.zip` / `.tar.gz`). Users running UVM outside the standard per-user install folder should not leak `machines/`, `runtimes/`, `cache/`, or `config.yaml` into OS paths, nor should they have to download extra marker files or set environment variables. In addition, the catalog file is evolving beyond runtimes alone to cover the broader UVM ecosystem.

## Decision

1. **Deterministic execution mode detection (no marker files or env vars):**
   - **Installed mode:** real directory of `os.Executable()` (after `EvalSymlinks`, case-insensitive on Windows) matches `config.ResolveBinInstallDir(goos)` (`%LOCALAPPDATA%\Programs\uvm\` on Windows, `$XDG_BIN_HOME` or `~/.local/bin` on POSIX). Uses standard OS paths.
   - **Portable mode (default everywhere else):** stores `machines/`, `runtimes/`, `cache/`, and optional `config.yaml` directly beside the running executable.
2. **Strict in-place self-upgrade vs explicit setup:**
   - `uvm upgrade [self] [--check | --dry-run]` upgrades only the currently running executable in place (portable upgrades itself; installed upgrades itself) via verified GitHub Release download.
   - `uvm setup [--force]` installs or upgrades the running binary into the standard per-user install directory (offline-safe, refusing accidental downgrades without `--force`) and registers user `PATH` on Windows.
   - `uvm update` performs a read-only refresh/check (shows mode, CLI release status, and refreshes `catalog.json` without changing binaries).
3. **Unified catalog naming:**
   - Rename local cache file from `runtime-catalog.json` to `catalog.json`.
   - Rename repository catalog file from `catalog/runtimes.json` to `catalog/catalog.json` (`DefaultCatalogURL`).

## Consequences

- **Positive:** Portable and installed copies coexist on the same host with zero cross-talk; zero manual setup required for portable usage; consistent `apt`-style `update` / `upgrade` semantics.
- **Negative:** Running `uvm` from an arbitrary temporary folder creates portable folders beside it if stateful commands (`create`, `update`, `start`) are invoked.
