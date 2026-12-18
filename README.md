<h1 align="center">
  <img src="build/appicon.png" width="40" alt="ZhiAi Assistant app icon"> ZhiAi Assistant
</h1>

<p align="center">A <b>Windows</b> desktop sidebar docked to the screen edge — calendar, todos, memos, shelf, quick launch, timers, usage quotas and battery in one panel</p>

<p align="center">English · <a href="README.zh.md">简体中文</a></p>

<p align="center">
  <img alt="Windows 10/11 x64" src="https://img.shields.io/badge/Windows-10%2F11%20x64-0078D6?logo=windows&logoColor=white">
  <img alt="Go 1.27+" src="https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white">
  <img alt="Wails v2" src="https://img.shields.io/badge/Wails-v2-DF0000">
  <img alt="version 1.5.0" src="https://img.shields.io/badge/version-1.5.0-2F6FED">
  <img alt="GPL-3.0" src="https://img.shields.io/badge/license-GPL--3.0-blue">
</p>

## Screenshots

<p align="center"><sub>Real screenshots with demo data; click an image to open the full-size version.</sub></p>

<table align="center">
  <tr>
    <td align="center" width="33%">
      <a href="docs/screenshots/notes.png"><img src="docs/screenshots/notes.png" width="210" alt="Memos: tags, search, color markers and attachments"></a><br>
      <sub>Memos · #tags, search, colors and attachments</sub>
    </td>
    <td align="center" width="33%">
      <a href="docs/screenshots/todos.png"><img src="docs/screenshots/todos.png" width="210" alt="Todos: today, this week and overdue filters"></a><br>
      <sub>Todos · Today / This week / Overdue filters</sub>
    </td>
    <td align="center" width="33%">
      <a href="docs/screenshots/shelf.png"><img src="docs/screenshots/shelf.png" width="210" alt="Shelf: grouped favorites and mounted folders"></a><br>
      <sub>Shelf · Grouped favorites and mounted folders</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="33%">
      <a href="docs/screenshots/timers.png"><img src="docs/screenshots/timers.png" width="210" alt="Timers: alarms and countdowns"></a><br>
      <sub>Timers · Alarms and countdowns</sub>
    </td>
    <td align="center" width="33%">
      <a href="docs/screenshots/shutdown.png"><img src="docs/screenshots/shutdown.png" width="210" alt="Shutdown: minute countdown or scheduled time"></a><br>
      <sub>Shutdown · Minute countdown or scheduled time</sub>
    </td>
    <td align="center" width="33%">
      <a href="docs/screenshots/usage.png"><img src="docs/screenshots/usage.png" width="210" alt="Usage: quotas for multiple platforms and check-in"></a><br>
      <sub>Usage · Quotas for multiple platforms and check-in</sub>
    </td>
  </tr>
</table>

## Features

> **Time & Schedule**

### 1. Calendar

A month grid pinned to the top of the panel, with previous/next month navigation. Each date cell shows the lunar date, solar terms and festivals, marks statutory holidays and adjusted workdays, and holiday data can be refreshed online.

- **Show only what you need**: hide the whole calendar, keep only the Gregorian date, or turn off secondary labels.
- **Straight to todos**: click a date to view or add todos for that day without switching panels.

### 2. Todos

Filter by Today, This Week, This Month, Overdue, Unfinished and Completed, each with its own count. Overdue items are highlighted, and the week's and month's plans are clear at a glance.

- **Quick entry**: press Enter to add; while editing, `Enter` saves and `Esc` cancels.
- **Full editing via right-click**: title, notes, priority, date, time, repeat and reminder can all be changed at once from the context menu; completion is also a right-click action.
- **Undo a delete**: deletions can be undone within 4 seconds.

### 3. Timers

Alarms and countdowns share one tab, covering both reminders and focus sessions.

- **Alarms**: daily repeat, automatically disabled after a one-shot trigger; 10 built-in ringtones, with mute, preview or your own WAV file.
- **Countdown**: set hours / minutes / seconds, with one-line presets for 5/10/15/25/45/60 minutes, up to 24 hours.

### 4. Shutdown

Schedule a shutdown by minute countdown or at a specific time; a confirmation step is required before submitting.

- Minimum 60 seconds, maximum 7 days; cancel any time before it fires.
- The plan is stored locally and survives closing the sidebar; a "Full reset" also cancels any scheduled shutdown.

> **Memos & Storage**

### 5. Memos

Click New to open a memo for editing; it auto-saves as you type, and nothing is created if you leave it empty.

- `#tag` grouping, full-text search, pinning and 9 color markers; pinned memos carry a pin badge.
- Card actions moved into the context menu: change color, add files / links, pin and delete, without occupying hover buttons.
- Attach images, audio, video, text files or links with the paperclip button, or drop files straight onto a memo card. Attachments are copied into the data folder and included in backups.
- `Enter` ends editing, `Ctrl+Enter` starts a new paragraph, `Shift+Enter` inserts a line break.

### 6. Shelf

Drag files, folders or shortcuts into the panel to favorite them, keeping frequently used material within reach.

- Custom groups, with drag-and-drop sorting across groups.
- Mount a frequently used folder and browse it level by level on the same page, without opening File Explorer.

### 7. Quick Launch

The app dock below the calendar. Shortcuts dropped into the quick-launch area become launch items directly.

- Categories, a fixed N×N grid, adjustable column/row count, icon size and label visibility.
- Hide the whole block, or switch to horizontal scrolling to fit more apps.

> **Usage & Devices**

### 8. Usage

Aggregates quotas, reset dates and last-updated times for Qoder, WorkBuddy, Trae, MiniMax Code and TeleAgent — no need to open every client.

- **One-click check-in**: automatic check-in runs once a day, with up to 3 retries on failure.
- **Show only what you need**: hide any platform individually in Settings.
- **Switchable progress metric**: choose between Remaining and Used for the usage progress in Settings.
- **Sign-in**: Qoder / Trae reuse the login state saved by their local clients; MiniMax Code and TeleAgent read the local client sign-in or sign in through the browser without installing the client; WorkBuddy authorizes in a browser inside the card.
- **TeleAgent points**: shows the points balance and details, and claims the welfare-center daily points.
- A first-visit confirmation is shown on the Usage page; credentials are encrypted at the Windows user level (DPAPI).

### 9. Battery

Shows the battery level, device type and connection type (`[ Bluetooth ]`, `[ 2.4G ]`, `[ USB ]`) of the connected keyboard and mouse. It reads when you switch to the battery page, auto-refreshes at the configured interval, and reads immediately when you click Refresh.

- **Configurable**: Settings → Battery lets you change the auto-refresh interval (30 s / 1 min / 2 min / 5 min / Manual only), low-battery threshold (10%–30%) and whether the connection type is shown.
- **Low-battery alert**: when the level is at or below the threshold, a tray message or in-panel alert fires once, with an optional sound (10 built-in sounds, preview or custom WAV) and card edge effect (Breathing pulse / Sweeping light / Double flash / Off); the Battery tab also shows a red dot, and the alert can be previewed in Settings.
- **Adaptive refresh**: polling speeds up when entering the page, on manual refresh or when the battery changes, then falls back when idle to reduce device load; auto-refresh only runs while the panel is expanded and the battery page is visible.
- **Layered detection**: generic Windows / Bluetooth / HID probing comes first, with EVision, ROYALAXE and other vendor drivers as per-device fallback; the data source and update status are shown.
- Devices that do not report battery are marked "No battery info"; querying 2.4G wireless devices waits for the keyboard and mouse to idle briefly, and results are cached for 30 seconds.

## Install & Build

### Use the app

Download `ZhiAi-Assistant.exe` from [Releases](https://github.com/ZhiHui6/ZhiAi-Assistant/releases), put it in any writable directory and double-click it. No installer is needed; the data directory is created on first run.

- Requirements: Windows 10 / 11 x64 and WebView2 Runtime (usually preinstalled on Windows 11 and recent Windows 10).
- Portable mode: Settings → Data → Storage Location can keep data next to the executable; backup export/import also migrates data.
- The binary is not code-signed. When SmartScreen reports "Unknown publisher", choose "More info → Run anyway".

### Build from source

Requires Windows 10 / 11 x64, [Go](https://go.dev/dl/) 1.27+, [Wails CLI v2](https://wails.io/docs/gettingstarted/installation) and the WebView2 Runtime. Node.js is optional and only needed to generate locale entries and lint the frontend.

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@latest

git clone https://github.com/ZhiHui6/ZhiAi-Assistant.git
cd ZhiAi-Assistant

wails dev                            # hot-reload development, devserver http://localhost:34115
wails build                          # production build, output build\bin\ZhiAi-Assistant.exe
wails build -debug -windowsconsole   # debug build, logs to the current console window
wails build -clean                   # clean build\bin first, then build
```

- **Version**: the in-app version comes from `Version` in `internal/buildinfo/buildinfo.go` (default 1.5.0). Before a release it should match `info.productVersion` in `wails.json`; override it with `wails build -ldflags "-X zhi-ai-assistant/internal/buildinfo.Version=<version>"`. The release tag must equal the version (e.g. `v1.0.0`), otherwise "Check for updates" reports incorrectly.
- **Release**: pushing a `v*` tag (e.g. `v1.0.0`) triggers `.github/workflows/release.yml`, which builds on Windows and uploads `ZhiAi-Assistant.exe` plus a same-named `.sha256` checksum.
- **Updates**: release assets must include `ZhiAi-Assistant.exe` and `ZhiAi-Assistant.exe.sha256` (or a `digest`); otherwise the app can only open the release page for a manual download.
- **Locales**: UI strings live in `tools/i18n/strings.json` (`"中文": ["English", "繁體中文"]`) and backend strings in `internal/i18n/`; `frontend/js/locales.js` is generated — run `node tools/i18n/build-locales.js` to rebuild and `node tools/i18n/check-i18n.js` to verify missing or stale entries in both dictionaries.
- **Scripts**: `scripts\build.bat` reads the version from `wails.json`, injects it via ldflags and also produces a versioned `build\bin\ZhiAi-Assistant-<version>-win-x64.exe` plus `.sha256`; `scripts\dev.bat` stops running instances before starting `wails dev`.
- **Checks**: run `npm ci` and `npm run lint` inside `frontend`; on the Go side run `go vet ./...` and `go test ./...`. `.github/workflows/ci.yml` runs all of these on pushes and pull requests.

## Usage Tips

- **Docking**: the panel docks to the left or right screen edge, expands as the mouse approaches and collapses about 0.2s after it leaves, keeping a bookmark bar when collapsed. The pin holds it open temporarily, disabling auto-hide keeps it always visible, and `Esc` collapses it manually.
- **Tray & hotkeys**: left-click the tray icon to summon the panel; right-click for show/collapse, pin, auto-hide, start with Windows, settings and quit. The global hotkey defaults to `Ctrl+Alt+Space`; if taken, alternative combinations are tried automatically and reported in the tray.
- **Multiple monitors**: choose the dock monitor and left/right edge in settings.
- **Appearance & language**: adjustable glass opacity, surface tint, 12-hour clock, reduced motion and panel/bookmark width, plus a "Visible tabs" setting to hide or show any tab (keeping at least one); supports Simplified Chinese, English and Traditional Chinese, following the system by default.
- **Caution**: scheduled shutdown really powers off the PC (up to 7 days); "Full reset" deletes all data in the current storage location irreversibly — export a backup first.

## Data & Privacy

Data is stored in `%APPDATA%\ZhiAi-Assistant` by default. Settings → Data → Storage Location can switch to a portable or custom path. Writes are atomic JSON writes with `.bak` backups, per-category export/import is supported, and switching directories copies the data and restarts the app.

The app only goes online to refresh statutory holidays (`timor.tech`), read quotas and run check-ins, and check GitHub for updates; it uploads nothing to any server of its own. Quota reading and check-in reuse the local client's login state or browser authorization; credentials are encrypted with Windows DPAPI, so you must sign in again after changing machines or Windows accounts.

> [!WARNING]
> Quota reading and check-in rely on undocumented platform APIs. This is unofficial, may stop working, and may conflict with platform terms. Use at your own risk, and disable these features if the terms do not allow them.

## Project Layout

```
main.go                  Entry point and Wails setup (sidebar / settings window)
internal/buildinfo/      App name, version and repository URL
internal/core/           Domain modules: calendar/holidays, memos, todos, shelf, mounts, quick launch, timers, usage, battery
internal/i18n/           UI languages
internal/platform/       Win32 window shell, tray, hotkeys, notifications, dialogs, autostart
internal/service/        Frontend bindings, settings, backup and update logic
internal/winstate/       Edge-docked window state machine (expanded / collapsed / pinned)
frontend/                Sidebar and settings window (plain HTML/CSS/JS, no framework; package.json only manages lint deps)
scripts/                 Dev and packaging scripts (dev.bat / build.bat)
tools/i18n/              Locale entry lists and the locales.js generator
.github/workflows/       CI checks and the tag-triggered release pipeline
```

## Tech Stack

- [Go](https://go.dev/): application core, domain logic and service layer
- [Wails v2](https://wails.io/) and WebView2: desktop runtime and window integration
- Win32 API: edge docking, tray, hotkeys, notifications and autostart
- Plain HTML / CSS / JavaScript: sidebar and settings UI, no frontend framework

## License

ZhiAi Assistant is open source under the [GNU General Public License v3.0](LICENSE). Copyright (C) 2026 ZhiHui6.

This program is free software: you can redistribute it and/or modify it under the terms of version 3 of the GNU General Public License as published by the Free Software Foundation. It is distributed in the hope that it will be useful, but WITHOUT ANY WARRANTY.

> AI生成
