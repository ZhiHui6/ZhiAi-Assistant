package service

import (
	"testing"

	"zhi-ai-assistant/internal/core/model"
	"zhi-ai-assistant/internal/platform"
)

func TestPeripheralDriverPath(t *testing.T) {
	cases := map[string]string{
		"25a7:2420": `C:\ROYALAXE Driver\ROYALAXE Driver.exe`,
		"35BB:D00B": `C:\Program Files (x86)\HECATE Connect\HECATE Connect.exe`,
	}
	for id, want := range cases {
		if got := peripheralDriverPath(id); got != want {
			t.Fatalf("peripheralDriverPath(%q) = %q, want %q", id, got, want)
		}
	}
	if got := peripheralDriverPath("0000:0000"); got != "" {
		t.Fatalf("peripheralDriverPath(unknown) = %q, want empty", got)
	}
}

func TestNormalizeBatterySettings(t *testing.T) {
	if got := normalizeBatteryRefreshSeconds(0); got != 60 {
		t.Fatalf("default refresh = %d, want 60", got)
	}
	if got := normalizeBatteryRefreshSeconds(-1); got != -1 {
		t.Fatalf("manual refresh = %d, want -1", got)
	}
	if got := normalizeBatteryRefreshSeconds(999); got != 60 {
		t.Fatalf("invalid refresh = %d, want 60", got)
	}
	if got := normalizeBatteryLowPercent(0); got != 20 {
		t.Fatalf("default low percent = %d, want 20", got)
	}
	if got := normalizeBatteryLowPercent(30); got != 30 {
		t.Fatalf("low percent = %d, want 30", got)
	}
	if got := normalizeBatteryLowPercent(1); got != 20 {
		t.Fatalf("invalid low percent = %d, want 20", got)
	}
	if got := normalizeBatteryLowAlert(""); got != "tray" {
		t.Fatalf("default low alert = %q, want tray", got)
	}
	if got := normalizeBatteryLowAlert("timer"); got != "timer" {
		t.Fatalf("timer low alert = %q, want timer", got)
	}
	if got := normalizeBatteryLowAlert("none"); got != "none" {
		t.Fatalf("none low alert = %q, want none", got)
	}
	if got := normalizeBatteryLowAlert("bad"); got != "tray" {
		t.Fatalf("invalid low alert = %q, want tray", got)
	}
	if got := normalizeReminderSound(""); got != "chime" {
		t.Fatalf("default reminder sound = %q, want chime", got)
	}
	if got := normalizeReminderSound("default"); got != "chime" {
		t.Fatalf("legacy reminder sound = %q, want chime", got)
	}
	if got := normalizeReminderSound("bell"); got != "bell" {
		t.Fatalf("bell reminder sound = %q, want bell", got)
	}
	if got := normalizeReminderSound("none"); got != "none" {
		t.Fatalf("none reminder sound = %q, want none", got)
	}
	if got := normalizeReminderSound("file:C:\\a.wav"); got != "file:C:\\a.wav" {
		t.Fatalf("file reminder sound = %q, want file path", got)
	}
	if got := normalizeReminderSound("file:  "); got != "chime" {
		t.Fatalf("empty file reminder sound = %q, want chime", got)
	}
	if got := normalizeReminderSound("bogus"); got != "chime" {
		t.Fatalf("invalid reminder sound = %q, want chime", got)
	}
	if got := normalizeBatteryLowEffect(""); got != "pulse" {
		t.Fatalf("default low effect = %q, want pulse", got)
	}
	if got := normalizeBatteryLowEffect("sweep"); got != "sweep" {
		t.Fatalf("sweep low effect = %q, want sweep", got)
	}
	if got := normalizeBatteryLowEffect("off"); got != "off" {
		t.Fatalf("off low effect = %q, want off", got)
	}
	if got := normalizeBatteryLowEffect("bogus"); got != "pulse" {
		t.Fatalf("invalid low effect = %q, want pulse", got)
	}
}

func TestMergeLastGoodBattery(t *testing.T) {
	s := &Battery{lastGood: map[string]model.PeripheralBattery{
		"25A7:2420": {HardwareID: "25A7:2420", Connection: "2.4g", Percent: 66, Supported: true},
	}}
	devices := s.mergeLastGood([]platform.PeripheralBattery{
		{Kind: "keyboard", HardwareID: "25A7:2420", Percent: -1, Supported: false},
	})
	if len(devices) != 1 || !devices[0].Supported || devices[0].Percent != 66 || devices[0].Connection != "2.4g" {
		t.Fatalf("mergeLastGood = %+v, want reused 66%% and 2.4g connection", devices)
	}
}
