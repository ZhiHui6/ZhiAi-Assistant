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

func TestPeripheralGroupConnection(t *testing.T) {
	group := &peripheralGroup{btBattery: -1, featureBatt: -1}
	group.add(hidInterface{connection: connectionUSB, btBattery: -1, featureBatt: -1})
	if got := group.connection(); got != connectionUSB {
		t.Fatalf("connection = %q, want %q", got, connectionUSB)
	}
	group.add(hidInterface{connection: connection24G, btBattery: -1, featureBatt: -1})
	if got := group.connection(); got != connection24G {
		t.Fatalf("connection = %q, want %q", got, connection24G)
	}
	group.add(hidInterface{connection: connectionUSB, btBattery: 80, featureBatt: -1})
	if got := group.connection(); got != connectionBluetooth {
		t.Fatalf("connection = %q, want %q", got, connectionBluetooth)
	}
}

func TestKnownWireless24GReceiverConnection(t *testing.T) {
	group := &peripheralGroup{vendorID: 0x35BB, productID: 0xD00B, conn: connectionUSB, btBattery: -1, featureBatt: -1}
	if got := group.connection(); got != connection24G {
		t.Fatalf("connection = %q, want %q", got, connection24G)
	}
	group = &peripheralGroup{vendorID: 0x25A7, productID: 0x2420, conn: connectionUSB, btBattery: -1, featureBatt: -1}
	if got := group.connection(); got != connection24G {
		t.Fatalf("connection = %q, want %q", got, connection24G)
	}
	group = &peripheralGroup{vendorID: 0x1234, productID: 0x5678, conn: connectionUSB, btBattery: -1, featureBatt: -1}
	if got := group.connection(); got != connectionUSB {
		t.Fatalf("connection = %q, want %q", got, connectionUSB)
	}
}

func TestConnectionDetectionHelpers(t *testing.T) {
	for _, id := range []string{
		`BTHENUM\{00001124-0000-1000-8000-00805f9b34fb}_VID&0002046d_PID&b023\7&1a2b3c4d&0&0000046db023_C00000000`,
		`BTHLE\DEV_001122AABBCC\8&2f1a2b3c&0&001122AABBCC`,
		`BTHLEDEVICE\{00001812-0000-1000-8000-00805f9b34fb}_DEV_001122AABBCC\9`,
	} {
		if !isBluetoothInstanceID(id) {
			t.Fatalf("isBluetoothInstanceID(%q) = false, want true", id)
		}
	}
	if isBluetoothInstanceID(`USB\VID_25A7&PID_2420\5&1234&0&1`) {
		t.Fatal("USB instance ID must not be treated as Bluetooth")
	}

	for _, name := range []string{"2.4G Wireless Device", "2.4GHz Receiver", "USB Receiver", "无线键盘"} {
		if !is24GDeviceName(name) {
			t.Fatalf("is24GDeviceName(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"USB Composite Device", "ROYALAXE Y98", ""} {
		if is24GDeviceName(name) {
			t.Fatalf("is24GDeviceName(%q) = true, want false", name)
		}
	}
}
