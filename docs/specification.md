# UVM Specification: Schema v3 & CLI Interface

## 1. Declarative Machine Schema (`vm.yaml`) — Schema v3 Reference

Every machine directory contains a `vm.yaml` (or `vm.yml`) adhering to schema version `"3"` (decoupled from CLI SemVer; see [ADR-0014](adr/0014-vm-yaml-schema-v3-profiles.md)). Legacy schema `"1"` and `"2"` files are rejected. See [`docs/examples/`](examples/linux.yaml) for external example configs.

```yaml
version: "3"
name: "my-workstation"    # 1-63 ASCII alphanumeric, hyphens, or underscores

profiles:
  - name: "base"          # Unique profile identifier
    default: true         # Optional; exactly one profile may be marked default: true
    arch: "x86_64"        # Optional target QEMU arch ("x86_64" [default] | "aarch64")

    # Runtime specification (strict owner/repo or explicit executable; ADR-0006)
    runtime:
      flavor: "owner/repo"  # GitHub repo reference unless executable is set
      version: "latest"     # Release tag (or "latest")
      asset: ""             # Optional exact archive filename (.zip/.tar.gz/.tgz) or glob pattern
      executable: ""        # Optional explicit binary override

    # Virtual disks for lazy provisioning via qemu-img on first start
    disks:
      - path: "disk.qcow2"  # Relative path inside VM dir (or existing external path)
        size: "40G"         # Used by qemu-img when image is missing
        format: "qcow2"     # Optional; auto-detected from extension if omitted

    # UEFI firmware (shared read-only code + per-profile writable profiles/<slug>/vars.fd)
    firmware:
      code: ""              # Optional shared code path
      vars: "edk2-i386-vars.fd" # Template NVRAM filename copied into profiles/<slug>/vars.fd

    # Optional child-process environment overrides (e.g. Vulkan ICD selection)
    env: {}

    # Raw QEMU flags passed directly to the emulator (expanded via SplitArg)
    args:
      - "-machine q35,accel=tcg"
      - "-smp 2"
      - "-m 4G"
      - "-vga std"
      - "-display sdl"
      - "-drive file=disk.qcow2,format=qcow2,if=virtio,cache=writeback,aio=threads,discard=unmap"
      - "-nic user,model=virtio-net-pci"
      - "-device usb-tablet"
      - "-device virtio-rng-pci"
      - "-qmp tcp:127.0.0.1:44000,server,nowait"

  - name: "light"
    extends: "base"       # CSS-style cascading inheritance (detects missing parents & cycles)
    args:
      - "-smp 2"          # Single-value flags replace parent entries in place
      - "-m 2G"           # Repeatable flags (-device, -drive, -nic, ...) are appended
```

### Profile Inheritance (`extends`)

- Child profiles override scalar fields (`arch`, `runtime`, `disks`, `firmware`) and merge `env` keys.
- In `args`, single-value flags (e.g. `-smp`, `-m`, `-machine`, `-display`) replace matching parent entries in place.
- Repeatable flags (`-device`, `-drive`, `-nic`, `-netdev`, `-net`, `-audiodev`, `-chardev`, `-object`, `-global`, `-serial`, `-cdrom`, `-fda`, `-fdb`, `-add-fd`, `-fw_cfg`, `-smbios`) are appended.
- Per-profile mutable state (NVRAM `vars.fd`, `qemu.log`, `serial0.log`) lives under `profiles/<slug>/`.

---

## 2. Command Line Interface (CLI) Specification

```text
uvm [command] [flags]

COMMANDS:
  create <name>          Create a new VM from the minimal embedded template
  start [target]         Boot a VM (machine name, directory, or direct path to vm.yaml)
  stop <name>            Gracefully stop a running VM via QMP ACPI signal
  status [name]          Query live status via QMP
  logs <name> [--serial] View per-profile hypervisor log (qemu.log) or serial console (serial0.log)
  list                   List all registered machines (vm.yaml / vm.yml) in standard store
  doctor                 Verify host hypervisor capabilities and isolated runtime store
  setup [--force]        Install/upgrade running binary into standard user install dir and PATH
  update                 Refresh catalog.json (UVM + runtimes) without modifying binaries
  upgrade [target]       Upgrade UVM and outdated runtimes (or pass 'self' / 'owner/repo')
  runtime <update|list>  Refresh or display cached catalog.json (7-day staleness)
  schema                 Print the embedded JSON Schema for vm.yaml (schema v3)
  version                Show UVM version information

FLAGS (for 'start'):
  -p, --profile <name>    Select profile to launch (overrides default: true)
  -c, --config <file>     Custom path to vm.yaml
      --runtime-dir <dir> Override runtimes store directory (portable mode)
  -g, --gui               Launch in silent windowless GUI mode (w.exe)
      --dry-run           Compile and print QEMU command without executing

FLAGS (for 'create'):
      --runtime <repo>         GitHub emulator repository (owner/repo)
      --runtime-version <tag>  Emulator release tag (default: latest)
      --runtime-asset <glob>   Exact archive filename (.zip/.tar.gz/.tgz) or glob pattern
  -f, --force                  Overwrite existing vm.yaml

GLOBAL FLAGS:
  -v, --version         Show UVM version
  -h, --help            Show help information
```
