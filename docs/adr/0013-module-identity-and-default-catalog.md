---
status: accepted
date: 2026-12-22
---

# 13. Canonical Module Identity, Curated Catalog URL, and Pinned Supply Chain

## Context

Prior to the first push to `https://github.com/jetzed/uvm`, several local-only deferrals remained from [ADR-0008](0008-repository-standards-and-ci-gates.md):

1. `go.mod` still used the non-importable bare path `module uvm`.
2. `LICENSE` contained only the short Apache 2.0 header notice rather than the full official license text, and `SECURITY.md` was absent.
3. Fresh machines running `uvm runtime update` had no default curated catalog URL, causing cold-start discovery to return zero repositories.
4. CI workflow actions used floating tags marked `# TODO(pin-sha)`, and `gopkg.in/yaml.v3` (archived/unmaintained) remained in `go.mod`.

## Decision

1. **Module Identity & Remote:** Set `module github.com/jetzed/uvm` in `go.mod` (and update all Go imports and CI `-ldflags`), and add `origin` pointing to `https://github.com/jetzed/uvm.git`.
2. **Separate Remote Catalog vs. Local State:** Host the curated read-only catalog at `catalog/runtimes.json` in `jetzed/uvm` and point `runtime.DefaultCatalogURL` to its raw GitHub URL (overridable or disabled via `catalog_urls: []` in `config.yaml`). Local machine cache remains separate in `runtime-catalog.json` and `.uvm-meta.json`.
3. **Schema Pointer for Editors & AI:** Add `# yaml-language-server: $schema=https://raw.githubusercontent.com/jetzed/uvm/main/pkg/template/vm.schema.json` to `sample-minimal.yaml` and `docs/examples/*.yaml` while keeping `uvm schema` embedded offline.
4. **Full License & Security Policy:** Replace `LICENSE` with the full official Apache 2.0 text and add `SECURITY.md`.
5. **Supply Chain Completion:** Migrate `gopkg.in/yaml.v3` to `go.yaml.in/yaml/v3` and pin all GitHub Actions in `.github/workflows/*.yml` to exact 40-character commit SHAs (`actions/checkout` `v7.0.1`, `actions/setup-go` `v7.1.0`, `golangci/golangci-lint-action` `v9.3.0`).

## Consequences

- **Positive:** Repository is Go-importable, legally complete, SHA-pinned, free of deprecated `gopkg.in/yaml.v3`, and solves cold-start runtime discovery without hardcoding third-party repos in Go.
- **Negative:** Live HTTP verification of `DefaultCatalogURL` and `$schema` raw GitHub URLs depends on pushing `main` to `jetzed/uvm`.
