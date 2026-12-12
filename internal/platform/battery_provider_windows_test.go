package platform

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

type mockBatteryProvider struct {
	label    string
	rank     int
	percent  int
	charging bool
	ok       bool
	claimed  bool
}

func (p *mockBatteryProvider) name() string                 { return p.label }
func (p *mockBatteryProvider) priority() int                { return p.rank }
func (p *mockBatteryProvider) claim(*batteryDeviceRef) bool { return p.claimed }
func (p *mockBatteryProvider) read(*batteryDeviceRef) (int, bool, bool) {
	return p.percent, p.charging, p.ok
}

func TestReadBatteryViaProvidersOrder(t *testing.T) {
	original := batteryProviders
	defer func() { batteryProviders = original }()
	batteryProviders = nil

	fallback := &mockBatteryProvider{label: "fallback", rank: 20, percent: 40, claimed: true, ok: true}
	first := &mockBatteryProvider{label: "first", rank: 10, percent: 80, charging: true, claimed: true, ok: true}
	registerBatteryProvider(fallback)
	registerBatteryProvider(first)

	percent, charging, protocol := readBatteryViaProviders(&batteryDeviceRef{})
	if percent != 80 || !charging || protocol != "first" {
		t.Fatalf("got %d %v %q, want 80 true first", percent, charging, protocol)
	}
}

func TestReadBatteryViaProvidersFallback(t *testing.T) {
	original := batteryProviders
	defer func() { batteryProviders = original }()
	batteryProviders = nil

	registerBatteryProvider(&mockBatteryProvider{label: "empty", rank: 10, claimed: true, ok: false})
	registerBatteryProvider(&mockBatteryProvider{label: "fallback", rank: 20, percent: 25, claimed: true, ok: true})

	percent, _, protocol := readBatteryViaProviders(&batteryDeviceRef{})
	if percent != 25 || protocol != "fallback" {
		t.Fatalf("got %d %q, want 25 fallback", percent, protocol)
	}
}

func TestRuleProviderClaimRequiresKnownHardwareID(t *testing.T) {
	provider := &ruleBatteryProvider{rules: []batteryRule{{VID: "25A7", PID: "2420", Offset: 2}}}
	if provider.claim(&batteryDeviceRef{HardwareID: ""}) {
		t.Fatal("empty hardware ID must not claim a rule")
	}
	if !provider.claim(&batteryDeviceRef{HardwareID: "25A7:2420"}) {
		t.Fatal("matching hardware ID must claim the rule")
	}
}

func TestRuleProviderForcePriority(t *testing.T) {
	provider := &ruleBatteryProvider{rules: []batteryRule{{VID: "1234", PID: "5678", Force: true}}}
	if got := provider.priorityFor(&batteryDeviceRef{HardwareID: "1234:5678"}); got != 5 {
		t.Fatalf("got priority %d, want 5", got)
	}
}

func TestRuleProviderHotReload(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	path := filepath.Join(dir, "ZhiAi-Assistant", "battery-devices.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`[{"vid":"1111","pid":"2222","offset":2}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	provider := &ruleBatteryProvider{}
	provider.syncRules()
	if rules := provider.getRules(); len(rules) != 1 || rules[0].VID != "1111" {
		t.Fatalf("unexpected rules after first load: %+v", rules)
	}
	if err := os.WriteFile(path, []byte(`[{"vid":"3333","pid":"4444","offset":3,"force":true}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	provider.loadedAt = time.Time{}
	provider.syncRules()
	if rules := provider.getRules(); len(rules) != 1 || rules[0].VID != "3333" || !rules[0].Force {
		t.Fatalf("unexpected rules after reload: %+v", rules)
	}
}
