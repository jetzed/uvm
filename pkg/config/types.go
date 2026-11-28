package config

// VMConfig defines the complete declarative configuration of a virtual machine instance.
type VMConfig struct {
	Version      string            `yaml:"version"`
	Name         string            `yaml:"name"`
	ProcessName  string            `yaml:"process_name"` // Optional OS process identifier (passed to -name ...,process=)
	OS           string            `yaml:"os"`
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
	ExtraArgs    []string          `yaml:"extra_args"`
}

// MachineConfig defines platform chipset, RTC, and ACPI/boot policies.
type MachineConfig struct {
	Arch         string `yaml:"arch"`          // Target QEMU system architecture (default: "x86_64")
	Chipset      string `yaml:"chipset"`       // Machine board chipset (default: "q35")
	RTCBase      string `yaml:"rtc_base"`      // "utc" | "localtime" (auto-derived from OS when empty)
	BootMenu     *bool  `yaml:"boot_menu"`     // Enable firmware boot selection menu (default: true)
	NoReboot     *bool  `yaml:"no_reboot"`     // Exit emulator instead of rebooting guest (default: true)
	DisableSleep *bool  `yaml:"disable_sleep"` // Disable ACPI S3/S4 sleep on q35 (default: true for q35)
}

// QMPConfig defines QEMU Monitor Protocol endpoint settings for stateless supervision.
type QMPConfig struct {
	Host   string `yaml:"host"`   // TCP host (default: "127.0.0.1")
	Port   int    `yaml:"port"`   // TCP port (0 = dynamically selected at launch)
	Socket string `yaml:"socket"` // Optional UNIX socket path (overrides host/port)
}

// RuntimeConfig specifies the emulator flavor, version, or binary path.
type RuntimeConfig struct {
	Flavor     string `yaml:"flavor"`     // e.g. "winq-emu", "qemu", "system"
	Version    string `yaml:"version"`    // e.g. "alpha10", "default"
	Executable string `yaml:"executable"` // Optional explicit executable override
}

// HardwareConfig defines CPU and RAM allocations.
type HardwareConfig struct {
	CPU    CPUConfig    `yaml:"cpu"`
	Memory MemoryConfig `yaml:"memory"`
}

// CPUConfig defines virtual CPU count, topology, and instruction features.
type CPUConfig struct {
	Cores   int    `yaml:"cores"`
	Sockets int    `yaml:"sockets"`
	Threads int    `yaml:"threads"`
	Model   string `yaml:"model"` // "host", "qemu64", etc.
}

// MemoryConfig defines guest RAM and dynamic ballooning options.
type MemoryConfig struct {
	Size               string `yaml:"size"` // e.g. "8G", "12G"
	Balloon            bool   `yaml:"balloon"`
	FreePageReporting  bool   `yaml:"free_page_reporting"`
}

// AccelConfig defines hypervisor acceleration profile and backend overrides.
type AccelConfig struct {
	Mode          string   `yaml:"mode"`           // "raw-native", "hyperv-safe", "hyperv-perf", "tcg"
	Backend       string   `yaml:"backend"`        // "auto" (host OS), "whpx", "kvm", "hvf", "tcg"
	KernelIRQChip string   `yaml:"kernel_irqchip"` // "", "on", "off", "split"
	CPUFlags      []string `yaml:"cpu_flags"`      // Optional explicit CPU feature flags override
}

// GraphicsConfig defines 2D/3D display adapters and GPU memory allocation.
type GraphicsConfig struct {
	Mode       string `yaml:"mode"`        // "venus-3d", "virgl-3d", "virtio-2d", "vga", "headless"
	HostMemory string `yaml:"host_memory"` // Memory blob allocation (e.g. "4G", "6G")
	Display    string `yaml:"display"`     // "sdl", "gtk", "vnc", "none"
	GL         *bool  `yaml:"gl"`          // OpenGL / Vulkan display backend flag (auto true for 3D modes)
}

// StorageConfig defines virtual disks and CD-ROM drives.
type StorageConfig struct {
	Disks []DiskConfig `yaml:"disks"`
	ISOs  []string     `yaml:"isos"`
}

// DiskConfig specifies an individual virtual hard drive.
type DiskConfig struct {
	Path      string `yaml:"path"`
	Size      string `yaml:"size"`      // e.g. "60G"
	Format    string `yaml:"format"`    // "raw", "qcow2", "vhdx", "vmdk"
	Interface string `yaml:"interface"` // "virtio" (default), "nvme", "scsi", "ide"
	Cache     string `yaml:"cache"`     // "writeback", "none", "writethrough", "unsafe"
	AIO       string `yaml:"aio"`       // "threads", "native"
	Discard   string `yaml:"discard"`   // "unmap" (default), "ignore", "none"
}

// FirmwareConfig defines firmware loading (UEFI pflash or legacy SeaBIOS).
type FirmwareConfig struct {
	Type string `yaml:"type"` // "uefi", "bios"
	Code string `yaml:"code"` // Shared code pflash file (empty = runtime default)
	Vars string `yaml:"vars"` // Per-machine persistent NVRAM variables file
}

// NetworkConfig defines guest networking, NAT, bridge, and port mappings.
type NetworkConfig struct {
	Mode         string       `yaml:"mode"`  // "nat-portfwd", "nat", "isolated", "tap", "hyperv-switch", "none"
	Model        string       `yaml:"model"` // NIC model (default: "virtio-net-pci", e.g. "e1000")
	Ports        []PortConfig `yaml:"ports"`
	TapInterface string       `yaml:"tap_interface"`
	HyperVSwitch string       `yaml:"hyperv_switch"`
}

// PortConfig defines host-to-guest port forwardings.
type PortConfig struct {
	Host     int    `yaml:"host"`
	Guest    int    `yaml:"guest"`
	Protocol string `yaml:"protocol"` // "tcp", "udp"
}

// PeripheralsConfig specifies audio, input devices, and shared folders.
type PeripheralsConfig struct {
	Audio        string             `yaml:"audio"`         // "virtio", "intel-hda", "ac97", "none"
	AudioBackend string             `yaml:"audio_backend"` // "sdl" (default), "pa", "pipewire", "coreaudio", "dsound"
	AudioRate    int                `yaml:"audio_rate"`    // Sample rate in Hz (default: 48000)
	EnableMic    bool               `yaml:"enable_mic"`
	Pointer      string             `yaml:"pointer"`  // "tablet-pinch", "tablet", "ps2", "none"
	Keyboard     string             `yaml:"keyboard"` // "virtio", "usb", "ps2", "none"
	SharedFolder SharedFolderConfig `yaml:"shared_folder"`
	Webcam       WebcamConfig       `yaml:"webcam"`
	RNG          bool               `yaml:"rng"`
	SerialLog    string             `yaml:"serial_log"` // Guest serial console log file: "serial0.log" (or "none")
}

// SharedFolderConfig defines VirtIO-9p host directory sharing.
type SharedFolderConfig struct {
	HostPath      string `yaml:"host_path"`
	Tag           string `yaml:"tag"`
	SecurityModel string `yaml:"security_model"` // "mapped-xattr" (default), "mapped-file", "none"
}

// WebcamConfig defines USB webcam host passthrough.
type WebcamConfig struct {
	Enabled bool   `yaml:"enabled"`
	USBID   string `yaml:"usb_id"` // "vendor:product" e.g. "046d:0825"
}

// LoggingConfig defines hypervisor and guest console logging policies.
type LoggingConfig struct {
	Enabled   bool   `yaml:"enabled"`    // Opt-in flag: default false (zero logs written unless enabled)
	QemuLog   string `yaml:"qemu_log"`   // File for hypervisor stdout/stderr (default: "qemu.log" when enabled)
	SerialLog string `yaml:"serial_log"` // File for guest serial console (default: "serial0.log" when enabled)
}

// GlobalConfig specifies system-wide user preferences stored in config.yaml.
type GlobalConfig struct {
	Version        string           `yaml:"version"`
	DefaultRuntime string           `yaml:"default_runtime"`
	LogLevel       string           `yaml:"log_level"`
	Paths          PathsConfig      `yaml:"paths"`
	Registries     RegistriesConfig `yaml:"registries"`
}

// PathsConfig holds standard directory overrides.
type PathsConfig struct {
	Machines string `yaml:"machines"`
	Runtimes string `yaml:"runtimes"`
	Cache    string `yaml:"cache"`
}

// RegistriesConfig defines remote endpoints for templates and runtimes.
type RegistriesConfig struct {
	Templates string `yaml:"templates"`
	Runtimes  string `yaml:"runtimes"`
}
