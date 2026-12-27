# ADR-0015: Verified Three-Way Self-Upgrade (`uvm update` & `uvm upgrade`)

- **Status:** Accepted
- **Date:** 2026-12-27

## Context

Users may invoke `uvm` either from a downloaded binary (e.g. `Downloads`) or from the per-user install location (`%LOCALAPPDATA%\Programs\uvm\uvm.exe` on Windows, `$XDG_BIN_HOME/uvm` or `~/.local/bin/uvm` on POSIX). Downloading blindly from GitHub wastes bandwidth when the running binary is already current, and unverified downloads risk supply-chain tampering.

## Decision

1. Follow `apt`-style separation of concerns backed by `pkg/updater/`:
   - `uvm update` — read-only refresh/check: checks UVM's three-way release status and refreshes `runtime-catalog.json` without modifying any binary.
   - `uvm upgrade [self] [--check | --dry-run]` — applies the verified three-way upgrade to the installed UVM binary. (Selective runtime upgrades are deferred to a future milestone.)
2. Compare three SemVer 2.0.0 values before acting:
   - **Running** executable (`version.Version`).
   - **Installed** executable in the standard install directory (probed via `<installed> version`).
   - **Latest** GitHub Release tag from `https://api.github.com/repos/jetzed/uvm/releases/latest`.
3. Choose the minimal safe action:
   - `noop` when `installed >= max(running, latest)` (or already running from the install path at the highest version).
   - `copy-local` when `running >= latest` and `installed` is missing or older (atomically copies the running binary with zero network download).
   - `download-github` when `latest > running` and `latest > installed` (or missing).
4. Reuse ADR-0006 supply-chain guards for remote updates:
   - HTTPS-only requests and redirects.
   - Fail-closed constant-time SHA-256 verification via GitHub asset `digest` or `SHA256SUMS`.
   - Archive extraction in a private `os.MkdirTemp("", "uvm-update-*")` directory removed via `defer os.RemoveAll`, rejecting traversal/symlink/hardlink entries and enforcing size caps.
   - Atomic staging and rename into the install directory (on Windows, renaming a running executable to `.old` before replacement and cleaning up stale `.old` files).

## Consequences

- **Positive:** Zero unnecessary re-downloads, zero leftover temp files, verified updates matching `release.yml` assets and `SHA256SUMS`.
- **Negative:** Requires HTTPS access to GitHub API to determine the latest remote version.
