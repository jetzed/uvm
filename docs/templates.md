# UVM Templates & Examples

## 1. Embedded Minimal Fallback (ADR-0001 / ADR-0014)

UVM embeds exactly **one** neutral, OS-agnostic fallback template inside the binary:

- [`pkg/template/sample-minimal.yaml`](../pkg/template/sample-minimal.yaml) — schema v3, single `base` profile (`default: true`), `accel=tcg`, `-vga std`, `-display sdl`, zero hardcoded guest service ports.

`uvm create <name> [--runtime <owner/repo>] [--runtime-version <tag>] [--runtime-asset <glob>]` scaffolds `vm.yaml` from this template without hardcoding guest distributions or service ports.

## 2. External Example Configurations (`docs/examples/`)

OS-specific examples live outside the compiled binary and are validated by `TestDocsExamplesLoadAndCompile`:

- [`docs/examples/linux.yaml`](examples/linux.yaml) — schema v3 Linux workstation baseline with `base` and `light` profiles.
- [`docs/examples/windows.yaml`](examples/windows.yaml) — schema v3 Windows 10/11 inbox-driver baseline.

## 3. Planned Remote Template Catalog

A remote template catalog downloader (`uvm template list` / fetch) is deferred to a future milestone. Any catalog format will remain external data consumed as plain `vm.yaml` files.
