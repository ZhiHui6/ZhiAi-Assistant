package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type batteryDeviceRef struct {
	VendorID        uint16
	ProductID       uint16
	UsagePage       uint16
	Usage           uint16
	HardwareID      string
	Path            string
	VendorPath      string
	Name            string
	DevInst         uint32
	FeatureLen      int
	InputLen        int
	OutputLen       int
	GenericPercent  int
	GenericCharging bool
}

type batteryProvider interface {
	name() string
	priority() int
	claim(*batteryDeviceRef) bool
	read(*batteryDeviceRef) (int, bool, bool)
}

type deviceAwareProvider interface {
	priorityFor(*batteryDeviceRef) int
}

func providerRank(provider batteryProvider, ref *batteryDeviceRef) int {
	if aware, ok := provider.(deviceAwareProvider); ok {
		return aware.priorityFor(ref)
	}
	return provider.priority()
}

var batteryProviders []batteryProvider

func registerBatteryProvider(provider batteryProvider) {
	batteryProviders = append(batteryProviders, provider)
	sort.SliceStable(batteryProviders, func(i, j int) bool {
		return batteryProviders[i].priority() < batteryProviders[j].priority()
	})
}

type systemBatteryProvider struct{}

func (systemBatteryProvider) name() string                 { return "Windows" }
func (systemBatteryProvider) priority() int                { return 10 }
func (systemBatteryProvider) claim(*batteryDeviceRef) bool { return true }
func (systemBatteryProvider) read(ref *batteryDeviceRef) (int, bool, bool) {
	if ref.GenericPercent < 0 {
		return 0, false, false
	}
	return ref.GenericPercent, ref.GenericCharging, true
}

type evisionBatteryProvider struct{}

func (evisionBatteryProvider) name() string  { return "EVision" }
func (evisionBatteryProvider) priority() int { return 20 }
func (evisionBatteryProvider) claim(ref *batteryDeviceRef) bool {
	return strings.EqualFold(ref.HardwareID, "35BB:D00B") && ref.VendorPath != ""
}
func (evisionBatteryProvider) read(ref *batteryDeviceRef) (int, bool, bool) {
	percent, charging := queryEvisionBattery(ref.VendorPath, ref.InputLen, ref.OutputLen)
	if percent < 0 {
		return 0, false, false
	}
	return percent, charging, true
}

type royalaxeBatteryProvider struct{}

func (royalaxeBatteryProvider) name() string  { return "ROYALAXE" }
func (royalaxeBatteryProvider) priority() int { return 20 }
func (royalaxeBatteryProvider) claim(ref *batteryDeviceRef) bool {
	return strings.EqualFold(ref.HardwareID, "25A7:2420")
}
func (royalaxeBatteryProvider) read(ref *batteryDeviceRef) (int, bool, bool) {
	percent := vendorBatteryLevel(ref.VendorID, ref.ProductID)
	if percent < 0 {
		return 0, false, false
	}
	return percent, false, true
}

type batteryRule struct {
	VID      string `json:"vid"`
	PID      string `json:"pid"`
	Offset   int    `json:"offset"`
	Max      int    `json:"max"`
	Percent  bool   `json:"percent"`
	Priority int    `json:"priority"`
	Force    bool   `json:"force"`
}

type ruleBatteryProvider struct {
	mu       sync.Mutex
	rules    []batteryRule
	loadedAt time.Time
	lastMod  time.Time
}

func (p *ruleBatteryProvider) name() string  { return "Device rule" }
func (p *ruleBatteryProvider) priority() int { return 30 }

func (p *ruleBatteryProvider) rulePath() string {
	root := os.Getenv("APPDATA")
	if root == "" {
		return ""
	}
	return filepath.Join(root, "ZhiAi-Assistant", "battery-devices.json")
}

func (p *ruleBatteryProvider) syncRules() {
	path := p.rulePath()
	if path == "" {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.loadedAt.IsZero() && info.ModTime().Equal(p.lastMod) && time.Since(p.loadedAt) < 5*time.Second {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var rules []batteryRule
	if err := json.Unmarshal(data, &rules); err != nil {
		return
	}
	p.rules = rules
	p.lastMod = info.ModTime()
	p.loadedAt = time.Now()
}

func (p *ruleBatteryProvider) getRules() []batteryRule {
	p.syncRules()
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]batteryRule(nil), p.rules...)
}

func (p *ruleBatteryProvider) matchingRules(ref *batteryDeviceRef) []batteryRule {
	if len(ref.HardwareID) < 5 {
		return nil
	}
	var out []batteryRule
	for _, rule := range p.getRules() {
		if strings.EqualFold(rule.VID, ref.HardwareID[:4]) && strings.EqualFold(rule.PID, ref.HardwareID[5:]) {
			out = append(out, rule)
		}
	}
	return out
}

func (p *ruleBatteryProvider) priorityFor(ref *batteryDeviceRef) int {
	rank := p.priority()
	for _, rule := range p.matchingRules(ref) {
		if rule.Force {
			return 5
		}
		if rule.Priority > 0 && rule.Priority < rank {
			rank = rule.Priority
		}
	}
	return rank
}

func (p *ruleBatteryProvider) claim(ref *batteryDeviceRef) bool {
	return len(p.matchingRules(ref)) > 0
}

func (p *ruleBatteryProvider) read(ref *batteryDeviceRef) (int, bool, bool) {
	for _, rule := range p.matchingRules(ref) {
		percent := readFeatureByte(ref.Path, ref.FeatureLen, rule.Offset)
		if percent < 0 {
			continue
		}
		if rule.Max > 0 && rule.Percent {
			percent = percent * 100 / rule.Max
		}
		if percent <= 100 {
			return percent, false, true
		}
	}
	return 0, false, false
}

func init() {
	registerBatteryProvider(systemBatteryProvider{})
	registerBatteryProvider(evisionBatteryProvider{})
	registerBatteryProvider(royalaxeBatteryProvider{})
	registerBatteryProvider(&ruleBatteryProvider{})
}

func readProviderWithTimeout(provider batteryProvider, ref *batteryDeviceRef) (int, bool, bool) {
	timeout := 3500 * time.Millisecond
	if provider.name() == "ROYALAXE" {
		timeout = 6 * time.Second
	}
	type result struct {
		percent  int
		charging bool
		ok       bool
	}
	ch := make(chan result, 1)
	go func() {
		percent, charging, ok := provider.read(ref)
		ch <- result{percent, charging, ok}
	}()
	select {
	case value := <-ch:
		return value.percent, value.charging, value.ok
	case <-time.After(timeout):
		return 0, false, false
	}
}

func readBatteryViaProviders(ref *batteryDeviceRef) (percent int, charging bool, protocol string) {
	percent = -1
	providers := append([]batteryProvider(nil), batteryProviders...)
	sort.SliceStable(providers, func(i, j int) bool {
		return providerRank(providers[i], ref) < providerRank(providers[j], ref)
	})
	for _, provider := range providers {
		if !provider.claim(ref) {
			continue
		}
		if value, isCharging, ok := readProviderWithTimeout(provider, ref); ok {
			percent = value
			charging = isCharging
			protocol = provider.name()
			break
		}
	}
	return
}
