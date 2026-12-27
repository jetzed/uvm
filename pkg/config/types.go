package config

// SchemaVersion defines the current vm.yaml declarative schema contract version.
const SchemaVersion = "3"

// VMConfig defines the identity and profile list of a virtual machine instance.
type VMConfig struct {
	Version  string          `yaml:"version"`
	Name     string          `yaml:"name"`
	Profiles []ProfileConfig `yaml:"profiles"`
}

// ProfileConfig defines a launchable VM profile. Profiles may inherit from another
// profile via Extends (CSS-style cascading: child overrides parent fields and args).
type ProfileConfig struct {
	Name     string            `yaml:"name"`
	Extends  string            `yaml:"extends,omitempty"`
	Default  bool              `yaml:"default,omitempty"`
	Arch     string            `yaml:"arch,omitempty"` // Target QEMU system arch (default: "x86_64")
	Runtime  *RuntimeConfig    `yaml:"runtime,omitempty"`
	Disks    []DiskConfig      `yaml:"disks,omitempty"`
	Firmware *FirmwareConfig   `yaml:"firmware,omitempty"`
	Env      map[string]string `yaml:"env,omitempty"`
	Args     []string          `yaml:"args,omitempty"`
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

// DiskConfig specifies an individual virtual hard drive for lazy provisioning via qemu-img.
type DiskConfig struct {
	Path   string `yaml:"path"`
	Size   string `yaml:"size,omitempty"`   // e.g. "40G"
	Format string `yaml:"format,omitempty"` // Optional; auto-detected from file extension when omitted
}

// FirmwareConfig defines UEFI firmware files (shared read-only code and per-profile writable vars).
type FirmwareConfig struct {
	Code string `yaml:"code,omitempty"` // Shared code pflash file (empty = runtime default)
	Vars string `yaml:"vars,omitempty"` // Template NVRAM vars filename copied into profiles/<profile>/vars.fd
}

// PathsConfig holds standard OS directory locations for machines, runtimes, and cache.
type PathsConfig struct {
	Machines string `yaml:"machines"`
	Runtimes string `yaml:"runtimes"`
	Cache    string `yaml:"cache"`
}
