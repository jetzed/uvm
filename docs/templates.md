# UVM Templates & Remote Catalog Specification

## 1. Template Model

A template in UVM is simply a pre-configured `vm.yaml` template file with variable substitutions (such as `${NAME}`, `${DISK_SIZE}`).

Templates are **never compiled into the Go binary** (except for one embedded minimal fallback sample). They are distributed as lightweight text files.

---

## 2. Embedded Minimal Fallback Sample (`sample-minimal.yaml`)

Built directly into the Go binary using `//go:embed sample-minimal.yaml`. Provides guaranteed offline initialization with universal compatibility:

```yaml
version: "1"
name: "minimal-vm"
os: "other"

runtime:
  flavor: "system"
  version: "default"

hardware:
  cpu:
    cores: 2
    model: "qemu64"
  memory:
    size: "2G"
    balloon: false

acceleration:
  mode: "tcg"

graphics:
  mode: "vga"
  display: "sdl"

storage:
  disks:
    - path: "disk.qcow2"
      size: "20G"
      format: "qcow2"

firmware:
  type: "bios"

network:
  mode: "nat-portfwd"
  ports:
    - host: 2222
      guest: 22
      protocol: "tcp"

peripherals:
  audio: "none"
  pointer: "tablet"
  keyboard: "usb"
```

---

## 3. Remote Catalog Manifest (`index.json`)

The remote template registry endpoint exposes a simple manifest:

```json
{
  "version": "1",
  "updated_at": "2026-11-27T00:00:00Z",
  "templates": [
    {
      "name": "omarchy-venus3d",
      "os": "linux",
      "title": "Arch Linux (Omarchy) with Vulkan Venus 3D",
      "description": "High-performance Wayland/Hyprland workstation with 3D Vulkan acceleration and VirtIO sound.",
      "url": "https://raw.githubusercontent.com/omarchy/uvm-templates/main/templates/omarchy-venus3d.yaml",
      "recommended_runtime": "winq-emu-alpha10"
    },
    {
      "name": "windows11-safe-whpx",
      "os": "windows",
      "title": "Windows 11 WHPX Safe Profile",
      "description": "Freeze-proof Windows 11 VM with VirtIO-GPU WDDM and software IRQ chip handling.",
      "url": "https://raw.githubusercontent.com/omarchy/uvm-templates/main/templates/windows11-safe.yaml",
      "recommended_runtime": "winq-emu-alpha10"
    },
    {
      "name": "ubuntu-headless-server",
      "os": "linux",
      "title": "Ubuntu Server (Headless DevBox)",
      "description": "Minimal headless server with SSH port forwarding.",
      "url": "https://raw.githubusercontent.com/omarchy/uvm-templates/main/templates/ubuntu-headless.yaml",
      "recommended_runtime": "qemu-system"
    }
  ]
}
```

---

## 4. Reference Template: `omarchy-venus3d.yaml`

```yaml
version: "1"
name: "omarchy"
os: "linux"

runtime:
  flavor: "winq-emu"
  version: "alpha10"

hardware:
  cpu:
    cores: 4
    model: "host"
  memory:
    size: "12G"
    balloon: true
    free_page_reporting: true

acceleration:
  mode: "raw-native"

graphics:
  mode: "venus-3d"
  host_memory: "6G"
  display: "sdl"
  gl: true

storage:
  disks:
    - path: "arch.raw"
      size: "60G"
      format: "raw"
      cache: "writeback"
      aio: "threads"

firmware:
  type: "uefi"
  code: "edk2-x86_64-code.fd"
  vars: "edk2-i386-vars.fd"

network:
  mode: "nat-portfwd"
  ports:
    - host: 2223
      guest: 22
      protocol: "tcp"
    - host: 3390
      guest: 3389
      protocol: "tcp"

peripherals:
  audio: "virtio"
  enable_mic: false
  pointer: "tablet-pinch"
  keyboard: "virtio"
  rng: true
  serial_log: "serial.log"

extra_args:
  - "-global"
  - "ICH9-LPC.disable_s3=1"
  - "-global"
  - "ICH9-LPC.disable_s4=1"
```
