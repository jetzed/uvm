# UVM Templates & Remote Catalog Specification

## 1. Template Model

A template in UVM is simply a pre-configured `vm.yaml` template file with variable substitutions (such as `${NAME}`, `${DISK_SIZE}`).

Templates are **never compiled into the Go binary** (except for one embedded minimal fallback sample). They are distributed as lightweight text files.

---

## 2. Embedded Sample Template (`sample.yaml`)

Built directly into the Go binary using `//go:embed sample.yaml` and used by `uvm create` / `uvm init` with automated QMP port allocation (`44000-44799`). See [`pkg/template/sample.yaml`](../pkg/template/sample.yaml) for the full documented default profile.

```yaml
version: "1"
name: "sample-vm"
os: "linux"

machine:
  arch: "x86_64"
  chipset: "q35"

runtime:
  flavor: "winq-emu"
  version: "alpha10"

hardware:
  cpu:
    cores: 4
    sockets: 1
    threads: 1
    model: "host"
  memory:
    size: "8G"
    balloon: true
    free_page_reporting: true

acceleration:
  mode: "raw-native"
  backend: "auto"

graphics:
  mode: "venus-3d"
  host_memory: "4G"
  display: "sdl"
  gl: true

storage:
  disks:
    - path: "disk.raw"
      size: "60G"
      format: "raw"
      cache: "writeback"
      aio: "threads"

firmware:
  type: "uefi"

network:
  mode: "nat-portfwd"
  ports:
    - host: 2222
      guest: 22
      protocol: "tcp"

peripherals:
  audio: "virtio"
  pointer: "tablet-pinch"
  keyboard: "virtio"
  rng: true

qmp:
  host: "127.0.0.1"
  port: 44000

logging:
  enabled: false
  qemu_log: "qemu.log"
  serial_log: "serial0.log"
```

---

## 3. Planned Remote Catalog Manifest (`index.json`)

_(Future Roadmap — planned remote registry manifest format)_:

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

qmp:
  host: "127.0.0.1"
  port: 44000

logging:
  enabled: true
  qemu_log: "qemu.log"
  serial_log: "serial0.log"
```
