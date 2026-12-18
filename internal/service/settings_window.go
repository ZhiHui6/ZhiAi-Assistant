package service

import (
	"encoding/json"
	"errors"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"zhi-ai-assistant/internal/core/model"
	"zhi-ai-assistant/internal/core/store"
	"zhi-ai-assistant/internal/core/usage"
	"zhi-ai-assistant/internal/i18n"
	"zhi-ai-assistant/internal/platform"
	"zhi-ai-assistant/internal/winstate"
)

type settingsCommand struct {
	Action   string         `json:"action"`
	Settings model.Settings `json:"settings"`
	Mode     string         `json:"mode,omitempty"`
	Sound    string         `json:"sound,omitempty"`
	Effect   string         `json:"effect,omitempty"`
	Enabled  bool           `json:"enabled,omitempty"`
	At       time.Time      `json:"at"`
}

const (
	actionPreview        = "preview"
	actionApply          = "apply"
	actionRevert         = "revert"
	actionQuit           = "quit"
	actionUsageAuto      = "usageAuto"
	actionBatteryPreview = "batteryPreview"
)

func settingsCommandPath() string {
	return filepath.Join(store.DataDir(), "data", "settings.cmd.json")
}

func writeSettingsCommand(cmd settingsCommand) error {
	cmd.At = time.Now()
	raw, err := json.Marshal(cmd)
	if err != nil {
		return err
	}
	path := settingsCommandPath()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readSettingsCommand() (settingsCommand, error) {
	var cmd settingsCommand
	raw, err := os.ReadFile(settingsCommandPath())
	if err != nil {
		return cmd, err
	}
	err = json.Unmarshal(raw, &cmd)
	return cmd, err
}

func (a *App) onSettingsCommand() {
	cmd, err := readSettingsCommand()
	if err != nil {
		return
	}
	switch cmd.Action {
	case actionPreview:
		if a.window != nil {
			a.window.ApplySettings(normalizeSettings(cmd.Settings))
		}
		a.emit("settings:preview", normalizeSettings(cmd.Settings))
	case actionApply:
		saved, err := a.UpdateSettings(cmd.Settings)
		if err != nil {
			return
		}
		a.emit("settings:changed", saved)
	case actionRevert:
		a.window.ApplySettings(a.GetSettings())
		a.emit("settings:changed", a.GetSettings())
	case actionUsageAuto:
		if a.usageSvc == nil {
			return
		}
		a.usageSvc.SetAutoCheckinAll(cmd.Enabled)
	case actionBatteryPreview:
		a.previewBatteryLowAlert(cmd.Mode, cmd.Sound, cmd.Effect)
	case actionQuit:
		a.Quit()
	}
}

func (a *App) Mode() string {
	if a.settingsOnly {
		return "settings"
	}
	if a.notesOnly {
		return "notes"
	}
	return "sidebar"
}

func (a *App) SidebarRunning() bool {
	return platform.SidebarRunning()
}

func (a *App) Preview(s model.Settings) error {
	if !platform.SidebarRunning() {
		return nil
	}
	if err := writeSettingsCommand(settingsCommand{Action: actionPreview, Settings: s}); err != nil {
		return err
	}
	platform.NotifySettingsCommand()
	return nil
}

func (a *App) Apply(s model.Settings) (model.Settings, error) {
	s = normalizeSettings(s)
	if platform.SidebarRunning() {
		if err := writeSettingsCommand(settingsCommand{Action: actionApply, Settings: s}); err != nil {
			return s, err
		}
		if platform.NotifySettingsCommand() {
			return s, nil
		}
	}
	prev := a.GetSettings()
	a.saveSettings(s)
	if prev.Autostart != s.Autostart {
		_ = platform.SetAutostart(s.Autostart)
	}
	return s, nil
}

func (a *App) Revert() {
	if !platform.SidebarRunning() {
		return
	}
	if err := writeSettingsCommand(settingsCommand{Action: actionRevert, Settings: a.GetSettings()}); err != nil {
		return
	}
	platform.NotifySettingsCommand()
}

func (a *App) PreviewBatteryLowAlert(mode, sound, effect string) error {
	if a.settingsOnly {
		if !platform.SidebarRunning() {
			return errors.New(i18n.T("侧边栏未运行，无法预览"))
		}
		if err := writeSettingsCommand(settingsCommand{Action: actionBatteryPreview, Mode: mode, Sound: sound, Effect: effect}); err != nil {
			return err
		}
		if !platform.NotifySettingsCommand() {
			return errors.New(i18n.T("无法通知侧边栏"))
		}
		return nil
	}
	a.previewBatteryLowAlert(mode, sound, effect)
	return nil
}

func (a *App) previewBatteryLowAlert(mode, sound, effect string) {
	settings := a.GetSettings()
	if mode == "" {
		mode = settings.BatteryLowAlert
	}
	if sound == "" {
		sound = settings.BatteryLowSound
	}
	if effect == "" {
		effect = settings.BatteryLowEffect
	}
	sound = normalizeReminderSound(sound)
	effect = normalizeBatteryLowEffect(effect)
	message := batteryLowMessage([]model.PeripheralBattery{{Kind: "mouse", Percent: 15}})
	switch mode {
	case "none":
		return
	case "timer":
		if a.window != nil {
			a.window.Reveal("battery")
		}
		playReminderSound(sound)
		a.emit("battery:low", map[string]interface{}{"message": message, "preview": true, "effect": effect})
	default:
		playReminderSound(sound)
		if a.host != nil {
			a.host.Notify(i18n.T("电量偏低"), message)
		}
	}
}

func (a *App) UsageAutoAll() bool {
	if a.usageSvc != nil {
		return a.usageSvc.AutoCheckinAll()
	}
	return usage.AutoCheckinAllFromDisk()
}

func (a *App) SetUsageAutoAll(enabled bool) error {
	if !platform.SidebarRunning() {
		return errors.New(i18n.T("侧边栏未运行，无法生效"))
	}
	if err := writeSettingsCommand(settingsCommand{Action: actionUsageAuto, Enabled: enabled}); err != nil {
		return err
	}
	if !platform.NotifySettingsCommand() {
		return errors.New(i18n.T("无法通知侧边栏"))
	}
	return nil
}

func (a *App) showSettingsWindow() {
	if a.ctx == nil || !a.settingsOnly {
		return
	}
	a.settingsShowOnce.Do(func() {
		runtime.WindowShow(a.ctx)
	})
}

func (a *App) applySettingsWindowSize() bool {
	width, height := settingsWindowSize()
	if width == a.fitWidth && height == a.fitHeight {
		return false
	}
	a.fitWidth, a.fitHeight = width, height
	runtime.WindowSetSize(a.ctx, width, height)
	return true
}

func (a *App) FitSettingsWindow(_ int) {
	if a.ctx == nil || !a.settingsOnly {
		return
	}
	defer a.showSettingsWindow()
	if a.applySettingsWindowSize() {
		runtime.WindowCenter(a.ctx)
	}
}

func settingsWindowSize() (int, int) {
	const baseWidth = 1120
	width := baseWidth
	scale := 1.0
	workW, workH := 0, 0
	monitors := platform.Monitors()
	for _, m := range monitors {
		if m.Primary {
			scale = float64(m.Dpi) / 96
			workW, workH = m.Work.W, m.Work.H
			break
		}
	}
	if workW == 0 && len(monitors) > 0 {
		m := monitors[0]
		scale = float64(m.Dpi) / 96
		workW, workH = m.Work.W, m.Work.H
	}
	if scale <= 0 {
		scale = 1
	}
	if workW > 0 {
		if maxW := int(float64(workW)/scale) - 24; width > maxW {
			width = maxW
		}
	}
	if workH > 0 {
		if maxW := (int(float64(workH)/scale) - 24) * 16 / 9; width > maxW {
			width = maxW
		}
	}
	return width, width * 9 / 16
}

func (a *App) OpenSettingsWindow() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "--settings")
	return cmd.Start()
}

func (a *App) CenterSettingsWindow() {
	if a.ctx == nil {
		return
	}
	winW, winH := a.fitWidth, a.fitHeight
	if winW <= 0 || winH <= 0 {
		winW, winH = 1120, 630
	}

	s := a.GetSettings()
	var mon winstate.Monitor
	found := false
	for _, m := range platform.Monitors() {
		if m.Index == s.TargetMonitor {
			mon, found = m, true
			break
		}
	}
	if !found {
		for _, m := range platform.Monitors() {
			if m.Primary {
				mon, found = m, true
				break
			}
		}
	}
	if !found {
		return
	}

	w, h := mon.Work.W, mon.Work.H
	if w < winW || h < winH {
		return
	}
	x := mon.Work.X + (w-winW)/2
	y := mon.Work.Y + (h-winH)/2
	runtime.WindowSetPosition(a.ctx, x, y)
}

func (a *App) CloseSettings() {
	if a.ctx != nil {
		a.quitRuntime()
	}
}
