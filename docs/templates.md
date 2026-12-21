# UVM Templates & Examples

## 1. Embedded Minimal Fallback (ADR-0001 / ADR-0007)

UVM embeds exactly **one** neutral, OS-agnostic fallback template inside the binary:

- [`pkg/template/sample-minimal.yaml`](../pkg/template/sample-minimal.yaml) — schema v2, `os: "other"`, `acceleration.mode: "tcg"`, `graphics.mode: "vga"`, `network.mode: "nat"`, `network.ports: []`, `peripherals.audio: "none"`.

`uvm create <name> [--runtime <owner/repo>] [--runtime-version <tag>]` scaffolds `vm.yaml` from this template without hardcoding guest distributions or service ports.

## 2. External Example Configurations (`docs/examples/`)

OS-specific examples live outside the compiled binary and are validated by `TestDocsExamplesLoadAndCompile`:

- [`docs/examples/linux.yaml`](examples/linux.yaml) — schema v2 Linux workstation baseline.
- [`docs/examples/windows.yaml`](examples/windows.yaml) — schema v2 Windows 10/11 inbox-driver baseline.

## 3. Planned Remote Template Catalog

A remote template catalog downloader (`uvm template list` / fetch) is deferred to a future milestone. Any catalog format will remain external data consumed as plain `vm.yaml` files.
