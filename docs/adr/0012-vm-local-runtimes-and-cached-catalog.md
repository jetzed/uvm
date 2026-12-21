---
status: accepted
date: 2026-12-21
---

# 12. VM-Local Runtimes, Per-Package Metadata, and Cached Runtime Catalog

## Context

Users need both portable self-contained VM bundles (storing a runtime directly inside `<vmDir>/runtimes/`) and an `apt update`-style local cache listing installed, updatable, and downloadable runtimes without hardcoding third-party repository registries in the Go binary.

## Decision

1. **Metadata Placement:** Keep `.uvm-meta.json` **inside** each `<asset-stem>/` directory (matching `.dist-info`, `package.json`, and Homebrew `INSTALL_RECEIPT.json`), ensuring atomic swaps and zero orphaned sibling files on manual move/delete.
2. **VM-Local Runtime Discovery & Install Destination:** When `--runtime-dir` is not specified, `uvm start` checks `<vmDir>/runtimes/` before the shared store (`%LOCALAPPDATA%\uvm\runtimes\` / `$XDG_DATA_HOME/uvm/runtimes/`). On TTY downloads, users choose between the shared store (default) or `<vmDir>/runtimes/`.
3. **Cached Runtime Catalog (`runtime-catalog.json`):** `uvm runtime update` queries GitHub Releases for all known repos (discovered from installed 4-level runtimes, registered VM `vm.yaml` files, and optional `config.yaml` `runtime_sources` / HTTPS `catalog_urls` — zero hardcoded repos in Go) and writes `%LOCALAPPDATA%\uvm\cache\runtime-catalog.json` (`$XDG_CACHE_HOME/uvm/runtime-catalog.json` on POSIX) with `last_checked_at` and a 7-day staleness threshold.
4. **Side-by-Side Updates vs. Host-Managed Binaries:** Newer releases downloaded into UVM's isolated 4-level store are placed alongside older versions so pinned VMs never break. System `PATH` QEMU binaries are labeled `[system PATH - host-managed]` and are never modified or overwritten by UVM.
5. **CLI Inspection:** `uvm runtime list` displays cached status and prints a 1-line staleness notice after 7 days; interactive `uvm start` surfaces catalog downloads/updates without surprising background network requests in `--dry-run` or non-TTY scripts.

## Consequences

- **Positive:** Portable VMs work seamlessly, `uvm runtime update` / `list` deliver `apt update`-like visibility without hardcoded registries, and pinned VMs remain isolated from newer runtime releases.
- **Negative:** Discovering brand-new third-party repositories not yet referenced in any VM requires adding them to `runtime_sources` or `catalog_urls` in `config.yaml`.
