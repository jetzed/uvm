package config

// SchemaVersion defines the current vm.yaml declarative schema contract version.
const SchemaVersion = "2"

// VMConfig defines the complete declarative configuration of a virtual machine instance.
type VMConfig struct {
	Version      string            `yaml:"version"`
	Name         string            `yaml:"name"`
	ProcessName  string            `yaml:"process_name,omitempty"` // Optional OS process identifier (passed to -name ...,process=)
	OS           string            `yaml:"os,omitempty"`           // Informational label only; never drives engine defaults
	Machine      MachineConfig     `yaml:"machine"`
	Runtime      RuntimeConfig     `yaml:"runtime"`
	Hardware     HardwareConfig    `yaml:"hardware"`
	Acceleration AccelConfig       `yaml:"acceleration"`
	Graphics     GraphicsConfig    `yaml:"graphics"`
	Storage      StorageConfig     `yaml:"storage"`
	Firmware     FirmwareConfig    `yaml:"firmware"`
	Network      NetworkConfig     `yaml:"network"`
	Peripherals  PeripheralsConfig `yaml:"peripherals"`
	QMP          QMPConfig         `yaml:"qmp"`
	Logging      LoggingConfig     `yaml:"logging"`
	ExtraArgs    []string          `yaml:"extra_args,omitempty"`
}

// MachineConfig defines platform chipset, RTC, and ACPI/boot policies.
type MachineConfig struct {
	Arch         string `yaml:"arch,omitempty"`          // Target QEMU system architecture (default: "x86_64")
	Chipset      string `yaml:"chipset,omitempty"`       // Machine board chipset (default: "q35", "virt" on aarch64)
	RTCBase      string `yaml:"rtc_base,omitempty"`      // "utc" (default) | "localtime"
	BootMenu     *bool  `yaml:"boot_menu,omitempty"`     // Enable firmware boot selection menu (default: true)
	NoReboot     *bool  `yaml:"no_reboot,omitempty"`     // Exit emulator instead of rebooting guest (default: true)
	DisableSleep *bool  `yaml:"disable_sleep,omitempty"` // Disable ACPI S3/S4 sleep on q35 (default: true for q35)
}

// QMPConfig defines QEMU Monitor Protocol endpoint settings for stateless supervision.
type QMPConfig struct {
	Host   string `yaml:"host,omitempty"`   // TCP host (default: "127.0.0.1")
	Port   int    `yaml:"port,omitempty"`   // TCP port (0 = dynamically selected at launch)
	Socket string `yaml:"socket,omitempty"` // Optional UNIX socket path (overrides host/port)
}

// RuntimeConfig specifies the emulator repository reference, release tag, asset selector, or explicit binary override.
type RuntimeConfig struct {
	Flavor     string `yaml:"flavor,omitempty"`     // Explicit GitHub repo reference "owner/repo"
	Version    string `yaml:"version,omitempty"`    // Release tag (or "latest")
	Asset      string `yaml:"asset,omitempty"`      // Optional exact asset filename or glob (e.g. "winq-emu-*-portable.zip")
	Executable string `yaml:"executable,omitempty"` // Optional explicit executable override
}

// UserConfig holds optional, user-created preferences loaded lazily from config.yaml.
// UVM never creates this file automatically.
type UserConfig struct {
	DefaultRuntime RuntimeConfig `yaml:"default_runtime,omitempty"`
	RuntimeSources []string      `yaml:"runtime_sources,omitempty"` // Extra "owner/repo" entries for `uvm runtime update`
	CatalogURLs    *[]string     `yaml:"catalog_urls,omitempty"`    // Optional HTTPS catalog URLs; explicit [] disables the default catalog
}

// HardwareConfig defines CPU and RAM allocations.
type HardwareConfig struct {
	CPU    CPUConfig    `yaml:"cpu"`
	Memory MemoryConfig `yaml:"memory"`
}

// CPUConfig defines virtual CPU count, topology, and instruction features.
type CPUConfig struct {
	Cores   int    `yaml:"cores"`
	Sockets int    `yaml:"sockets,omitempty"`
	Threads int    `yaml:"threads,omitempty"`
	Model   string `yaml:"model,omitempty"` // "host", "qemu64", etc.
}

// MemoryConfig defines guest RAM and dynamic ballooning options.
type MemoryConfig struct {
	Size              string `yaml:"size"` // e.g. "4G", "8G"
	Balloon           bool   `yaml:"balloon"`
	FreePageReporting bool   `yaml:"free_page_reporting"`
}

// AccelConfig defines hypervisor acceleration profile and backend overrides.
type AccelConfig struct {
	Mode          string   `yaml:"mode"`                     // "raw-native", "hyperv-safe", "hyperv-perf", "tcg"
	Backend       string   `yaml:"backend,omitempty"`        // "auto" (host OS), "whpx", "kvm", "hvf", "tcg"
	KernelIRQChip string   `yaml:"kernel_irqchip,omitempty"` // "", "on", "off", "split"
	CPUFlags      []string `yaml:"cpu_flags,omitempty"`      // Optional explicit CPU feature flags override
}

// GraphicsConfig defines 2D/3D display adapters and GPU memory allocation.
type GraphicsConfig struct {
	Mode          string `yaml:"mode"`                     // "venus-3d", "virgl-3d", "virtio-2d", "vga", "headless"
	HostMemory    string `yaml:"host_memory,omitempty"`    // Memory blob allocation (e.g. "4G", "6G")
	Display       string `yaml:"display,omitempty"`        // "sdl", "gtk", "cocoa", "vnc", "none"
	GL            *bool  `yaml:"gl,omitempty"`             // OpenGL / Vulkan display backend flag (auto true for 3D modes)
	GPUPreference string `yaml:"gpu_preference,omitempty"` // "system" (default), "auto" (AC/battery), "high-performance", "power-saving"
}

// StorageConfig defines virtual disks and CD-ROM drives.
type StorageConfig struct {
	Disks []DiskConfig `yaml:"disks"`
	ISOs  []string     `yaml:"isos"`
}

// DiskConfig specifies an individual virtual hard drive.
type DiskConfig struct {
	Path      string `yaml:"path"`
	Size      string `yaml:"size,omitempty"`      // e.g. "40G"
	Format    string `yaml:"format,omitempty"`    // "raw", "qcow2", "vhdx", "vpc", "vmdk"
	Interface string `yaml:"interface,omitempty"` // "virtio" (default), "nvme", "scsi", "ide", "sd"
	Cache     string `yaml:"cache,omitempty"`     // "writeback", "none", "writethrough", "unsafe"
	AIO       string `yaml:"aio,omitempty"`       // "threads", "native"
	Discard   string `yaml:"discard,omitempty"`   // "unmap" (default), "ignore", "none"
}

// FirmwareConfig defines firmware loading (UEFI pflash or legacy SeaBIOS).
type FirmwareConfig struct {
	Type string `yaml:"type"`           // "uefi", "bios"
	Code string `yaml:"code,omitempty"` // Shared code pflash file (empty = runtime default)
	Vars string `yaml:"vars,omitempty"` // Per-machine persistent NVRAM variables file
}

// NetworkConfig defines guest networking, NAT, bridge, and port mappings.
type NetworkConfig struct {
	Mode         string       `yaml:"mode"`            // "nat-portfwd", "nat", "isolated", "tap", "hyperv-switch", "none"
	Model        string       `yaml:"model,omitempty"` // NIC model (default: "virtio-net-pci", e.g. "e1000e")
	Ports        []PortConfig `yaml:"ports,omitempty"`
	TapInterface string       `yaml:"tap_interface,omitempty"`
	HyperVSwitch string       `yaml:"hyperv_switch,omitempty"`
}

// PortConfig defines host-to-guest port forwardings.
type PortConfig struct {
	Host     int    `yaml:"host"`
	Guest    int    `yaml:"guest"`
	Protocol string `yaml:"protocol,omitempty"` // "tcp" (default), "udp"
}

// PeripheralsConfig specifies audio, input devices, and shared folders.
type PeripheralsConfig struct {
	Audio        string             `yaml:"audio,omitempty"`         // "virtio", "intel-hda", "ac97", "none"
	AudioBackend string             `yaml:"audio_backend,omitempty"` // "sdl" (default), "pa", "pipewire", "coreaudio", "dsound"
	AudioRate    int                `yaml:"audio_rate,omitempty"`    // Sample rate in Hz (default: 48000)
	EnableMic    bool               `yaml:"enable_mic,omitempty"`
	Pointer      string             `yaml:"pointer,omitempty"`  // "tablet-pinch", "tablet", "ps2", "none"
	Keyboard     string             `yaml:"keyboard,omitempty"` // "virtio", "usb", "ps2", "none"
	SharedFolder SharedFolderConfig `yaml:"shared_folder,omitempty"`
	Webcam       WebcamConfig       `yaml:"webcam,omitempty"`
	RNG          bool               `yaml:"rng"`
}

// SharedFolderConfig defines VirtIO-9p host directory sharing.
type SharedFolderConfig struct {
	HostPath      string `yaml:"host_path,omitempty"`
	Tag           string `yaml:"tag,omitempty"`
	SecurityModel string `yaml:"security_model,omitempty"` // "mapped-xattr" (default), "mapped-file", "none"
}

// WebcamConfig defines USB webcam host passthrough.
type WebcamConfig struct {
	Enabled bool   `yaml:"enabled,omitempty"`
	USBID   string `yaml:"usb_id,omitempty"` // "vendor:product" e.g. "046d:0825"
}

// LoggingConfig defines hypervisor and guest console logging policies.
type LoggingConfig struct {
	Enabled   bool   `yaml:"enabled"`              // Opt-in flag: default false (zero logs written unless enabled)
	QemuLog   string `yaml:"qemu_log,omitempty"`   // File for hypervisor stdout/stderr (default: "qemu.log" when enabled)
	SerialLog string `yaml:"serial_log,omitempty"` // File for guest serial console (default: "serial0.log" when enabled)
}

// PathsConfig holds standard OS directory locations for machines, runtimes, and cache.
type PathsConfig struct {
	Machines string `yaml:"machines"`
	Runtimes string `yaml:"runtimes"`
	Cache    string `yaml:"cache"`
}
