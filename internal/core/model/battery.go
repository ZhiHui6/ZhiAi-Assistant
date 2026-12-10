package model

import "time"

type PeripheralBattery struct {
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	HardwareID string `json:"hardwareId"`
	Protocol   string `json:"protocol"`
	Percent    int    `json:"percent"`
	Charging   bool   `json:"charging"`
	Supported  bool   `json:"supported"`
}

type BatteryState struct {
	Devices   []PeripheralBattery `json:"devices"`
	UpdatedAt time.Time           `json:"updatedAt"`
}
