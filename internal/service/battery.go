package service

import (
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"zhi-ai-assistant/internal/core/model"
	"zhi-ai-assistant/internal/i18n"
	"zhi-ai-assistant/internal/platform"
)

const batteryCacheTTL = 30 * time.Second

var peripheralDriverPaths = map[string]string{
	"25A7:2420": `C:\ROYALAXE Driver\ROYALAXE Driver.exe`,
	"35BB:D00B": `C:\Program Files (x86)\HECATE Connect\HECATE Connect.exe`,
}

type Battery struct {
	mu       sync.Mutex
	cached   model.BatteryState
	cachedAt time.Time
	lastGood map[string]model.PeripheralBattery
}

func NewBattery() *Battery {
	return &Battery{lastGood: make(map[string]model.PeripheralBattery)}
}

func batteryDeviceKey(device model.PeripheralBattery) string {
	if device.HardwareID != "" {
		return strings.ToUpper(device.HardwareID)
	}
	return device.Kind + "|" + device.Name
}

func (s *Battery) mergeLastGood(devices []platform.PeripheralBattery) []platform.PeripheralBattery {
	out := make([]platform.PeripheralBattery, 0, len(devices))
	for _, device := range devices {
		key := batteryDeviceKey(model.PeripheralBattery{HardwareID: device.HardwareID, Kind: device.Kind, Name: device.Name})
		if !device.Supported {
			if prev, ok := s.lastGood[key]; ok {
				device.Percent = prev.Percent
				device.Charging = prev.Charging
				device.Supported = true
				device.Source = prev.Source
				device.Freshness = "cached"
				device.Online = false
				if device.Connection == "" {
					device.Connection = prev.Connection
				}
			}
		}
		if device.Supported {
			s.lastGood[key] = model.PeripheralBattery{
				Kind:       device.Kind,
				Name:       device.Name,
				HardwareID: device.HardwareID,
				Protocol:   device.Protocol,
				Connection: device.Connection,
				Percent:    device.Percent,
				Charging:   device.Charging,
				Supported:  device.Supported,
				Source:     device.Source,
				Freshness:  device.Freshness,
				Online:     device.Online,
			}
		}
		out = append(out, device)
	}
	return out
}

func (s *Battery) Read(force bool) model.BatteryState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !force && !s.cachedAt.IsZero() && time.Since(s.cachedAt) < batteryCacheTTL {
		return s.cached
	}

	devices := s.mergeLastGood(platform.ReadPeripheralBatteries())
	state := model.BatteryState{
		Devices:   make([]model.PeripheralBattery, 0, len(devices)),
		UpdatedAt: time.Now(),
	}
	for _, device := range devices {
		state.Devices = append(state.Devices, model.PeripheralBattery{
			Kind:       device.Kind,
			Name:       device.Name,
			HardwareID: device.HardwareID,
			Protocol:   device.Protocol,
			Connection: device.Connection,
			Percent:    device.Percent,
			Charging:   device.Charging,
			Supported:  device.Supported,
			Source:     device.Source,
			Freshness:  device.Freshness,
			Online:     device.Online,
		})
	}
	s.cached = state
	s.cachedAt = state.UpdatedAt
	return state
}

func peripheralDriverPath(hardwareID string) string {
	return peripheralDriverPaths[strings.ToUpper(strings.TrimSpace(hardwareID))]
}

func (s *Battery) OpenDriver(hardwareID string) error {
	path := peripheralDriverPath(hardwareID)
	if path == "" {
		return errors.New(i18n.T("程序不存在"))
	}
	if _, err := os.Stat(path); err != nil {
		return errors.New(i18n.T("程序不存在"))
	}
	return platform.ShellExecute(0, "open", path, "", "", 1)
}
