package win32

import "unsafe"

const (
	WCA_ACCENT_POLICY = 19

	ACCENT_DISABLED          = 0
	ACCENT_ENABLE_BLURBEHIND = 3

	// backdropBuildThreshold 是 Windows 11 22H2 的构建号，从该版本起透明由系统背景类型接管。
	backdropBuildThreshold = 22621
)

type accentPolicy struct {
	AccentState   int32
	AccentFlags   int32
	GradientColor uint32
	AnimationID   int32
}

type windowCompositionAttributeData struct {
	Attribute  int32
	Data       uintptr
	SizeOfData uint32
}

// SetWindowBlur 开关整窗 DWM 磨砂。Win11 22H2 起由系统背景类型控制，此处不做处理。
func SetWindowBlur(hwnd uintptr, enabled bool) {
	if backdropSupported() {
		return
	}
	state := int32(ACCENT_DISABLED)
	if enabled {
		state = ACCENT_ENABLE_BLURBEHIND
	}
	policy := accentPolicy{AccentState: state}
	data := windowCompositionAttributeData{
		Attribute:  WCA_ACCENT_POLICY,
		Data:       uintptr(unsafe.Pointer(&policy)),
		SizeOfData: uint32(unsafe.Sizeof(policy)),
	}
	procSetWindowCompositionAttribute.Call(hwnd, uintptr(unsafe.Pointer(&data)))
}

type osVersionInfoW struct {
	Size         uint32
	MajorVersion uint32
	MinorVersion uint32
	BuildNumber  uint32
	PlatformID   uint32
	CSDVersion   [128]uint16
}

// backdropSupported 判断系统是否使用 DWM 背景类型；取不到版本时按新系统处理，避免误开磨砂。
func backdropSupported() bool {
	var v osVersionInfoW
	v.Size = uint32(unsafe.Sizeof(v))
	if r, _, _ := procRtlGetVersion.Call(uintptr(unsafe.Pointer(&v))); r != 0 {
		return true
	}
	if v.MajorVersion != 10 {
		return v.MajorVersion > 10
	}
	return v.BuildNumber >= backdropBuildThreshold
}
