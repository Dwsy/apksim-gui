# apksim-gui

A native macOS desktop GUI for `apksim` built with **NSGo `v0.7.0`** and a vendored **`workspaceui`** (`third_party/workspaceui/`). It serves as a process-orchestration and debugging frontend over `apksim`, `adb`, and `/usr/bin/sqlite3`.

> **Note:** The desktop interface labels are currently in Chinese.

## Features

- **App Library (`应用`)**: Browse discovered APKs with extracted metadata and icons, launch or spin up parallel instances, manage per-app data slots, and delete saved per-APK configurations from the inspector or context menu.
- **Instance Workbench (`实例`)**: Master-detail view for running instances with:
  - Live 5-step startup pipeline strip while an instance is starting, waiting for its first frame, or failing.
  - Logcat & process/control-port log viewer defaulting to selectable plain-text mode with an optional columns view (`纯文本` / `分列`), source/level/text filtering, and full-buffer copy (up to 1,500 entries in memory).
  - Unified control tab (`控制`) combining the TCP control-port command console (`ping`, `nodes`, `ui tree`, `activity`, `gaps`, `/tmp` screenshot preview, safe `quit`) and the ADB control panel scoped to the selected instance (navigation keys, text input, deep links, file push to `/sdcard/`, force-stop, clear data, and argument-array shell runner).
  - Overview tab (`概览`) with a compact KPI summary strip, two-column key-value cards for runtime info and debug ports, and quick actions.
- **Streaming Server (`流媒体服务`)**: Configure, persist, start/stop, and open `apksim serve` (`--port`, `--codec`, `--bitrate`, `--quality`, `--allow-logcat`).
- **Data Slots & SQLite Inspector (`数据槽`)**:
  - Browse isolated data slots, inspect lock/usage state, reveal in Finder, copy path, and safely delete unused slots.
  - Inspect SQLite databases (including extensionless Room DBs and `.workdb`) strictly read-only via `/usr/bin/sqlite3 -readonly -json`.
- **Launch Configuration & Preflight Sheet (`启动配置与预检`)**: Triggered by `导入 APK`, drag-and-drop (`.apk`, `.apks`, `.xapk`, or splits directories), or app card configuration/preflight actions. Includes tabs for general settings, advanced/diagnostics options, data/sdcard/settings/broadcast injection, and `apksim compat --json` static preflight reports.
- **Settings (`设置`)**: Theme selection (`system` / `light` / `dark`) and host environment checks.

## Prerequisites

- **OS**: macOS (`darwin/arm64`)
- **Go**: `1.27.5` (with NSGo `v0.7.0` configured as a `go.mod` tool)
- **Host CLI tools**:
  - `apksim` (tested with `0.104.0`, expected at `/opt/homebrew/bin/apksim`)
  - `adb`
  - `/usr/bin/sqlite3` (read-only database inspection)
  - `aapt2` or `aapt` (APK metadata extraction)

## Development & Verification

Run the test suite, WebAssembly build, and native macOS build:

```bash
go tool nsgo test ./... && GOOS=js GOARCH=wasm go build ./... && go build ./...
```

Run a single backend test:

```bash
go test -v ./internal/apksim -run TestDatabaseInspectorReadOnly
```

Start in dev mode (with hot reload):

```bash
go tool nsgo dev
```

Build configured targets via NSGo (`nsgo.yaml`):

```bash
go tool nsgo build
```

## Safety Guardrails

- **Always injects `TMPDIR=/tmp`** for all `apksim` invocations.
- **Safe instance shutdown**: Stops instances only via `adb -s <serial> emu kill` or control-port `quit`; never runs bare `pkill java`.
- **No shell interpolation**: Executes external tools with `exec.Command` and explicit argument arrays.
- **Default window mode**: Uses `--window canvas` (running simulators wait in the macOS menu bar stack icon).
- **Read-only database inspection**: Queries SQLite exclusively via `/usr/bin/sqlite3 -readonly -json`, skipping `-wal`, `-shm`, and `-journal` sidecar files.
- **Confirmation dialogs**: Required for irreversible actions (`--fresh`, stop instance, delete data slot, delete saved configuration, `pm clear`).

## Project Structure

```text
.
├── app.go                 # App shell, sidebar navigation, drag-and-drop handler
├── state.go               # Reactive state signals, process/serve/DB/logcat actions
├── views_apps.go          # App library cards and right-hand inspector
├── views_instances.go     # Running instances master-detail workbench
├── views_launch.go        # Launch configuration sheet and preflight report tabs
├── views_pipeline.go      # 5-step startup pipeline indicator
├── views_logcat.go        # Logcat stream and TCP control-port UI helpers
├── views_mirror.go        # apksim serve management and ADB control tab UI
├── views_slots.go         # Data slot browser and read-only SQLite inspector
├── views_settings.go      # Appearance and host environment checks
├── app_test.go            # NSGo UI navigation and compact window tests
├── internal/apksim/       # Backend wrappers (discovery, launch, compat, adb, serve, slots, dbinspect, logparse, apps, drop, presets)
├── third_party/workspaceui/ # Vendored frostui workspaceui components
└── assets/                # Application icons
```

## License

No license file is currently specified.
