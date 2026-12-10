package platform

import "testing"

func TestFeatureBatteryDevices(t *testing.T) {
	if !isFeatureBatteryDevice(0x25a7, 0x2420) {
		t.Fatal("0x25a7:0x2420 should use the HID feature battery reader")
	}
	if !isFeatureBatteryDevice(0x25a7, 0x2301) {
		t.Fatal("0x25a7:0x2301 should keep the HID feature battery reader")
	}
}

func TestFeatureBatteryLevel(t *testing.T) {
	cases := []struct {
		name string
		buf  []byte
		want int
	}{
		{"empty report", make([]byte, 65), -1},
		{"vendor report", []byte{0, 0, 66, 0, 1}, 66},
		{"vendor report with sequence", []byte{0, 1, 66, 0, 1}, 66},
		{"query reply", []byte{0, 0x83, 55, 0, 1}, 55},
		{"payload reply", []byte{0x83, 44, 0, 0, 1}, 44},
	}
	for _, tc := range cases {
		if got := featureBatteryLevel(tc.buf); got != tc.want {
			t.Fatalf("%s: featureBatteryLevel = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestPeripheralGroupHardwareInfo(t *testing.T) {
	group := &peripheralGroup{btBattery: -1, featureBatt: -1}
	group.add(hidInterface{
		name:        "2.4G Wireless Device",
		vendorID:    0x25a7,
		productID:   0x2420,
		usagePage:   hidUsagePageGenericDesktop,
		usage:       hidUsageKeyboard,
		btBattery:   -1,
		featureBatt: -1,
	})
	if got := group.hardwareID(); got != "25A7:2420" {
		t.Fatalf("hardwareID = %q, want 25A7:2420", got)
	}
	if got := group.displayName(); got != "ROYALAXE Y98" {
		t.Fatalf("displayName = %q, want ROYALAXE Y98", got)
	}
	if got := group.protocol(); got != "ROYALAXE" {
		t.Fatalf("protocol = %q, want ROYALAXE", got)
	}
	group.btBattery = 80
	if got := group.protocol(); got != "Bluetooth" {
		t.Fatalf("protocol = %q, want Bluetooth", got)
	}
}
