# AGENTS.md — `apksim-gui`

Native macOS desktop GUI for `apksim` (`0.104.0`), built with **NSGo `v0.7.0`** and vendored **`workspaceui`** (`third_party/workspaceui/`). Acts as a process-orchestration and debugging frontend over `apksim`, `adb`, `scrcpy`, and `/usr/bin/sqlite3`.

## 1. Quick Commands

```bash
# Run tests + WASM build + native macOS build (required verification)
go tool nsgo test ./... && GOOS=js GOARCH=wasm go build ./... && go build ./...

# Run a single Go test
go test -v ./internal/apksim -run TestDatabaseInspectorReadOnly
```

- Toolchain: Go `1.27.5` (`darwin/arm64`), NSGo `v0.7.0`.
- Host tools expected: `apksim` (`/opt/homebrew/bin/apksim`), `adb`, `scrcpy` (real Android devices / AVDs), `/usr/bin/sqlite3` (read-only DB inspection), `aapt2`/`aapt` (APK metadata extraction).

## 2. Hard Constraints & Guardrails

- **Never modify** `/opt/homebrew/Caskroom/apksim/...` or `~/.agents/skills/apksim/`.
- **Always inject `TMPDIR=/tmp`** for all `apksim` invocations.
- **Instance shutdown safety**: Stop instances **only** via `adb -s <serial> emu kill` or control port `quit`. **Never** run bare `pkill java`.
- **Command execution**: Always use `exec.Command` with explicit argument arrays; never interpolate shell strings.
- **Default window mode**: `--window canvas` (`DefaultLaunchOptions().WindowMode == "canvas"`).
  - Running simulators wait in the macOS menu bar stack icon (**Show** to open, **Hide** `⌘W` to put back).
- **No hardcoded app presets**: Do not re-introduce the removed `1000 / 2000` dual-cabinet preset.
- **No 1fps PNG `shot` polling preview**: Replaced by `apksim serve` native streaming server + `scrcpy` for real devices/AVDs.
- **Logcat default mode**: Default to **plain-text highlight mode** (`logViewMode: "text"`), with optional toggle to columns mode (`"cols"`). Support `logcat -v time` (including tags containing `::` such as `TheRouter::RouteMap`), `threadtime`, and `brief`.
- **Database Inspector safety**: Always query SQLite databases via `/usr/bin/sqlite3 -readonly -json` (skip `-wal`, `-shm`, `-journal` sidecar files). Never execute write SQL against app data slots from the inspector.
- **Confirmation dialogs required** for irreversible actions: `--fresh`, stop instance, delete slot, delete preset, `pm clear`.

## 3. UI & NSGo Conventions

- **Language & theming**: Chinese UI labels; always use theme-aware colors (`ui.ColorsOf(cx)`, `workspaceui.ColorsOf(cx)`) and spacing tokens (`workspaceui.SpaceXS..SpaceXL`).
- **Native components**: Prefer `ui.Tabs`, `ui.FormSection`, `ui.FormRow`, `ui.ListRow`, `ui.Switch`, `ui.Select` (keep `MinWidth >= 200pt` for dropdowns), and `workspaceui.Inspector`.
- **Accessibility**: Always provide `Label` on icon-only buttons.
- **Reference style**: Native macOS developer tool aesthetic (inspired by `~/Dev/AI/device-hub-pro`, OrbStack, Xcode Devices).

## 4. File Map

### Root UI Package
- `app.go` — App shell, sidebar navigation, window-level APK/splits drag-and-drop handler.
- `state.go` — Centralized reactive signals (`core.Signal`), refresh loop, database inspector actions, log view mode (`"text"` default).
- `views_apps.go` — App library cards, right-hand `workspaceui.Inspector` (`详情与多开`), dynamic `启动` / `新开实例` button, per-app instances & slots.
- `views_instances.go` — Running instances list & inspector, quick jump to mirror/log/stop.
- `views_mirror.go` — `apksim serve` streaming server control and ADB control panel tab helper (`renderAdbControlTab`, rendered under `实例 → 控制`).
- `views_launch.go` / `views_pipeline.go` — APK drop/path bar, pipeline status pills (also shown on `实例` while starting or failed), launch config tabs (`常规参数` / `高级与诊断` / `预置注入` / `预检报告`).
- `views_slots.go` — Native `ui.Tabs`: `数据槽` (read-only slot browser, lock status, safe delete) & `数据库检查` (read-only SQLite inspector).
- `views_logcat.go` — Logcat & control-port panel helpers (`renderStructuredLogs`, `renderControlPanel`) embedded in `实例` detail view, default plain-text selectable mode with optional `纯文本` / `分列` switch.
- `views_settings.go` — Theme selection & host environment checks.
- `app_test.go` — UI navigation, banners, and compact window rendering tests.

### Backend Package (`internal/apksim/`)
- `discovery.go`, `compat.go`, `launch.go`, `control.go` — `apksim` discovery, `compat --json` preflight, launch arg building (`--window canvas`), control port client.
- `serve.go`, `serve_test.go` — `apksim serve` process manager, browser launcher, `scrcpy` launcher.
- `adb.go`, `adb_test.go` — `adb devices -l`, key events, text input, deep links, push, force-stop, clear data, shell runner.
- `slots.go`, `lock_unix.go`, `lock_other.go` — Data slot scanning, `.lock` detection, safe deletion.
- `dbinspect.go`, `dbinspect_test.go` — Read-only SQLite discovery & query runner (`/usr/bin/sqlite3 -readonly -json`).
- `logparse.go`, `logparse_test.go` — `logcat` parser (`time`/`threadtime`/`brief`, `PID` & `::` tag support).
- `apps.go`, `apps_test.go`, `drop.go`, `drop_test.go`, `presets.go`, `presets_test.go` — APK metadata/icon extraction, drag-drop resolution, preset persistence.
- `integration_test.go`, `e2e_test.go` — Integration tests and opt-in real `apksim` E2E test.

## 5. Current Information Architecture (3+2, Completed)

- **工作台**: `应用` (default) / `实例` (Master-Detail aggregating startup pipeline strip when starting/failed, `日志` [default plain-text selectable], `控制` [TCP control-port console + ADB control locked to selected instance], `概览` [KPI strip + two-column key-value cards]) / `流媒体服务` (`apksim serve`).
- **系统**: `数据槽` (including `数据库检查` read-only SQLite inspector) / `设置`.
- **`启动配置与预检` Sheet**: Modal view toggled by `launchSheetOpen` (triggered by top-bar `导入 APK`, APK drag-and-drop, or app card `配置`/`预检`). Launching closes the sheet and focuses `实例 → 日志`.
