# apksim-gui

A native macOS desktop GUI for `apksim` built with **NSGo `v0.7.0`** and a vendored **`workspaceui`** (`third_party/workspaceui/`). It serves as a process-orchestration and debugging frontend over `apksim`, `adb`, and `/usr/bin/sqlite3`.

Supports **English** and **Simplified Chinese** (`zh-CN` default, persisted across restarts; switchable anytime in **Settings → Language**).

## Features

- **App Library**: Browse discovered APKs with extracted metadata and icons, launch or spin up parallel instances with quick slot prefix selection, manage per-app data slots, and delete saved per-APK configurations from the inspector or context menu.
- **Instance Workbench**: Resizable master-detail view (`240pt–480pt`, persisted) for running and historical instances with:
  - Segmented status filter (**All** / **Running** / **History**) with running instances pinned on top and stopped history persisted below.
  - Persistent per-instance notes keyed by `<package/APK>:<slot>`, editable via context menu, Settings, or double-clicking the instance header / note row.
  - Optional batched CPU/RSS monitoring (`ps -o pid=,pcpu=,rss= -p <pids>`, default off) that polls **only** when enabled and viewing **Instances → Overview**.
  - Live 5-step startup pipeline strip while an instance is starting, waiting for its first frame, or failing.
  - Logcat & process/control-port log viewer defaulting to selectable plain-text mode with an optional columns view, source/level/text filtering, and full-buffer copy (up to 1,500 entries in memory).
  - Unified control tab combining the TCP control-port command console (`ping`, `nodes`, `ui tree`, `activity`, `gaps`, `/tmp` screenshot preview, safe `quit`) and the ADB control panel scoped to the selected instance (navigation keys, text input, deep links, file push to `/sdcard/`, force-stop, clear data, and argument-array shell runner).
  - Overview tab (default) with KPI summary cards, two-column runtime/debug-port metadata, and quick actions (including direct database jump that resolves missing instance package metadata and clears stale search filters).
- **Streaming Server**: Configure, persist, start/stop, and open `apksim serve` (`--port`, `--codec`, `--bitrate`, `--quality`, `--allow-logcat`).
- **Data Slots & SQLite Inspector**:
  - Browse isolated data slots, inspect lock/usage state, reveal in Finder, copy path, and safely delete unused slots.
  - Master-detail grouped SQLite browser (grouped by slot & package with live `PID` / `Idle` badges and search filter) inspecting databases strictly read-only via `/usr/bin/sqlite3 -readonly -json` (including extensionless Room DBs and `.workdb`).
  - Resizable query-result columns (`72pt–720pt`) and a right-side cell/row inspector with automatic JSON pretty-printing (including `>>>`-prefixed JSON log payloads) and one-click copy.
- **Launch Configuration & Preflight**: Master-detail layout triggered by **Import APK**, drag-and-drop (`.apk`, `.apks`, `.xapk`, or splits directories), or app card actions. Left column selects target apps/presets and slot prefixes; right column shows identity badges, action bar, startup pipeline, and tabs for general settings, advanced/diagnostics options, data/sdcard/settings/broadcast injection, and `apksim compat --json` static preflight reports.
- **Settings**: Theme selection (`system` / `light` / `dark`), interface language switcher (**English** / **Simplified Chinese**), performance monitoring toggle, instance notes manager, and host environment checks.

## Keyboard Shortcuts (macOS)

- `Cmd+1`: Apps
- `Cmd+2`: Instances
- `Cmd+3`: Streaming Server
- `Cmd+4`: Data Slots
- `Cmd+5` / `Cmd+,`: Settings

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

Start in dev mode (with hot reload, using port `38090` instead of default `8080`):

```bash
go tool nsgo dev -port 38090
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
├── app.go                  # App shell, sidebar navigation, shortcuts, dialogs, drag-and-drop
├── state.go                # Reactive state signals, persistence, process/serve/DB/logcat actions
├── i18n.go                 # Locale normalization, detection, reactive tr/trf/t/tf helpers
├── i18n_catalog.go         # Structured zh-CN/en catalog for shell, navigation, and settings
├── i18n_phrases.go         # 510-entry zh-CN -> en phrase dictionary for views and notices
├── i18n_test.go            # Catalog parity, format-verb parity, and fallback tests
├── views_apps.go           # App library cards and right-hand inspector
├── views_instances.go      # Resizable running/history instances master-detail workbench
├── views_launch.go         # Master-detail launch configuration and preflight report tabs
├── views_pipeline.go       # 5-step startup pipeline indicator
├── views_logcat.go         # Logcat stream and TCP control-port UI helpers
├── views_mirror.go         # apksim serve management and ADB control tab UI
├── views_slots.go          # Data slot browser, master-detail DB browser, resizable table & inspector
├── views_settings.go       # Appearance, language switcher, perf toggle, notes, host env checks
├── app_test.go             # NSGo UI navigation and compact window tests
├── internal/apksim/        # Backend wrappers (discovery, metrics, launch, compat, adb, serve, slots, dbinspect, logparse, apps, drop, presets)
├── third_party/workspaceui/ # Vendored frostui workspaceui components
└── assets/                 # Application icons
```

## Related Projects

- [`apksim`](https://github.com/aglose/apksim) — Android APK simulator and runtime CLI powering this GUI.
- [`nsgo`](https://github.com/nsgo-dev/nsgo) — Native macOS desktop UI framework used to build `apksim-gui`.

## License

No license file is currently specified.
