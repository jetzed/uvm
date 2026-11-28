# UVM Specification: Schema & CLI Interface

## 1. Declarative Machine Schema (`vm.yaml`)

Every machine directory contains a `vm.yaml`. Below is the complete specification:

```yaml
version: "1"
name: "my-workstation"
os: "linux"             # "linux" | "windows" | "other"

# Runtime specification
runtime:
  flavor: "winq-emu"    # "winq-emu" | "qemu" | "custom"
  version: "alpha10"    # Version tag or "system"
  executable: ""        # Optional explicit binary override

# Hardware compute
hardware:
  cpu:
    cores: 4
    model: "host"       # "host" or CPU feature string
  memory:
    size: "12G"
    balloon: true       # virtio-balloon-pci
    free_page_reporting: true

# Virtualization accelerator
acceleration:
  mode: "raw-native"    # "raw-native" | "hyperv-safe" | "hyperv-perf" | "tcg"

# Graphics & display
graphics:
  mode: "venus-3d"      # "venus-3d" | "virgl-3d" | "virtio-2d" | "vga" | "headless"
  host_memory: "6G"     # Vulkan blob hostmem allocation (for venus-3d)
  display: "sdl"        # "sdl" | "none"
  gl: true              # Hardware OpenGL/Vulkan display backend

# Storage configuration
storage:
  disks:
    - path: "arch.raw"
      size: "60G"       # Used if disk is created automatically
      format: "raw"     # "raw" | "qcow2" | "vhdx" | "vmdk"
      cache: "writeback"# "writeback" | "none" | "writethrough" | "unsafe"
      aio: "threads"    # "threads" | "native"

# Firmware
firmware:
  type: "uefi"          # "uefi" | "bios"
  code: ""              # Optional code path; defaults to runtime's shared edk2-x86_64-code.fd
  vars: "edk2-i386-vars.fd" # Per-machine NVRAM storage

# Network configuration
network:
  mode: "nat-portfwd"   # "nat" | "nat-portfwd" | "isolated" | "tap" | "hyperv-switch" | "none"
  ports:
    - host: 2223
      guest: 22
      protocol: "tcp"
    - host: 3390
      guest: 3389
      protocol: "tcp"
  tap_interface: ""     # For "tap" mode (e.g., "tap0")
  hyperv_switch: ""     # For "hyperv-switch" mode

# Peripherals & host integration
peripherals:
  audio: "virtio"       # "virtio" | "intel-hda" | "ac97" | "none"
  enable_mic: false     # Full duplex vs privacy mode (in.voices=0)
  pointer: "tablet-pinch"# "tablet-pinch" | "tablet" | "ps2" | "none"
  keyboard: "virtio"    # "virtio" | "usb" | "ps2" | "none"
  shared_folder:
    host_path: ""       # Path on host to share via 9p
    tag: "usbshare"     # Mount tag for guest (/mnt/<tag>)
  webcam:
    enabled: false
    usb_id: ""          # "vendor:product" or empty for first USB camera
  rng: true             # virtio-rng-pci

# Logging Policies (Opt-in: default disabled, zero files written unless enabled)
logging:
  enabled: false        # Set true to enable persistent disk logging
  qemu_log: "qemu.log"  # Hypervisor process log
  serial_log: "serial0.log" # Guest serial console output

# Absolute Extensibility (Pass raw QEMU flags directly)
extra_args: []
```

---

## 2. Global Configuration Schema (`config.yaml`)

Stored in `%APPDATA%\uvm\config.yaml` (Windows) or `~/.config/uvm/config.yaml` (Linux):

```yaml
version: "1"
default_runtime: "winq-emu-alpha10"
log_level: "info" # "debug" | "info" | "warn" | "error"

# Path overrides (Leave empty for OS standard defaults)
paths:
  machines: "" # Overrides %LOCALAPPDATA%\uvm\machines
  runtimes: "" # Overrides %LOCALAPPDATA%\uvm\runtimes
  cache: "" # Overrides %LOCALAPPDATA%\uvm\cache

# Remote Registries
registries:
  templates: "https://raw.githubusercontent.com/omarchy/uvm-templates/main/index.json"
  runtimes: "https://raw.githubusercontent.com/omarchy/uvm-runtimes/main/manifest.json"
```

---

## 3. Command Line Interface (CLI) Specification

```text
uvm [command] [flags]

COMMANDS:
  init <name>         Initialize a new VM directory from a template
  start [name]        Boot a virtual machine (defaults to current dir)
  stop <name>         Gracefully stop a running VM via QMP ACPI signal
  status [name]       Query live status via QMP socket (running, paused, memory)
  logs <name> [--serial] View hypervisor log (qemu.log) or guest serial console (serial0.log)
  list                List all known machines and active states
  doctor              Verify host hypervisor capabilities (WHPX / KVM)
  runtime             Manage portable emulator runtimes
    list              List installed and remote runtimes
    install <target>  Download and verify a runtime
  template            Manage machine templates
    list              Browse available templates from registry
    show <name>       Display details of a template
  setup               Self-install UVM to user bin and configure PATH

FLAGS:
  -c, --config <file> Custom path to vm.yaml
  -g, --gui           Launch in silent windowless GUI mode (w.exe)
  -d, --debug         Enable verbose QEMU tracing and output debug log
      --dry-run       Assemble and print QEMU command without executing
  -v, --version       Show UVM version
  -h, --help          Show help information
```
