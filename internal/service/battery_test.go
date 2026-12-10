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

func TestMergeLastGoodBattery(t *testing.T) {
	s := &Battery{lastGood: map[string]model.PeripheralBattery{
		"25A7:2420": {HardwareID: "25A7:2420", Percent: 66, Supported: true},
	}}
	devices := s.mergeLastGood([]platform.PeripheralBattery{
		{Kind: "keyboard", HardwareID: "25A7:2420", Percent: -1, Supported: false},
	})
	if len(devices) != 1 || !devices[0].Supported || devices[0].Percent != 66 {
		t.Fatalf("mergeLastGood = %+v, want reused 66%%", devices)
	}
}
