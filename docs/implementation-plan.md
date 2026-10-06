# UVM Go Implementation Blueprint & Checklist

## 1. Go Project Structure (Standard Layout)

```text
uvm/
├── cmd/
│   └── uvm/
│       └── main.go                 # Entry point: CLI command routing
│
├── pkg/
│   ├── config/
│   │   ├── types.go                # Data structs for vm.yaml & config.yaml
│   │   ├── loader.go               # Reading, resolving, and validating YAML
│   │   └── validator.go            # Semantics validation (RAM limits, disk format)
│   │
│   ├── compiler/
│   │   ├── compiler.go             # Master Flag Compiler (vm.yaml -> []string)
│   │   ├── accel.go                # Accel flags (WHPX / KVM / TCG)
│   │   ├── display.go              # Graphics & Display flags (Venus 3D / SDL)
│   │   ├── audio.go                # Audio devices & frequencies
│   │   ├── storage.go              # Disks, formats, UEFI pflash
│   │   ├── network.go              # NAT, hostfwd string builder, bridge
│   │   └── peripherals.go          # Ballooning, tablet, keyboard, 9p share
│   │
│   ├── supervisor/
│   │   ├── launcher.go             # Process execution (Sync CLI vs Detached w.exe)
│   │   ├── qmp.go                  # QEMU Monitor Protocol (query-status, system_powerdown)
│   │   └── banner.go               # Hardware summary terminal banner
│   │
│   ├── runtime/
│   │   ├── resolver.go             # Finding runtime binary & shared firmware
│   │   ├── downloader.go           # HTTP streaming download with progress bar
│   │   └── unpacker.go             # Zip extractor & SHA-256 verifier
│   │
│   ├── template/
│   │   ├── embedded.go             # go:embed sample-minimal.yaml
│   │   ├── catalog.go              # Remote catalog client (HTTP GET index.json)
│   │   └── scaffolder.go           # Interpolating & writing new vm.yaml
│   │
│   └── doctor/
│       ├── doctor_windows.go       # Check WHPX feature, Hyper-V status
│       └── doctor_linux.go         # Check /dev/kvm permissions
│
├── embedded/
│   └── sample-minimal.yaml         # Embedded offline sample template
│
├── docs/                           # Complete architectural and spec documentation
├── go.mod
├── go.sum
└── README.md
```

---

## 2. Implementation Steps

### Phase 1: Core Compiler & Spec

- [ ] Initialize `go.mod` (`module github.com/omarchy/uvm` or `module uvm`).
- [ ] Implement `pkg/config/types.go` mapping `vm.yaml` schema.
- [ ] Implement `pkg/compiler/` converting `vm.yaml` to verified QEMU arguments.
- [ ] Add unit tests verifying exact argument parity with `qemu-flag-compiler-spec.md`.

### Phase 2: Supervisor & QMP

- [ ] Implement `pkg/supervisor/qmp.go` for socket communication (`query-status`, `system_powerdown`).
- [ ] Implement `pkg/runtime/resolver.go` targeting `%LOCALAPPDATA%\uvm\runtimes\`.
- [ ] Implement `pkg/supervisor/launcher.go` for interactive and windowless (`w.exe`) execution.

### Phase 3: Process Execution & CLI

- [ ] Implement `cmd/uvm/main.go` with `start`, `stop`, `status`, `logs`, `init`, `doctor` commands.
- [ ] Add `uvm setup` to register user bin and PATH.

### Phase 4: Template Catalog

- [ ] Embed `embedded/sample-minimal.yaml`.
- [ ] Implement `uvm template list` and `uvm init <name> --template <template>`.
