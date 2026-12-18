package platform

import (
	"encoding/binary"
	"fmt"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type PeripheralBattery struct {
	Kind       string
	Name       string
	HardwareID string
	Protocol   string
	Connection string
	Percent    int
	Charging   bool
	Supported  bool
	Source     string
	Freshness  string
	Online     bool
}

type hidInterface struct {
	path        string
	devInst     uint32
	vendorID    uint16
	productID   uint16
	usagePage   uint16
	usage       uint16
	inputLen    int
	outputLen   int
	featureLen  int
	name        string
	container   string
	connection  string
	btBattery   int
	featureBatt int
}

type peripheralGroup struct {
	name            string
	vendorID        uint16
	productID       uint16
	hasKeyboard     bool
	hasMouse        bool
	path            string
	featureLen      int
	vendorPath      string
	vendorInputLen  int
	vendorOutputLen int
	conn            string
	btBattery       int
	featureBatt     int
}

type hidAttributes struct {
	size          uint32
	vendorID      uint16
	productID     uint16
	versionNumber uint16
}

type hidpCaps struct {
	usage                     uint16
	usagePage                 uint16
	inputReportByteLength     uint16
	outputReportByteLength    uint16
	featureReportByteLength   uint16
	reserved                  [17]uint16
	numberLinkCollectionNodes uint16
	numberInputButtonCaps     uint16
	numberInputValueCaps      uint16
	numberInputDataIndices    uint16
	numberOutputButtonCaps    uint16
	numberOutputValueCaps     uint16
	numberOutputDataIndices   uint16
	numberFeatureButtonCaps   uint16
	numberFeatureValueCaps    uint16
	numberFeatureDataIndices  uint16
}

type spDeviceInterfaceData struct {
	cbSize             uint32
	interfaceClassGUID syscall.GUID
	flags              uint32
	reserved           uintptr
}

type spDevInfoData struct {
	cbSize    uint32
	classGUID syscall.GUID
	devInst   uint32
	reserved  uintptr
}

type devPropKey struct {
	fmtid syscall.GUID
	pid   uint32
}

type lastInputInfo struct {
	cbSize uint32
	dwTime uint32
}

var (
	hidDLL        = syscall.NewLazyDLL("hid.dll")
	setupapiDLL   = syscall.NewLazyDLL("setupapi.dll")
	cfgmgr32DLL   = syscall.NewLazyDLL("cfgmgr32.dll")
	batteryUser32 = syscall.NewLazyDLL("user32.dll")

	procHidDGetHidGUID               = hidDLL.NewProc("HidD_GetHidGuid")
	procHidDGetAttributes            = hidDLL.NewProc("HidD_GetAttributes")
	procHidDGetPreparsedData         = hidDLL.NewProc("HidD_GetPreparsedData")
	procHidDFreePreparsedData        = hidDLL.NewProc("HidD_FreePreparsedData")
	procHidPGetCaps                  = hidDLL.NewProc("HidP_GetCaps")
	procHidDGetFeature               = hidDLL.NewProc("HidD_GetFeature")
	procHidDSetFeature               = hidDLL.NewProc("HidD_SetFeature")
	procSetupDiGetClassDevs          = setupapiDLL.NewProc("SetupDiGetClassDevsW")
	procSetupDiEnumInterfaces        = setupapiDLL.NewProc("SetupDiEnumDeviceInterfaces")
	procSetupDiGetInterfaceDetail    = setupapiDLL.NewProc("SetupDiGetDeviceInterfaceDetailW")
	procSetupDiDestroyDeviceInfoList = setupapiDLL.NewProc("SetupDiDestroyDeviceInfoList")
	procCMGetParent                  = cfgmgr32DLL.NewProc("CM_Get_Parent")
	procCMGetDevNodeProperty         = cfgmgr32DLL.NewProc("CM_Get_DevNode_PropertyW")

	procCreateEventW        = kernel32.NewProc("CreateEventW")
	procWaitForSingleObject = kernel32.NewProc("WaitForSingleObject")
	procGetOverlappedResult = kernel32.NewProc("GetOverlappedResult")
	procCancelIoEx          = kernel32.NewProc("CancelIoEx")
	procGetLastInputInfo    = batteryUser32.NewProc("GetLastInputInfo")
	procGetTickCount64      = kernel32.NewProc("GetTickCount64")
)

const (
	digcfPresent         = 0x02
	digcfDeviceInterface = 0x10

	devPropTypeByte   = 0x03
	devPropTypeInt16  = 0x04
	devPropTypeUint16 = 0x05
	devPropTypeInt32  = 0x06
	devPropTypeUint32 = 0x07

	hidUsagePageGenericDesktop = 0x01
	hidUsageKeyboard           = 0x06
	hidUsageMouse              = 0x02
	evisionUsagePage           = 0xFF1C
	evisionBatteryUsage        = 0x92

	evisionReportID    = 0x04
	evisionBatteryCmd  = 0x1A
	evisionBatteryArg  = 0x06
	evisionBudget      = 3 * time.Second
	evisionResendEvery = 600 * time.Millisecond
	inputIdleGate      = 150 * time.Millisecond

	connectionBluetooth = "bluetooth"
	connection24G       = "2.4g"
	connectionUSB       = "usb"
)

var (
	devPropKeyBusReportedDesc = devPropKey{
		fmtid: syscall.GUID{Data1: 0x540B947E, Data2: 0x8B40, Data3: 0x45BC, Data4: [8]byte{0xA8, 0xA2, 0x6A, 0x0B, 0x89, 0x4C, 0xBD, 0xA2}},
		pid:   4,
	}
	devPropKeyFriendlyName = devPropKey{
		fmtid: syscall.GUID{Data1: 0xA45C254E, Data2: 0xDF1C, Data3: 0x4EFD, Data4: [8]byte{0x80, 0x20, 0x67, 0xD1, 0x46, 0xA8, 0x50, 0xE0}},
		pid:   14,
	}
	devPropKeyContainerID = devPropKey{
		fmtid: syscall.GUID{Data1: 0x8C7ED206, Data2: 0x3F8A, Data3: 0x4827, Data4: [8]byte{0xB3, 0xAB, 0xAE, 0x9E, 0x1F, 0xAE, 0xFC, 0x6C}},
		pid:   2,
	}
	devPropKeyInstanceID = devPropKey{
		fmtid: syscall.GUID{Data1: 0x78C34FC8, Data2: 0x104A, Data3: 0x4ACA, Data4: [8]byte{0x9E, 0xA4, 0x52, 0x4D, 0x52, 0x99, 0x6E, 0x57}},
		pid:   256,
	}
	devPropKeyBluetoothBattery = devPropKey{
		fmtid: syscall.GUID{Data1: 0x104EA319, Data2: 0x6EE2, Data3: 0x4701, Data4: [8]byte{0xBD, 0x47, 0x8D, 0xDB, 0xF4, 0x25, 0xBB, 0xE5}},
		pid:   2,
	}
)

func ReadPeripheralBatteries() []PeripheralBattery {
	interfaces := enumerateHIDInterfaces()
	groups := make(map[string]*peripheralGroup)
	order := make([]string, 0, len(interfaces))
	for _, item := range interfaces {
		key := item.container
		if key == "" {
			key = fmt.Sprintf("%04x:%04x", item.vendorID, item.productID)
		}
		group := groups[key]
		if group == nil {
			group = &peripheralGroup{btBattery: -1, featureBatt: -1}
			groups[key] = group
			order = append(order, key)
		}
		group.add(item)
	}

	devices := make([]PeripheralBattery, 0, len(groups))
	for _, key := range order {
		group := groups[key]
		kind := group.kind()
		if kind == "" {
			continue
		}
		ref := &batteryDeviceRef{
			VendorID:        group.vendorID,
			ProductID:       group.productID,
			UsagePage:       hidUsagePageGenericDesktop,
			HardwareID:      group.hardwareID(),
			Path:            group.path,
			Name:            group.displayName(),
			DevInst:         0,
			FeatureLen:      group.featureLen,
			InputLen:        group.vendorInputLen,
			OutputLen:       group.vendorOutputLen,
			GenericPercent:  group.btBattery,
			GenericCharging: false,
		}
		if ref.GenericPercent < 0 {
			ref.GenericPercent = group.featureBatt
		}
		ref.VendorPath = group.vendorPath
		percent, charging, source := readBatteryViaProviders(ref)
		freshness, online := "unknown", false
		if percent >= 0 {
			freshness, online = "live", true
		}
		devices = append(devices, PeripheralBattery{
			Kind:       kind,
			Name:       group.displayName(),
			HardwareID: group.hardwareID(),
			Protocol:   group.protocol(),
			Connection: group.connection(),
			Percent:    percent,
			Charging:   charging,
			Supported:  percent >= 0,
			Source:     source,
			Freshness:  freshness,
			Online:     online,
		})
	}

	sort.SliceStable(devices, func(i, j int) bool {
		if devices[i].Kind != devices[j].Kind {
			return kindOrder(devices[i].Kind) < kindOrder(devices[j].Kind)
		}
		return devices[i].Name < devices[j].Name
	})
	return devices
}

func kindOrder(kind string) int {
	if kind == "keyboard" {
		return 0
	}
	return 1
}

func (g *peripheralGroup) add(item hidInterface) {
	if g.vendorID == 0 && g.productID == 0 {
		g.vendorID = item.vendorID
		g.productID = item.productID
	}
	if item.name != "" && (g.name == "" || (genericPeripheralName(g.name) && !genericPeripheralName(item.name))) {
		g.name = item.name
	}
	if item.usagePage == hidUsagePageGenericDesktop && item.usage == hidUsageKeyboard {
		g.hasKeyboard = true
		if g.path == "" && item.path != "" {
			g.path = item.path
			g.featureLen = item.featureLen
		}
	}
	if item.usagePage == hidUsagePageGenericDesktop && item.usage == hidUsageMouse {
		g.hasMouse = true
		if g.path == "" && item.path != "" {
			g.path = item.path
			g.featureLen = item.featureLen
		}
	}
	if item.usagePage == evisionUsagePage && item.usage == evisionBatteryUsage && item.path != "" {
		g.vendorPath = item.path
		g.vendorInputLen = item.inputLen
		g.vendorOutputLen = item.outputLen
	}
	if connectionRank(item.connection) > connectionRank(g.conn) {
		g.conn = item.connection
	}
	if item.btBattery >= 0 && (g.btBattery < 0 || item.btBattery > g.btBattery) {
		g.btBattery = item.btBattery
	}
	if item.featureBatt >= 0 && g.featureBatt < 0 {
		g.featureBatt = item.featureBatt
	}
}

func connectionRank(connection string) int {
	switch connection {
	case connectionBluetooth:
		return 3
	case connection24G:
		return 2
	case connectionUSB:
		return 1
	}
	return 0
}

var wireless24GDevices = map[string]struct{}{
	"25A7:2420": {}, // ROYALAXE Y98 2.4G 接收器
	"35BB:D00B": {}, // HECATE G5M Pro 2.4G 接收器
}

func (g *peripheralGroup) connection() string {
	if g.btBattery >= 0 {
		return connectionBluetooth
	}
	if g.conn == connectionUSB {
		if _, ok := wireless24GDevices[g.hardwareID()]; ok {
			return connection24G
		}
	}
	return g.conn
}

func (g *peripheralGroup) hardwareID() string {
	if g.vendorID == 0 && g.productID == 0 {
		return ""
	}
	return fmt.Sprintf("%04X:%04X", g.vendorID, g.productID)
}

func (g *peripheralGroup) protocol() string {
	if g.btBattery >= 0 {
		return "Bluetooth"
	}
	if g.vendorPath != "" {
		return "EVision"
	}
	if g.vendorID == 0x25a7 && g.productID == 0x2420 {
		return "ROYALAXE"
	}
	if isFeatureBatteryDevice(g.vendorID, g.productID) {
		return "HID Feature"
	}
	return "HID"
}

func (g *peripheralGroup) kind() string {
	if g.vendorPath != "" && g.hasMouse {
		return "mouse"
	}
	if g.hasKeyboard {
		return "keyboard"
	}
	if g.hasMouse {
		return "mouse"
	}
	return ""
}

func (g *peripheralGroup) displayName() string {
	if g.vendorID == 0x25a7 && g.productID == 0x2420 && g.hasKeyboard {
		return "ROYALAXE Y98"
	}
	if genericPeripheralName(g.name) {
		return ""
	}
	return g.name
}

func genericPeripheralName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return true
	}
	return lower == "keyboard" ||
		lower == "mouse" ||
		lower == "hidclass" ||
		lower == "usb" ||
		lower == "usb device" ||
		strings.HasPrefix(lower, "hid") ||
		strings.HasPrefix(lower, "usb ") ||
		strings.HasPrefix(name, "符合") ||
		strings.HasPrefix(name, "USB ")
}

func enumerateHIDInterfaces() []hidInterface {
	var hidGUID syscall.GUID
	procHidDGetHidGUID.Call(uintptr(unsafe.Pointer(&hidGUID)))

	set, _, _ := procSetupDiGetClassDevs.Call(uintptr(unsafe.Pointer(&hidGUID)), 0, 0, digcfPresent|digcfDeviceInterface)
	if set == 0 || set == uintptr(syscall.InvalidHandle) {
		return nil
	}
	defer procSetupDiDestroyDeviceInfoList.Call(set)

	var out []hidInterface
	for index := 0; ; index++ {
		var interfaceData spDeviceInterfaceData
		interfaceData.cbSize = uint32(unsafe.Sizeof(interfaceData))
		ok, _, _ := procSetupDiEnumInterfaces.Call(set, 0, uintptr(unsafe.Pointer(&hidGUID)), uintptr(index), uintptr(unsafe.Pointer(&interfaceData)))
		if ok == 0 {
			break
		}

		var devInfo spDevInfoData
		devInfo.cbSize = uint32(unsafe.Sizeof(devInfo))
		var required uint32
		procSetupDiGetInterfaceDetail.Call(set, uintptr(unsafe.Pointer(&interfaceData)), 0, 0, uintptr(unsafe.Pointer(&required)), uintptr(unsafe.Pointer(&devInfo)))
		if required < 16 {
			continue
		}
		detail := make([]byte, required)
		detailSize := uint32(6)
		if unsafe.Sizeof(uintptr(0)) == 8 {
			detailSize = 8
		}
		*(*uint32)(unsafe.Pointer(&detail[0])) = detailSize
		ok, _, _ = procSetupDiGetInterfaceDetail.Call(
			set,
			uintptr(unsafe.Pointer(&interfaceData)),
			uintptr(unsafe.Pointer(&detail[0])),
			uintptr(required),
			uintptr(unsafe.Pointer(&required)),
			uintptr(unsafe.Pointer(&devInfo)),
		)
		if ok == 0 {
			continue
		}
		path := utf16PtrToString((*uint16)(unsafe.Pointer(&detail[4])))

		item := hidInterface{
			path:        path,
			devInst:     devInfo.devInst,
			name:        deviceName(devInfo.devInst),
			container:   deviceContainer(devInfo.devInst),
			connection:  deviceConnection(devInfo.devInst, path),
			btBattery:   deviceBattery(devInfo.devInst),
			featureBatt: -1,
		}
		if !readHIDCaps(path, &item) {
			continue
		}
		if isFeatureBatteryDevice(item.vendorID, item.productID) &&
			item.usagePage == hidUsagePageGenericDesktop &&
			item.usage == hidUsageKeyboard &&
			item.featureLen > 2 {
			item.featureBatt = readKeyboardFeatureBattery(path, item.featureLen)
		}
		out = append(out, item)
	}
	return out
}

func readHIDCaps(path string, item *hidInterface) bool {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	handle, err := syscall.CreateFile(name, 0, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(handle)

	var attributes hidAttributes
	attributes.size = uint32(unsafe.Sizeof(attributes))
	ok, _, _ := procHidDGetAttributes.Call(uintptr(handle), uintptr(unsafe.Pointer(&attributes)))
	if ok == 0 {
		return false
	}
	item.vendorID = attributes.vendorID
	item.productID = attributes.productID

	var preparsed uintptr
	ok, _, _ = procHidDGetPreparsedData.Call(uintptr(handle), uintptr(unsafe.Pointer(&preparsed)))
	if ok == 0 || preparsed == 0 {
		return true
	}
	defer procHidDFreePreparsedData.Call(preparsed)

	var caps hidpCaps
	ok, _, _ = procHidPGetCaps.Call(preparsed, uintptr(unsafe.Pointer(&caps)))
	if ok == 0 {
		return true
	}
	item.usagePage = caps.usagePage
	item.usage = caps.usage
	item.inputLen = int(caps.inputReportByteLength)
	item.outputLen = int(caps.outputReportByteLength)
	item.featureLen = int(caps.featureReportByteLength)
	return true
}

var featureBatteryDevices = map[uint32]struct{}{
	0x25A72301: {},
	0x25A72302: {},
	0x25A72303: {},
	0x25A72420: {},
}

func isFeatureBatteryDevice(vendorID, productID uint16) bool {
	_, ok := featureBatteryDevices[uint32(vendorID)<<16|uint32(productID)]
	return ok
}

func featureBatteryLevel(buf []byte) int {
	if len(buf) < 3 {
		return -1
	}
	hasStatus := false
	for _, value := range buf[3:] {
		if value != 0 {
			hasStatus = true
			break
		}
	}
	if (buf[1] == 0 || buf[1] == 1 || buf[1] == 0x83) && buf[2] <= 100 && (buf[2] > 0 || hasStatus) {
		return int(buf[2])
	}
	if (buf[0] == 0 || buf[0] == 0x83) && buf[1] <= 100 && (buf[1] > 0 || hasStatus) {
		return int(buf[1])
	}
	return -1
}

func readFeatureLevel(handle syscall.Handle, size int) int {
	for i := 0; i < 3; i++ {
		if i > 0 {
			time.Sleep(60 * time.Millisecond)
		}
		buf := make([]byte, size)
		ok, _, _ := procHidDGetFeature.Call(uintptr(handle), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if ok == 0 {
			continue
		}
		if level := featureBatteryLevel(buf); level >= 0 {
			return level
		}
	}
	return -1
}

func readKeyboardFeatureBattery(path string, featureLen int) int {
	if featureLen < 3 || featureLen > 512 {
		return -1
	}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return -1
	}
	handle, err := syscall.CreateFile(name, 0, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return -1
	}
	defer syscall.CloseHandle(handle)
	return readFeatureLevel(handle, featureLen)
}

func deviceName(devInst uint32) string {
	firstNonGeneric := ""
	firstAvailable := ""
	for inst, depth := devInst, 0; inst != 0 && depth < 10; depth++ {
		if name := deviceStringProperty(inst, devPropKeyBusReportedDesc); name != "" {
			if firstAvailable == "" {
				firstAvailable = name
			}
			if !genericPeripheralName(name) {
				if isUSBCompositeInstance(deviceStringProperty(inst, devPropKeyInstanceID)) {
					return name
				}
				if firstNonGeneric == "" {
					firstNonGeneric = name
				}
			}
		}
		if depth == 0 {
			if friendly := deviceStringProperty(inst, devPropKeyFriendlyName); friendly != "" {
				if firstAvailable == "" {
					firstAvailable = friendly
				}
				if !genericPeripheralName(friendly) && firstNonGeneric == "" {
					firstNonGeneric = friendly
				}
			}
		}
		var parent uint32
		ok, _, _ := procCMGetParent.Call(uintptr(unsafe.Pointer(&parent)), uintptr(inst), 0)
		if ok != 0 || parent == 0 {
			break
		}
		inst = parent
	}
	if firstNonGeneric != "" {
		return firstNonGeneric
	}
	return firstAvailable
}

func isUSBCompositeInstance(instanceID string) bool {
	upper := strings.ToUpper(strings.TrimSpace(instanceID))
	return strings.HasPrefix(upper, `USB\VID_`) && !strings.Contains(upper, "&MI_")
}

func deviceContainer(devInst uint32) string {
	buf, _ := deviceProperty(devInst, devPropKeyContainerID)
	if len(buf) < 16 {
		return ""
	}
	guid := (*syscall.GUID)(unsafe.Pointer(&buf[0]))
	if guid.Data1 == 0 && guid.Data2 == 0 && guid.Data3 == 0 && guid.Data4 == [8]byte{} {
		return ""
	}
	return fmt.Sprintf("%08X-%04X-%04X-%02X%02X-%02X%02X%02X%02X%02X%02X",
		guid.Data1, guid.Data2, guid.Data3,
		guid.Data4[0], guid.Data4[1], guid.Data4[2], guid.Data4[3],
		guid.Data4[4], guid.Data4[5], guid.Data4[6], guid.Data4[7])
}

func deviceBattery(devInst uint32) int {
	for inst, depth := devInst, 0; inst != 0 && depth < 8; depth++ {
		if buf, typ := deviceProperty(inst, devPropKeyBluetoothBattery); len(buf) > 0 {
			if percent := parseBatteryValue(typ, buf); percent >= 0 {
				return percent
			}
		}
		var parent uint32
		ok, _, _ := procCMGetParent.Call(uintptr(unsafe.Pointer(&parent)), uintptr(inst), 0)
		if ok != 0 || parent == 0 {
			break
		}
		inst = parent
	}
	return -1
}

func deviceConnection(devInst uint32, path string) string {
	upperPath := strings.ToUpper(path)
	if strings.Contains(upperPath, "#00001124-") || strings.Contains(upperPath, "#00001812-") {
		return connectionBluetooth
	}
	usb := false
	wireless24G := false
	for inst, depth := devInst, 0; inst != 0 && depth < 10; depth++ {
		instanceID := deviceStringProperty(inst, devPropKeyInstanceID)
		if isBluetoothInstanceID(instanceID) {
			return connectionBluetooth
		}
		if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(instanceID)), `USB\`) {
			usb = true
		}
		if is24GDeviceName(deviceStringProperty(inst, devPropKeyBusReportedDesc)) ||
			is24GDeviceName(deviceStringProperty(inst, devPropKeyFriendlyName)) {
			wireless24G = true
		}
		var parent uint32
		ok, _, _ := procCMGetParent.Call(uintptr(unsafe.Pointer(&parent)), uintptr(inst), 0)
		if ok != 0 || parent == 0 {
			break
		}
		inst = parent
	}
	if usb {
		if wireless24G {
			return connection24G
		}
		return connectionUSB
	}
	return ""
}

func isBluetoothInstanceID(instanceID string) bool {
	upper := strings.ToUpper(strings.TrimSpace(instanceID))
	if upper == "" {
		return false
	}
	return strings.HasPrefix(upper, `BTHENUM\`) ||
		strings.HasPrefix(upper, `BTHLE\`) ||
		strings.HasPrefix(upper, `BTHLEDEVICE\`) ||
		strings.HasPrefix(upper, `BTH\`) ||
		strings.Contains(upper, `{00001124-0000-1000-8000-00805F9B34FB}`) ||
		strings.Contains(upper, `{00001812-0000-1000-8000-00805F9B34FB}`)
}

func is24GDeviceName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return false
	}
	for _, keyword := range []string{"2.4g", "2.4 g", "wireless", "receiver", "无线"} {
		if strings.Contains(lower, keyword) {
			return true
		}
	}
	return false
}

func deviceStringProperty(devInst uint32, key devPropKey) string {
	buf, _ := deviceProperty(devInst, key)
	if len(buf) < 2 {
		return ""
	}
	return utf16BytesToString(buf)
}

func deviceProperty(devInst uint32, key devPropKey) ([]byte, uint32) {
	var propType uint32
	var size uint32
	procCMGetDevNodeProperty.Call(
		uintptr(devInst),
		uintptr(unsafe.Pointer(&key)),
		uintptr(unsafe.Pointer(&propType)),
		0,
		uintptr(unsafe.Pointer(&size)),
		0,
	)
	if size == 0 || size > 4096 {
		return nil, 0
	}
	buf := make([]byte, size)
	ok, _, _ := procCMGetDevNodeProperty.Call(
		uintptr(devInst),
		uintptr(unsafe.Pointer(&key)),
		uintptr(unsafe.Pointer(&propType)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
		0,
	)
	if ok != 0 {
		return nil, 0
	}
	if size < uint32(len(buf)) {
		buf = buf[:size]
	}
	return buf, propType
}

func parseBatteryValue(propType uint32, buf []byte) int {
	value := -1
	switch propType {
	case devPropTypeByte:
		if len(buf) >= 1 {
			value = int(buf[0])
		}
	case devPropTypeInt16, devPropTypeUint16:
		if len(buf) >= 2 {
			value = int(int16(binary.LittleEndian.Uint16(buf)))
		}
	case devPropTypeInt32, devPropTypeUint32:
		if len(buf) >= 4 {
			value = int(int32(binary.LittleEndian.Uint32(buf)))
		}
	}
	if value < 0 || value > 100 {
		return -1
	}
	return value
}

func utf16BytesToString(buf []byte) string {
	if len(buf) < 2 {
		return ""
	}
	text := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[0])), len(buf)/2)
	return strings.TrimSpace(syscall.UTF16ToString(text))
}

func utf16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	length := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), length*2)) != 0 {
		length++
	}
	return syscall.UTF16ToString(unsafe.Slice(p, length))
}

func queryEvisionBattery(path string, inputLen, outputLen int) (int, bool) {
	if outputLen < 5 {
		outputLen = 64
	}
	if inputLen < 10 {
		inputLen = 64
	}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return -1, false
	}
	handle, err := syscall.CreateFile(
		name,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil,
		syscall.OPEN_EXISTING,
		syscall.FILE_FLAG_OVERLAPPED,
		0,
	)
	if err != nil {
		return -1, false
	}
	defer syscall.CloseHandle(handle)

	deadline := time.Now().Add(evisionBudget)
	var lastSend time.Time
	for time.Now().Before(deadline) {
		if lastSend.IsZero() || time.Since(lastSend) >= evisionResendEvery {
			if systemInputIdle() >= inputIdleGate {
				frame := make([]byte, outputLen)
				frame[0] = evisionReportID
				frame[3] = evisionBatteryCmd
				frame[4] = evisionBatteryArg
				frame[1] = checksumLo(frame)
				writeHIDOverlapped(handle, frame, 300*time.Millisecond)
				lastSend = time.Now()
			}
		}
		report, ok := readHIDOverlapped(handle, inputLen, 400*time.Millisecond)
		if !ok || len(report) < 10 {
			continue
		}
		if report[0] != evisionReportID || report[3] != evisionBatteryCmd {
			continue
		}
		percent := int(report[8])
		if percent < 0 || percent > 100 {
			continue
		}
		return percent, report[9] == 1 || report[9] == 2
	}
	return -1, false
}

func checksumLo(frame []byte) byte {
	var sum byte
	for _, value := range frame[3:] {
		sum += value
	}
	return sum
}

func writeHIDOverlapped(handle syscall.Handle, data []byte, timeout time.Duration) bool {
	event, _, _ := procCreateEventW.Call(0, 1, 0, 0)
	if event == 0 {
		return false
	}
	defer syscall.CloseHandle(syscall.Handle(event))

	var overlapped syscall.Overlapped
	overlapped.HEvent = syscall.Handle(event)
	var written uint32
	err := syscall.WriteFile(handle, data, &written, &overlapped)
	if err == nil {
		return true
	}
	if err != syscall.ERROR_IO_PENDING {
		return false
	}
	result, _, _ := procWaitForSingleObject.Call(event, uintptr(timeout/time.Millisecond))
	if result != 0 {
		procCancelIoEx.Call(uintptr(handle), uintptr(unsafe.Pointer(&overlapped)))
		var transferred uint32
		procGetOverlappedResult.Call(uintptr(handle), uintptr(unsafe.Pointer(&overlapped)), uintptr(unsafe.Pointer(&transferred)), 1)
		return false
	}
	var transferred uint32
	ok, _, _ := procGetOverlappedResult.Call(uintptr(handle), uintptr(unsafe.Pointer(&overlapped)), uintptr(unsafe.Pointer(&transferred)), 1)
	return ok != 0
}

func readHIDOverlapped(handle syscall.Handle, size int, timeout time.Duration) ([]byte, bool) {
	event, _, _ := procCreateEventW.Call(0, 1, 0, 0)
	if event == 0 {
		return nil, false
	}
	defer syscall.CloseHandle(syscall.Handle(event))

	buf := make([]byte, size)
	var overlapped syscall.Overlapped
	overlapped.HEvent = syscall.Handle(event)
	var read uint32
	err := syscall.ReadFile(handle, buf, &read, &overlapped)
	if err == nil {
		if read == 0 {
			return nil, false
		}
		return buf[:read], true
	}
	if err != syscall.ERROR_IO_PENDING {
		return nil, false
	}
	result, _, _ := procWaitForSingleObject.Call(event, uintptr(timeout/time.Millisecond))
	if result != 0 {
		procCancelIoEx.Call(uintptr(handle), uintptr(unsafe.Pointer(&overlapped)))
		var transferred uint32
		procGetOverlappedResult.Call(uintptr(handle), uintptr(unsafe.Pointer(&overlapped)), uintptr(unsafe.Pointer(&transferred)), 1)
		return nil, false
	}
	var transferred uint32
	ok, _, _ := procGetOverlappedResult.Call(uintptr(handle), uintptr(unsafe.Pointer(&overlapped)), uintptr(unsafe.Pointer(&transferred)), 1)
	if ok == 0 || transferred == 0 {
		return nil, false
	}
	return buf[:transferred], true
}

func systemInputIdle() time.Duration {
	info := lastInputInfo{cbSize: uint32(unsafe.Sizeof(lastInputInfo{}))}
	ok, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return time.Hour
	}
	tick, _, _ := procGetTickCount64.Call()
	idle := uint32(uint64(tick) - uint64(info.dwTime))
	return time.Duration(idle) * time.Millisecond
}

func readFeatureByte(path string, featureLen, offset int) int {
	if path == "" || featureLen < 3 || offset < 0 || offset >= featureLen {
		return -1
	}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return -1
	}
	handle, err := syscall.CreateFile(name, 0, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return -1
	}
	defer syscall.CloseHandle(handle)
	buf := make([]byte, featureLen)
	ok, _, _ := procHidDGetFeature.Call(uintptr(handle), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if ok == 0 {
		return -1
	}
	return int(buf[offset])
}
