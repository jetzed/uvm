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
│   │   └── resolver.go             # Finding runtime binary, firmware, free QMP ports
│   │
│   ├── template/
│   │   └── generator.go            # Dynamic Host x Guest config synthesizer
│   │
│   ├── doctor/
│   │   └── doctor.go               # Host hypervisor checks (WHPX / KVM / HVF)
│   │
│   └── version/
│       └── version.go              # SemVer version & ldflags metadata
│
├── docs/                           # Complete architectural, spec, and example docs (examples/)
├── CHANGELOG.md
├── go.mod
├── go.sum
└── README.md
```

---

## 2. Implementation Steps

### Phase 1: Core Compiler & Spec

- [x] Initialize `go.mod` (`module uvm`).
- [x] Implement `pkg/config/` mapping `vm.yaml` schema with RFC 1123 validation.
- [x] Implement `pkg/compiler/` with config-driven flags and cross-platform acceleration.
- [x] Add unit tests verifying exact argument parity with `qemu-flag-compiler-spec.md`.

### Phase 2: Supervisor & QMP

- [x] Implement `pkg/supervisor/qmp.go` for TCP and Unix socket communication (`query-status`, `system_powerdown`).
- [x] Implement `pkg/runtime/resolver.go` targeting isolated user runtimes and allocating free QMP ports (`44000-44799`).
- [x] Implement `pkg/supervisor/launcher.go` for interactive CLI and detached windowless (`w.exe`) execution with opt-in logging.

### Phase 3: Process Execution & CLI

- [x] Implement `cmd/uvm/main.go` with `start`, `stop`, `status`, `logs`, `create`, `list`, `doctor`, and `version`.
- [x] Implement cross-platform `uvm setup` to install UVM into user bin directories.

### Phase 4: Template, Provisioning & Future Extensions

- [x] Implement the Host × Guest profile synthesizer (`pkg/template/generator.go`) covering `linux` and `windows` (`2` vCPU / `4G` RAM sweet spots) across Windows, Linux, and macOS (`amd64`/`arm64`), alongside validated minimal docs examples (`docs/examples/`).
- [x] Add interactive setup wizard on `uvm create` (and minimal `--os`/`-f` flags), NVMe & multi-ISO compiler support, and safe lazy disk/NVRAM provisioning on first `uvm start` (`pkg/supervisor/provision.go`).
- [ ] Add remote template catalog downloader (`uvm template list`) and portable runtime installer (`uvm runtime install`).
