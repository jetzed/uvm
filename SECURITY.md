# Security Policy

## Supported Versions

Only the latest minor release on `main` (currently `0.x`) receives security fixes.

## Reporting a Vulnerability

Please report suspected vulnerabilities privately using **GitHub Security Advisories** on `jetzed/uvm` (preferred) rather than opening a public issue.

Include:
- Affected version or commit SHA
- Reproduction steps or proof of concept
- Potential impact (e.g. runtime download integrity, path traversal, QMP/CLI handling)

## Security Guarantees

- Downloaded runtime archives must pass HTTPS-only redirect checks, fail-closed SHA-256 verification (GitHub Release asset `digest` or checksum sidecar), zip-slip/symlink/size guards, and atomic directory swaps.
- Secrets, VM disk images, logs, and runtime binaries must never be committed to git.
