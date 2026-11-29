# UVM Host × Guest Profile Generator & Examples

## 1. Host × Guest Synthesizer & Template Model

`uvm create` generates a transparent, editable `vm.yaml` dynamically from **Host Capabilities** (`windows`, `linux`, `darwin`, including `darwin/arm64`) and **Guest Profile** (`linux`, `windows`) with sweet-spot hardware defaults (`2` vCPUs, `4G` RAM) — never locking anything inside compiled code at runtime.

| Guest Profile | Default vCPUs | Default RAM | Default Disk (`qcow2`) | Storage / NIC / Display Strategy |
| :--- | :---: | :---: | :---: | :--- |
| **`linux`** (default) | 2 | 4G | 40G | `virtio` + `virtio-net-pci` + Host-accelerated 3D (`venus-3d` on Windows, `virgl-3d` on Linux, `virtio-2d` Cocoa on macOS) |
| **`windows`** | 2 | 4G | 64G | `hyperv-safe` (`raw-native` on `darwin/arm64`); **inbox** `nvme` + `e1000e` + `vga` out of the box, upgraded automatically to `virtio` + `virtio-net-pci` + `virtio-2d` when a VirtIO ISO is provided in the wizard |

- Disks are **thin-provisioned `qcow2` by default** (`disk.qcow2`) and created lazily on first `uvm start` so users can review or adjust specs (RAM, vCPUs, disk size, ISOs, or `graphics.mode: "headless"` for SSH servers) directly in `vm.yaml` before allocating storage.

---

## 2. Minimal Example Configurations (`docs/examples/`)

Instead of embedding a single rigid YAML sample in the Go binary, UVM maintains two validated, minimal starter examples in documentation (see [CLI Specification](specification.md) for the full maximal schema):

- [`docs/examples/linux.yaml`](examples/linux.yaml) — Linux workstation baseline (Venus 3D / VirtIO, thin-provisioned `qcow2`, note for switching to `headless` SSH mode).
- [`docs/examples/windows.yaml`](examples/windows.yaml) — Windows 10/11 baseline (inbox `nvme` + `e1000e` + `vga` + Hyper-V safe enlightenments, plus note for upgrading to full VirtIO).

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
