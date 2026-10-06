# UVM Hardware & Acceleration Profiles

UVM abstracts complex QEMU command-line configurations into logical, standardized hardware levels.

---

## 1. Accelerator Profiles (`acceleration.mode`)

| Mode              | WHPX Flag Translation            | Best For                      | Description                                                                                                 |
| :---------------- | :------------------------------- | :---------------------------- | :---------------------------------------------------------------------------------------------------------- |
| **`raw-native`**  | `-accel whpx`                    | Linux Guests, LUKS Encryption | Pure host CPU passthrough. Prevents Hyper-V timer synchronization skews on Linux guests.                    |
| **`hyperv-safe`** | `-accel whpx,kernel-irqchip=off` | Windows 10/11 Guests          | Enables core Hyper-V enlightenments with software interrupt routing. Eliminates BSOD and freeze conditions. |
| **`hyperv-perf`** | `-accel whpx,kernel-irqchip=on`  | High-load Windows VMs         | Maximum Hyper-V acceleration with hardware interrupt virtualization.                                        |
| **`tcg`**         | `-accel tcg`                     | Fallback / Emulation          | Software instruction translation without virtualization extensions.                                         |

---

## 2. Graphics Acceleration (`graphics.mode`)

| Profile         | QEMU Device Mapping                 | Requirements                                 | Performance                                           |
| :-------------- | :---------------------------------- | :------------------------------------------- | :---------------------------------------------------- |
| **`venus-3d`**  | `-device virtio-gpu-gl,hostmem=...` | Vulkan 1.3+ on Host, Wayland / Mesa on Guest | Near-native 3D graphics, seamless desktop compositing |
| **`virgl-3d`**  | `-device virtio-vga-gl`             | OpenGL 4.3+ on Host                          | Standard Linux 3D acceleration                        |
| **`virtio-2d`** | `-device virtio-vga`                | VirtIO Guest Driver                          | Smooth 2D desktop without host GPU offload            |
| **`vga`**       | `-vga std`                          | Universal                                    | Compatibility fallback                                |
| **`headless`**  | `-nographic`                        | Server workloads                             | Console/Serial access only                            |

---

## 3. Audio & Peripherals

- **VirtIO Sound (`peripherals.audio: virtio`):** Ultra-low latency 48kHz audio duplex over PCI VirtIO bus.
- **Multi-Touch Pinch/Zoom (`peripherals.pointer: tablet-pinch`):** VirtIO Tablet integration mapped to absolute desktop coordinates supporting native trackpad gesture events.
- **Dynamic Memory Ballooning:** Utilizes `virtio-balloon-pci` with `free-page-reporting=on`. When the guest operating system frees memory from cache or closed applications, host RAM is instantly reclaimed.
