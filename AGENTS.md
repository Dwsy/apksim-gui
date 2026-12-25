# AGENTS.md — `apksim-gui`

Native macOS desktop GUI for `apksim` (`0.104.0`), built with **NSGo `v0.7.0`** and vendored **`workspaceui`** (`third_party/workspaceui/`). Acts as a process-orchestration and debugging frontend over `apksim`, `adb`, `scrcpy`, and `/usr/bin/sqlite3`.

## 1. Quick Commands

```bash
# Run dev mode without occupying port 8080 (nsgo.yaml has no dev.port field)
go tool nsgo dev -port 38090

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
- **Goroutine ownership in NSGo**: Never read `core.Signal` from background goroutines; mirror background-checked flags into atomics (e.g., `perfMonitorOn`, `sectionOn`, `instanceTabOn`) and post UI mutations via `s.cx.Post(...)`.

## 3. UI, i18n & NSGo Conventions

- **Internationalization**: Supports English (`en`) and Simplified Chinese (`zh-CN`, default). Use `s.tr(key)` / `s.trf(key, args...)` for structured shell/navigation/settings keys (`i18n_catalog.go`) and `s.t(zh)` / `s.tf(zhFmt, args...)` for view/notice phrases (`i18n_phrases.go`). Keep `uiLocale` separate from the Android `--locale` launch flag. Run `TestI18nCatalogParity` and `TestI18nPhraseParity` on copy changes.
- **Theming**: Always use theme-aware colors (`ui.ColorsOf(cx)`, `workspaceui.ColorsOf(cx)`) and spacing tokens (`workspaceui.SpaceXS..SpaceXL`).
- **Native components**: Prefer `ui.Tabs`, `ui.FormSection`, `ui.FormRow`, `ui.ListRow`, `ui.Switch`, `ui.Select[string]` (keep `MinWidth >= 200pt` for dropdowns), `ui.ResizablePanelGroup`, and `workspaceui.Inspector`.
- **Accessibility**: Always provide `Label` on icon-only buttons.
- **Reference style**: Native macOS developer tool aesthetic (inspired by `~/Dev/AI/device-hub-pro`, OrbStack, Xcode Devices).

## 4. File Map

### Root UI Package
- `app.go` — App shell, sidebar navigation, macOS shortcuts (`Cmd+1..5`, `Cmd+,`), dialogs (confirm + note editor), window-level APK/splits drag-and-drop handler.
- `state.go` — Centralized reactive signals (`core.Signal`), persistence (`cx.Storage()`), refresh loop, instance history/notes, atomic metric gating (`shouldCollectMetrics()`), DB target resolver (`openDatabaseForTarget`), log view mode (`"text"` default).
- `i18n.go` — Locale constants, normalization, system locale fallback, reactive `s.tr`/`s.trf`/`s.t`/`s.tf` helpers.
- `i18n_catalog.go` — Structured `zh-CN` / `en` catalog for shell, navigation, dialogs, and settings.
- `i18n_phrases.go` — 510-entry `zh-CN` to `en` phrase dictionary for views and notices.
- `i18n_test.go` — Key parity, phrase parity, format-verb parity, normalization, and fallback tests.
- `views_apps.go` — App library cards, right-hand `workspaceui.Inspector` (Details & Multi-Instance), dynamic Launch / New Instance actions, per-app instances & slots.
- `views_instances.go` — Resizable master-detail workbench (`All` / `Running` / `History` filter, running pinned top, history bottom, context menu, double-click note editing, Overview default tab with KPI cards and optional CPU/RSS metrics).
- `views_mirror.go` — `apksim serve` streaming server control and ADB control panel tab helper (`renderAdbControlTab`, rendered under Instances → Control).
- `views_launch.go` / `views_pipeline.go` — Master-detail launch configuration view (left target app/preset & slot prefix selector; right identity header, APK path bar, startup pipeline strip, and tabs: General / Advanced & Diagnostics / Preset Injection / Preflight Report).
- `views_slots.go` — Native `ui.Tabs`: Data Slots (read-only slot browser, lock status, safe delete) & Database Inspector (master-detail grouped SQLite browser, resizable columns, right-side cell/row JSON inspector).
- `views_logcat.go` — Logcat & control-port panel helpers (`renderStructuredLogs`, `renderControlPanel`) embedded in Instances detail view; defaults to plain-text selectable mode with optional columns switch.
- `views_settings.go` — Appearance, Language switcher (`ui.Select[string]`), performance monitoring toggle, instance notes manager, and host environment checks.
- `app_test.go` — UI navigation, banners, and compact window rendering tests.

### Backend Package (`internal/apksim/`)
- `discovery.go`, `compat.go`, `launch.go`, `control.go` — `apksim` discovery, batched `ps` CPU/RSS collection, `compat --json` preflight, launch arg building (`--window canvas`), control port client.
- `serve.go`, `serve_test.go` — `apksim serve` process manager, browser launcher, `scrcpy` launcher.
- `adb.go`, `adb_test.go` — `adb devices -l`, key events, text input, deep links, push, force-stop, clear data, shell runner.
- `slots.go`, `lock_unix.go`, `lock_other.go` — Data slot scanning, `.lock` detection, safe deletion.
- `dbinspect.go`, `dbinspect_test.go` — Read-only SQLite discovery & query runner (`/usr/bin/sqlite3 -readonly -json`).
- `logparse.go`, `logparse_test.go` — `logcat` parser (`time`/`threadtime`/`brief`, `PID` & `::` tag support).
- `apps.go`, `apps_test.go`, `drop.go`, `drop_test.go`, `presets.go`, `presets_test.go` — APK metadata/icon extraction, drag-drop resolution, preset persistence.
- `integration_test.go`, `e2e_test.go` — Integration tests (including process metrics parsing) and opt-in real `apksim` E2E test.

## 5. Current Information Architecture (3+2)

- **Workspace**:
  - **Apps** (default): APK library and multi-instance inspector.
  - **Instances**: Resizable master-detail workbench with **All / Running / History** filter, startup pipeline strip when starting/failed, **Overview** (default, KPI cards + runtime/ports + notes + overview-only CPU/RSS when enabled), **Logs** (plain-text selectable default), and **Control** (TCP control-port console + ADB panel scoped to selected instance).
  - **Streaming Server**: `apksim serve` configuration and lifecycle.
- **System**:
  - **Data Slots**: Slot browser and **Database Inspector** (master-detail grouped SQLite browser, resizable columns, right-side JSON cell/row inspector).
  - **Settings**: Appearance, Language (`zh-CN` / `en`), performance monitoring toggle, instance notes management, and host environment checks.
- **Launch Config & Preflight Sheet**: Master-detail modal toggled by `launchSheetOpen` (triggered by top-bar **Import APK**, APK drag-and-drop, or app card configure/preflight actions). Launching closes the sheet and focuses **Instances → Logs**.
