# UVM Specification: Schema & CLI Interface

## 1. Declarative Machine Schema (`vm.yaml`)

Every machine directory contains a `vm.yaml`. Below is the complete specification:

```yaml
version: "1"
name: "my-workstation"    # RFC 1123 identifier (letters, numbers, -, _)
process_name: ""        # Optional OS process name (-name ...,process=<name>)
os: "linux"             # "linux" | "windows" | "other"

# Platform board & boot behavior overrides
machine:
  arch: "x86_64"        # QEMU system target ("x86_64", "aarch64")
  chipset: "q35"        # Machine board chipset ("q35", "pc", "virt")
  rtc_base: "utc"       # "utc" | "localtime" (auto from OS if omitted)
  boot_menu: true       # Firmware boot selection menu (-boot menu=on)
  no_reboot: true       # Terminate cleanly instead of looping (-no-reboot)
  disable_sleep: true   # Disable ACPI S3/S4 states on q35

# Runtime specification
runtime:
  flavor: "winq-emu"    # "winq-emu" | "qemu" | "system"
  version: "alpha10"    # Runtime folder tag
  executable: ""        # Optional explicit binary override

# Hardware compute
hardware:
  cpu:
    cores: 4
    sockets: 1
    threads: 1
    model: "host"       # "host" or explicit QEMU CPU model
  memory:
    size: "12G"
    balloon: true       # virtio-balloon-pci
    free_page_reporting: true

# Virtualization accelerator
acceleration:
  mode: "raw-native"    # "raw-native" | "hyperv-safe" | "hyperv-perf" | "tcg"
  backend: "auto"       # "auto" (whpx/kvm/hvf per host OS) | "whpx" | "kvm" | "hvf" | "tcg"
  kernel_irqchip: ""    # Optional override: "on" | "off" | "split"
  cpu_flags: []         # Optional explicit CPU feature flags override

# Graphics & display
graphics:
  mode: "venus-3d"      # "venus-3d" | "virgl-3d" | "virtio-2d" | "vga" | "headless"
  host_memory: "4G"     # Vulkan blob hostmem allocation (power of 2, for venus-3d)
  display: "sdl"        # Display backend: "sdl" | "gtk" | "vnc" | "none"
  gl: true              # Enable OpenGL/Vulkan display pipeline

# Storage configuration
storage:
  disks:
    - path: "disk.qcow2" # Relative path in VM dir (lazily created on first start)
      size: "40G"        # Used by qemu-img on first start when image is missing
      format: "qcow2"    # "qcow2" | "raw" | "vhdx" | "vmdk"
      interface: "virtio" # "virtio" | "nvme" | "scsi" | "ide" | "sd"
      cache: "writeback" # "writeback" | "none" | "writethrough" | "unsafe"
      aio: "threads"     # "threads" | "native"
      discard: "unmap"   # "unmap" | "ignore" | "none"
  isos: []               # Optional multi-ISO list (attached as readonly CD-ROM drives)

# Firmware
firmware:
  type: "uefi"          # "uefi" | "bios"
  code: ""              # Optional code path; defaults to runtime's shared edk2-x86_64-code.fd
  vars: "edk2-i386-vars.fd" # Per-machine NVRAM storage

# Network configuration
network:
  mode: "nat-portfwd"   # "nat" | "nat-portfwd" | "isolated" | "tap" | "hyperv-switch" | "none"
  model: "virtio-net-pci" # Virtual NIC model (e.g. "virtio-net-pci", "e1000")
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
  audio_backend: "sdl"  # "sdl" | "pa" | "pipewire" | "coreaudio" | "dsound"
  audio_rate: 48000     # Audio sample rate in Hz
  enable_mic: false     # Full duplex vs privacy mode (in.voices=0)
  pointer: "tablet-pinch"# "tablet-pinch" | "tablet" | "ps2" | "none"
  keyboard: "virtio"    # "virtio" | "usb" | "ps2" | "none"
  shared_folder:
    host_path: ""       # Path on host to share via 9p
    tag: "usbshare"     # Mount tag for guest (/mnt/<tag>)
    security_model: "mapped-xattr" # "mapped-xattr" | "mapped-file" | "none"
  webcam:
    enabled: false
    usb_id: ""          # "vendor:product" or empty for first USB camera
  rng: true             # virtio-rng-pci

# QEMU Monitor Protocol (Stateless lifecycle control for stop/status)
qmp:
  host: "127.0.0.1"     # Loopback bind host
  port: 44000           # TCP port (auto-allocated from 44000-44799 on init/create; 0 = dynamic)
  socket: ""            # Optional UNIX socket path (overrides host/port)

# Logging Policies (Opt-in: default disabled, zero files written unless enabled)
logging:
  enabled: false        # Set true to enable persistent disk logging
  qemu_log: "qemu.log"  # Hypervisor process log
  serial_log: "serial0.log" # Guest serial console output

# Absolute Extensibility (Pass raw QEMU flags directly)
extra_args: []
```

---

## 2. Command Line Interface (CLI) Specification

```text
uvm [command] [flags]

COMMANDS:
  create, init [name]    Create a new VM configuration (runs wizard if omitted)
  start [name]           Boot a virtual machine (defaults to current dir)
  stop <name>            Gracefully stop a running VM via per-machine QMP socket
  status [name]          Query live status via per-machine QMP socket
  logs <name> [--serial] View hypervisor log (qemu.log) or guest serial console (serial0.log)
  list                   List all registered machines in standard store
  doctor                 Verify host hypervisor capabilities (WHPX / KVM / HVF)
  setup                  Install UVM binary to user bin directory
  version                Show UVM version information

FLAGS (for 'start'):
  -c, --config <file>    Custom path to vm.yaml
  -g, --gui              Launch in silent windowless GUI mode (w.exe)
      --dry-run          Assemble and print QEMU command without executing

FLAGS (for 'create' / 'init'):
      --os <profile>     Guest profile: linux (default), linux-server, windows
      --cores <n>        Virtual CPU core count (defaults to profile minimum)
      --memory <size>    Guest RAM allocation, e.g. 4G, 8G (--ram alias)
      --disk-size <s>    Primary disk capacity, e.g. 40G, 64G
      --disk-format f    Disk container format: qcow2 (default) or raw
      --iso <path>       Primary installer ISO image path
      --virtio-iso p     Secondary VirtIO driver ISO (enables VirtIO on Windows)
      --host <os[/a]>    Target host preset: windows, linux, darwin, darwin/arm64
      --headless         Configure headless display (display: none, audio: false)
  -i, --interactive      Launch interactive setup wizard
  -f, --force            Overwrite existing vm.yaml
      --qmp-port <port>  Explicit QMP port (0 = auto-allocate from 44000-44799)

GLOBAL FLAGS:
  -v, --version         Show UVM version
  -h, --help            Show help information
```
