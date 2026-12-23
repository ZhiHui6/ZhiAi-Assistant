# Changelog

## [1.5.3]

### Fixed

- Fixed the broken Qoder browser sign-in URL in the Usage page (404): switched to the new qoder.cn sign-in page with an OAuth callback back to the usage page.
- Fixed Qoder sign-in state not being detected after web login: cookies are now grouped per site for `qoder.cn` and `qoder.com.cn` and used against the web usage API, with same-origin and CSRF request headers added.
- Fixed Qoder trial accounts with 0/0 quota being reported as "usage data format changed"; zero quota is now stored and shown normally.
- Fixed Qoder accounts showing an internal identifier instead of the email; also ignored placeholder 9999 reset dates returned for trial accounts.

### Improved

- Zero-quota Qoder accounts now use the regular quota layout (progress bar, `0 / 0` numbers, percentage and update time) instead of a plain text notice.

## [1.5.2]

### Fixed

- Fixed the sidebar covering other windows while unfocused: removed the topmost logic tied to desktop focus, so the panel is raised above other windows only when explicitly activated (panel click, hotkey or tray reveal).

## [1.5.1]

### Fixed

- Fixed update checks failing outright when the GitHub API is rate-limited: on 403 / 429 the app now falls back to the Releases Atom feed, which does not consume API quota, for the version, release notes and package URLs; if both sources fail it reports how many minutes until retry.

### Improved

- The Update and About page panels are now half as wide and centered.
- Reworked the Update page layout: split it into a version/update card and an automatic-updates card, merged duplicated version and status lines, regrouped the action buttons, and added descriptions for each auto-update option; related controls are disabled when auto-check is off, and the help text now accurately documents the interval and where the settings live.
- Reworked the Update page hierarchy and layout: split into version/update actions and automatic-update settings; merged duplicate version messages, moved View release notes into the update actions, removed redundant switch state text, and disabled dependent options when auto-check is off.
- Corrected the Help page notes about the auto-check switch location and interval, and documented the Atom feed fallback when the GitHub API is rate-limited.

## [1.5.0]

### Added

- New "Visible tabs" setting: freely show or hide the Memos, To-do, Shelf, Timers, Shutdown, Usage and Battery tabs under Settings → Appearance, keeping at least one visible, with a one-click "Show all" reset.
- Battery page now shows the connection type: device cards display `[ Bluetooth ]`, `[ 2.4G ]` or `[ USB ]`, and the tag can be turned off under Settings → Battery.
- Battery settings gain an auto-refresh interval (30 s / 1 min / 2 min / 5 min / Manual only) and a low-battery threshold (10% / 15% / 20% / 30%).
- New low-battery alert: choose a tray message or in-panel alert with preview, plus an optional sound (with preview and custom WAV) and card edge effect (Breathing pulse / Sweeping light / Double flash / Off); the Battery tab also shows a red dot.
- To-do reminders gain a sound setting with preview and custom WAV support.
- Pinned memos now show a pin badge.

### Improved

- Battery cards rearranged: the device type tag now sits to the right of the device name in the accent style, and the connection type is shown as borderless `[ 2.4G ]`.
- Range sliders in Settings now show the filled progress.
- Unsaved new memos are discarded when nothing was typed, so no empty memo is created; pasting or dropping an attachment saves the draft first.
- Memo palette refined: all eight color markers were recalibrated, and the slate gray too close to the default was replaced with berry purple; legacy colors map to the new ones automatically.
- Help page and both READMEs cover visible tabs, connection type and low-battery alerts.

### Fixed

- Fixed setting changes such as "Show connection type" not refreshing the sidebar instantaneously.
- Fixed the low-battery tray message preview not appearing.
- Fixed the close button on the To-do date filter chip not responding.

## [1.4.0]

### Added

- TeleAgent (Star Agent) support in Usage: reads the local client sign-in, shows the points balance and details, and claims the welfare-center daily points.
- MiniMax Code support in Usage: reads the local sign-in and shows quota details and check-in rewards.
- TeleAgent client detection and local sign-in loading; the card can open the client or reload the local sign-in.

### Improved

- TeleAgent check-in now resolves the daily task dynamically from the welfare center, detects whether it is already claimed, and shows the daily reward.
- MiniMax Code can sign in through the browser without the desktop client; the web sign-in provides quota details and check-in.
- Browser sign-in now harvests both page storage and HttpOnly cookies, so TeleAgent also works without the client installed.
- Usage cards now label the active progress metric (Remaining or Used); the amount and percentage follow that choice.
- The help page and both READMEs now cover TeleAgent and MiniMax Code usage and check-in.

### Fixed

- Fixed the Usage page summary omitting MiniMax Code.

## [1.3.0]

### Added

- New Battery module: check battery level and charge/discharge status right from the sidebar.
- New "View update notes" window: when a new version is available, browse what changed before installing.
- Enhanced update mechanism: auto-install and auto-download updates, configurable update check interval, plus download caching with SHA-256 verification to avoid re-downloading and broken installs.
- Todos interface fully reworked: a pro creation form sets notes, priority, date, time, repeat, reminder, group and subtasks in one go; filters stay pinned to the top bar; a right-click context menu manages todo entries.
- Quick launch enhancements: more launch options and reorderable entries.
- New app and tray icons.
- Todos gain a "This month" filter with its own count, completing the monthly view.
- The todo context menu is now a full editing panel: title, notes, priority, date, time, repeat and reminder can all be changed at once, with a custom date-time picker; completion is also a right-click action.
- New "Progress Remaining / Used" option in Settings lets you switch the usage progress metric, persisted across restarts.
- Battery queries moved to a layered provider chain that prefers generic detection first: generic Windows / Bluetooth / HID probing comes first, with EVision, ROYALAXE and other vendor drivers claiming devices as fallback. Source, freshness and online status are now shown.
- ROYALAXE keyboards now read battery through the vendor driver's local service, which is started automatically when not running.
- The tray right-click menu gains a Help entry that opens the help page in Settings directly.

### Changed

- Many more English and Traditional Chinese strings, switching languages now applies instantly.
- Memo card actions moved into the context menu: changing color, adding files / links, pinning and deleting no longer occupy hover buttons; the context menu supports color-swatch rows with a unified look.
- Todo priority is now shown as three level bars, and date colors only indicate overdue or today.
- The battery page refreshes adaptively: polling speeds up when entering the page, on manual refresh or when the battery changes, then falls back to 60 seconds when idle to reduce device load. The footer shows the relative update time and the current refresh mode.
- Filter tag colors and hover states are unified, and context menus switched to opaque solid backgrounds.
- Fine-tuned the help page typography (font sizes and line height).

### Fixed

- Fixed the usage progress not refreshing after switching the progress metric.
- Fixed double highlighting between settings navigation groups and pages.

## [1.2.1]

### Maintenance

- Build pipeline upgrade: GitHub Actions (checkout, setup-go, gh-release) moved to the Node 24 runtime, removing the deprecation warnings from build logs; no app functionality changed.

## [1.2.0]

### Added

- New "Ring animation" setting: while an alarm or countdown rings, the panel edge glows red. Choose Breathing pulse, Sweeping light, Double flash or Off, and preview it right from the settings page.
- New "Max alarms" setting (1–8, default 8); the Add button in the sidebar greys out once the limit is reached.
- New Show Qoder / WorkBuddy / Trae switches in Settings let you hide individual platforms from the Usage tab.
- "Notes" is now "Memos": the UI, code identifiers and data file were renamed together. An existing notes.json migrates to memos.json on first launch, and older backups still import.
- Memos now accept attachments: images, audio, video, text files and links. Use the paperclip menu to pick files or add a link, or drop files straight onto a memo card. Attachments are copied into the data folder and included in backups.
- New Memos section in Settings with a per-attachment size limit (100 MB / 200 MB / 500 MB / 1 GB / 2 GB / Unlimited).
- Memo attachments preview on hover: a thumbnail panel appears above the filename tip — the picture for images, the opening lines for text and the 30th frame for videos.
- Attachments can also be added by pasting clipboard images or files into the memo input box, or by dropping files onto a memo card.

### Changed

- Error messages, tray menus and file dialogs are now available in English and Traditional Chinese, switching live with the interface language.

## [1.1.0]

### Added

- Alarm time now uses a visual time picker; hours and minutes can be dragged or stepped.
- Countdown hours, minutes and seconds get numeric stepper buttons that also respond to the keyboard and mouse wheel.
- Alarms and countdowns now use collapsible setup panels with Start and Cancel buttons; a collapsed panel shows only the current status.
- The window can dock to the desktop layer and restores itself automatically when the foreground window changes.
- Image files in the shelf now show thumbnails, so you can tell them apart without opening them.
- Notes display their tags next to the timestamp in the static view; hovering fades the tags out and reveals color, pin and delete actions instead.
- Shelf group headers show the number of files in the group, e.g. `[2]`.

### Changed

- Unified the timer area styling; setup panels and lists use tighter spacing and colors.
- All tooltips now use the same custom styled bubble, with long file paths wrapped; works in the settings window too.
- Tightened vertical spacing in the shelf and mounts; dividers now keep a uniform 4px gap from the content above and below.
- The shelf view-mode button now uses a grid icon for clearer meaning.
- Reduce motion now also covers the tag crossfade and tooltip animations.

### Fixed

- Fixed the "Desktop Files" breadcrumb remaining in the header after returning from file browsing.

## [1.0.0]

First public release.

[1.5.3]: https://github.com/ZhiHui6/ZhiAi-Assistant/releases/tag/v1.5.3
[1.5.2]: https://github.com/ZhiHui6/ZhiAi-Assistant/releases/tag/v1.5.2
[1.5.1]: https://github.com/ZhiHui6/ZhiAi-Assistant/releases/tag/v1.5.1
[1.5.0]: https://github.com/ZhiHui6/ZhiAi-Assistant/releases/tag/v1.5.0
[1.4.0]: https://github.com/ZhiHui6/ZhiAi-Assistant/releases/tag/v1.4.0
[1.3.0]: https://github.com/ZhiHui6/ZhiAi-Assistant/releases/tag/v1.3.0
[1.2.1]: https://github.com/ZhiHui6/ZhiAi-Assistant/releases/tag/v1.2.1
[1.2.0]: https://github.com/ZhiHui6/ZhiAi-Assistant/releases/tag/v1.2.0
[1.1.0]: https://github.com/ZhiHui6/ZhiAi-Assistant/releases/tag/v1.1.0
[1.0.0]: https://github.com/ZhiHui6/ZhiAi-Assistant/releases/tag/v1.0.0

> AI生成
