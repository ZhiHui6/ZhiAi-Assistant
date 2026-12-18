package model

import "time"

type PeripheralBattery struct {
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	HardwareID string `json:"hardwareId"`
	Protocol   string `json:"protocol"`
	Connection string `json:"connection"`
	Percent    int    `json:"percent"`
	Charging   bool   `json:"charging"`
	Supported  bool   `json:"supported"`
	Source     string `json:"source"`
	Freshness  string `json:"freshness"`
	Online     bool   `json:"online"`
}

type BatteryState struct {
	Devices   []PeripheralBattery `json:"devices"`
	UpdatedAt time.Time           `json:"updatedAt"`
}
