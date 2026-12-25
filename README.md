# apksim-gui

**apksim-gui** is a native macOS desktop app for launching and debugging **Android APKs on Apple Silicon** with [apksim](https://github.com/aglose/apksim). It combines an interactive IOSurface live display, native Android device skins, parallel instances, ADB and logcat, and a read-only SQLite inspector in one developer workbench.

Built in Go with NSGo and vendored workspaceui components. The live display presents the simulator's IOSurface directly through a native macOS layer; it does not poll or encode screen images.

Supports **English** and **Simplified Chinese** (`zh-CN` default, persisted across restarts; switchable anytime in **Settings → Language**).

## Features

- **App Library**: Browse discovered APKs with extracted metadata and icons, launch or spin up parallel instances with quick slot prefix selection, manage per-app data slots, and delete saved per-APK configurations from the inspector or context menu.
- **Instance Workbench**: Resizable master-detail view (`240pt–480pt`, persisted) for running and historical instances with:
  - Segmented status filter (**All** / **Running** / **History**) with running instances pinned on top and stopped history persisted below.
  - Persistent per-instance notes keyed by `<package/APK>:<slot>`, editable via context menu, Settings, or double-clicking the instance header / note row.
  - Optional batched CPU/RSS monitoring (`ps -o pid=,pcpu=,rss= -p <pids>`, default off) that polls **only** when enabled and viewing **Instances → Overview**.
  - **Live display** (default): directly interact with the Android screen using mouse, drag, scroll and keyboard. A collapsible sidebar provides navigation, rotation, screenshots, native device skin selection, resolution changes, and runtime telemetry. Native IOSurface display is specific to apksim on Apple Silicon.
  - Startup progress is scoped to each launch, including warm handoffs. Ready instances automatically hide the prompt; failures can be dismissed and reviewed in the most recent 30 launch records.
  - Logcat & process/control-port log viewer defaulting to selectable plain-text mode with an optional columns view, source/level/text filtering, and full-buffer copy (up to 1,500 entries in memory).
  - Unified control tab combining the TCP control-port command console (`ping`, `nodes`, `ui tree`, `activity`, `gaps`, `/tmp` screenshot preview, safe `quit`) and the ADB control panel scoped to the selected instance (navigation keys, text input, deep links, file push to `/sdcard/`, force-stop, clear data, and argument-array shell runner).
  - Overview tab with KPI summary cards, runtime/debug-port metadata, and a direct jump to the database belonging to the selected instance's verified data slot.
- **Streaming Server**: Configure, persist, start/stop, and open `apksim serve` (`--port`, `--codec`, `--bitrate`, `--quality`, `--allow-logcat`).
- **Data Slots & SQLite Inspector**:
  - Browse isolated data slots, inspect lock/usage state, reveal in Finder, copy path, and safely delete unused slots.
  - Master-detail grouped SQLite browser (grouped by slot & package with live `PID` / `Idle` badges and search filter) inspecting databases strictly read-only via `/usr/bin/sqlite3 -readonly -json` (including extensionless Room DBs and `.workdb`).
  - The instance **Database** tab reuses the same inspector but binds to the selected process's verified data-slot lock. Database, table, and result scroll positions survive polling and repeating the same SQL.
  - Resizable query-result columns, precise SQLite integer values, original column order and duplicate labels, and a cell/row inspector with JSON formatting and one-click copy. Queries are cancellable on selection changes and bounded to 500 rows and 4 MiB.
- **Launch Configuration & Preflight**: Master-detail layout triggered by **Import APK**, drag-and-drop (`.apk`, `.apks`, `.xapk`, or splits directories), or app card actions. Left column selects target apps/presets and slot prefixes; right column contains identity badges, action bar, general and advanced settings, data/sdcard/settings/broadcast injection, and `apksim compat --json` static preflight reports. The optional droidsim engine can be selected when Google's Android CLI and its runtime pack are installed; unsupported launch flags are rejected explicitly.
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
  - `apksim` (real launch and live-display tests on `0.105.0`, expected at `/opt/homebrew/bin/apksim`)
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

Build the Apple Silicon macOS application:

```bash
go tool nsgo build -target macos_arm64
```

The native IOSurface bridge is bundled with the project and targets macOS 13.0. Rebuild it from source on macOS with `sh internal/surfaceview/native/build.sh`; this also refreshes the source and binary checksum manifest. [GitHub Releases](https://github.com/Dwsy/apksim-gui/releases) are cross-compiled on a Linux runner with the Go macOS ARM64 target, using the checksum-pinned, Mac-built Objective-C bridge. The CI release uses open-source rcodesign for ad hoc bundle signing; no Apple SDK is redistributed and the release is not notarized.

To run integration tests against a locally installed apksim and its matching official example APK in isolated data slots:

```bash
APKSIM_E2E=1 go tool nsgo test ./...
```

Use `APKSIM_E2E_APK` to supply a different local test APK.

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
├── views_pipeline.go       # Scoped, dismissible startup prompts and launch history
├── launch_status.go        # Launch identity and startup state tracking
├── views_live.go           # Live Android display, native skins and quick actions
├── views_logcat.go         # Logcat stream and TCP control-port UI helpers
├── views_mirror.go         # apksim serve management and ADB control tab UI
├── views_slots.go          # Data slot browser, master-detail DB browser, resizable table & inspector
├── views_settings.go       # Appearance, language switcher, perf toggle, notes, host env checks
├── app_test.go             # NSGo UI navigation and compact window tests
├── internal/apksim/        # Backend wrappers (discovery, metrics, launch, compat, adb, serve, slots, dbinspect, logparse, apps, drop, presets)
├── internal/surfaceview/   # Native IOSurface presentation and input bridge
├── third_party/workspaceui/ # Vendored frostui workspaceui components
└── assets/                 # Application icons
```

## Related Projects

- [`apksim`](https://github.com/aglose/apksim) — Android APK simulator and runtime CLI powering this GUI.
- [`nsgo`](https://github.com/nsgo-dev/nsgo) — Native macOS desktop UI framework used to build `apksim-gui`.

## License

No top-level project license is currently specified. The vendored native apksim surface client retains its upstream license and notice in `internal/surfaceview/licenses/`.
