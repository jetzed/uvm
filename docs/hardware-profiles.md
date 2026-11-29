# UVM Hardware & Acceleration Profiles

UVM abstracts complex QEMU command-line configurations into logical, standardized hardware levels.

---

## 1. Accelerator Profiles (`acceleration.mode` & `backend`)

With `acceleration.backend: auto`, UVM selects `whpx` (Windows), `kvm` (Linux), or `hvf` (macOS), or any explicit driver override:

| Mode              | Compiled Flags Example (`whpx` / `kvm`) | Best For                      | Description                                                                                                 |
| :---------------- | :-------------------------------------- | :---------------------------- | :---------------------------------------------------------------------------------------------------------- |
| **`raw-native`**  | `-accel kvm` / `-accel whpx`            | Linux Guests, LUKS Encryption | Pure host CPU passthrough. Prevents synthetic timer skew on Linux guests.                                   |
| **`hyperv-safe`** | `-accel whpx,kernel-irqchip=off`        | Windows 10/11 Guests          | Enables core Hyper-V enlightenments with software interrupt routing on WHPX. Eliminates BSODs and freezes.  |
| **`hyperv-perf`** | `-accel whpx`                           | High-load Windows VMs         | Maximum Hyper-V acceleration with synthetic timers and frequencies (`hv_synic`, `hv_stimer`, `hv_frequencies`). |
| **`tcg`**         | `-accel tcg`                            | Fallback / Emulation          | Software instruction translation without hardware virtualization extensions.                                |

---

## 2. Graphics Acceleration (`graphics.mode`)

| Profile         | QEMU Device & Display Mapping                     | Requirements                                 | Performance                                           |
| :-------------- | :------------------------------------------------ | :------------------------------------------- | :---------------------------------------------------- |
| **`venus-3d`**  | `-device virtio-vga-gl,blob=on,hostmem=...,venus=on -display sdl,gl=on` | Vulkan 1.3+ on Host, Wayland / Mesa on Guest | Near-native 3D graphics, seamless desktop compositing |
| **`virgl-3d`**  | `-device virtio-vga-gl -display sdl,gl=on`        | OpenGL 4.3+ on Host                          | Standard Linux 3D acceleration                        |
| **`virtio-2d`** | `-vga none -device virtio-gpu-pci,id=gpu0 -display sdl` | VirtIO Guest Driver                    | Smooth 2D desktop without host GPU offload            |
| **`vga`**       | `-vga std -display sdl`                           | Universal                                    | Compatibility fallback                                |
| **`headless`**  | `-display none`                                   | Server workloads                             | Console/Serial access only                            |

---

## 3. Audio & Peripherals

- **VirtIO Sound (`peripherals.audio: virtio`):** Ultra-low latency 48kHz audio duplex over PCI VirtIO bus.
- **Multi-Touch Pinch/Zoom (`peripherals.pointer: tablet-pinch`):** VirtIO Tablet integration mapped to absolute desktop coordinates supporting native trackpad gesture events.
- **Dynamic Memory Ballooning:** Utilizes `virtio-balloon-pci` with `free-page-reporting=on`. When the guest operating system frees memory from cache or closed applications, host RAM is instantly reclaimed.
