package main

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
)

var (
	procGetWindowLongPtrW = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW = user32.NewProc("SetWindowLongPtrW")
	procSetWindowPos      = user32.NewProc("SetWindowPos")
	procShowWindow        = user32.NewProc("ShowWindow")
	procIsZoomed          = user32.NewProc("IsZoomed")
	procGetWindowRect     = user32.NewProc("GetWindowRect")
	procCallWindowProcW   = user32.NewProc("CallWindowProcW")
	procSendMessageW      = user32.NewProc("SendMessageW")
	procPostMessageW      = user32.NewProc("PostMessageW")
	procReleaseCapture    = user32.NewProc("ReleaseCapture")
	procSetFocus          = user32.NewProc("SetFocus")
	procLoadImageW        = user32.NewProc("LoadImageW")
	procGetDpiForWindow   = user32.NewProc("GetDpiForWindow")
	procDrawIconEx        = user32.NewProc("DrawIconEx")
	procGetIconInfo       = user32.NewProc("GetIconInfo")
	procDestroyIcon       = user32.NewProc("DestroyIcon")
	procOpenClipboard     = user32.NewProc("OpenClipboard")
	procCloseClipboard    = user32.NewProc("CloseClipboard")
	procGetClipboardData  = user32.NewProc("GetClipboardData")
	procIsClipboardFormat = user32.NewProc("IsClipboardFormatAvailable")
	procGetDC             = user32.NewProc("GetDC")
	procReleaseDC         = user32.NewProc("ReleaseDC")
	procSetCursor         = user32.NewProc("SetCursor")
	procLoadCursorW       = user32.NewProc("LoadCursorW")

	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
	procGetObjectW         = gdi32.NewProc("GetObjectW")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")

	procSHGetFileInfoW       = shell32.NewProc("SHGetFileInfoW")
	procSHBrowseForFolderW   = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW = shell32.NewProc("SHGetPathFromIDListW")
	procShellExecuteW        = shell32.NewProc("ShellExecuteW")
	procDragQueryFileW       = shell32.NewProc("DragQueryFileW")
	procDragFinish           = shell32.NewProc("DragFinish")

	procGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")
	procCoTaskMemFree    = kernel32.NewProc("CoTaskMemFree")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	procMessageBoxW      = user32.NewProc("MessageBoxW")
)

/* ---------- 消息 / 标志常量 ---------- */
const (
	wmDestroy     = 0x0002
	wmClose       = 0x0010
	wmSetIcon     = 0x0080
	wmNCLButtonDown = 0x00A1
	wmNCHitTest   = 0x0084
	wmGetMinMaxInfo = 0x0024
	wmGetTextLength = 0x000E
	wmGetText     = 0x000D
	wmApp         = 0x8000

	htClient    = 1
	htCaption   = 2
	htLeft      = 10
	htRight     = 11
	htTop       = 12
	htTopLeft   = 13
	htTopRight  = 14
	htBottom    = 15
	htBottomLeft = 16
	htBottomRight = 17

	gwlStyle   = -16
	gwlExStyle = -20

	wsCaption    = 0x00C00000
	wsThickFrame = 0x00040000
	wsSysMenu    = 0x00080000
	wsMinimizeBox = 0x00020000
	wsMaximizeBox = 0x00010000
	wsPopup      = 0x80000000

	wsExAppWindow = 0x00040000

	swMinimize = 6
	swMaximize = 3
	swRestore  = 9

	swpNoZOrder    = 0x0004
	swpNoActivate  = 0x0010
	swpFrameChanged = 0x0020
	swpNoMove      = 0x0002

	icOn = 0
	imageIcon = 1
	lrLoadFromFile = 0x00000010
	lrDefaultSize  = 0x00000040

	diNormal = 0x0003
	dibRGBColors = 0
	biRGB = 0

	shgfiIcon      = 0x000000100
	shgfiLargeIcon = 0x000000000

	bifReturnOnlyFSDirs = 0x00000001
	bifNewDialogStyle   = 0x00000040

	ofnReadOnly      = 0x00000001
	ofnOverwritePrompt = 0x00000002
	ofnNoChangeDir   = 0x00000008
	ofnAllowMultiSelect = 0x00000200
	ofnExplorer      = 0x00080000
	ofnFileMustExist = 0x00001000
	ofnPathMustExist = 0x00000800

	cfHDrop       = 15
	cfUnicodeText = 13

	idcArrow = 32512
)

type point struct{ X, Y int32 }

type rect struct{ Left, Top, Right, Bottom int32 }

type minMaxInfo struct {
	PtReserved     point
	PtMaxSize      point
	PtMaxPosition  point
	PtMinTrackSize point
	PtMaxTrackSize point
}

type bitmap struct {
	BmType       int32
	BmWidth      int32
	BmHeight     int32
	BmWidthBytes int32
	BmPlanes     uint16
	BmBitsPixel  uint16
	BmBits       uintptr
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type iconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

type shFileInfoW struct {
	HIcon         uintptr
	IIcon         int32
	DwAttributes  uint32
	SzDisplayName [260]uint16
	SzTypeName    [80]uint16
}

type browseInfoW struct {
	HwndOwner      uintptr
	PidlRoot       uintptr
	PszDisplayName *uint16
	LpszTitle      *uint16
	UlFlags        uint32
	Lpfn           uintptr
	LParam         uintptr
	IImage         int32
}

type openFileNameW struct {
	LStructSize       uint32
	HwndOwner         uintptr
	HInstance         uintptr
	LpstrFilter       *uint16
	LpstrCustomFilter *uint16
	NMaxCustFilter    uint32
	NFilterIndex      uint32
	LpstrFile         *uint16
	NMaxFile          uint32
	LpstrFileTitle    *uint16
	NMaxFileTitle     uint32
	LpstrInitialDir   *uint16
	LpstrTitle        *uint16
	Flags             uint32
	NFileOffset       uint16
	NFileExtension    uint16
	LpstrDefExt       *uint16
	LCustData         uintptr
	LpfnHook          uintptr
	LpTemplateName    *uint16
	PvReserved        uintptr
	DwReserved        uint32
	FlagsEx           uint32
}

/* ---------- 小工具 ---------- */
func utf16Ptr(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

func utf16SliceToString(buf []uint16) string {
	for i, c := range buf {
		if c == 0 {
			return string(utf16Decode(buf[:i]))
		}
	}
	return string(utf16Decode(buf))
}

func utf16Decode(b []uint16) []rune {
	out := make([]rune, 0, len(b))
	for i := 0; i < len(b); i++ {
		c := rune(b[i])
		if c >= 0xD800 && c <= 0xDBFF && i+1 < len(b) {
			r := rune(b[i+1])
			if r >= 0xDC00 && r <= 0xDFFF {
				out = append(out, ((c-0xD800)<<10|(r-0xDC00))+0x10000)
				i++
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

func getWindowLong(hwnd uintptr, index int32) uintptr {
	v, _, _ := procGetWindowLongPtrW.Call(hwnd, uintptr(index))
	return v
}

func setWindowLong(hwnd uintptr, index int32, val uintptr) uintptr {
	v, _, _ := procSetWindowLongPtrW.Call(hwnd, uintptr(index), val)
	return v
}

func getWindowRect(hwnd uintptr) rect {
	var r rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r
}

func dpiScale(hwnd uintptr) float64 {
	dpi, _, _ := procGetDpiForWindow.Call(hwnd)
	if dpi == 0 {
		return 1
	}
	return float64(dpi) / 96.0
}

/* ShellExecuteW 包装 */
func shellExecute(verb, file, params, dir string, show int32) error {
	verbP, fileP, paramsP, dirP := (*uint16)(nil), utf16Ptr(file), (*uint16)(nil), (*uint16)(nil)
	if verb != "" {
		verbP = utf16Ptr(verb)
	}
	if params != "" {
		paramsP = utf16Ptr(params)
	}
	if dir != "" {
		dirP = utf16Ptr(dir)
	}
	r, _, err := procShellExecuteW.Call(0,
		uintptr(unsafe.Pointer(verbP)),
		uintptr(unsafe.Pointer(fileP)),
		uintptr(unsafe.Pointer(paramsP)),
		uintptr(unsafe.Pointer(dirP)),
		uintptr(show))
	if r <= 32 {
		return &osError{msg: "ShellExecute 失败，代码 " + itoa(int(r)), cause: err}
	}
	return nil
}

type osError struct {
	msg   string
	cause error
}

func (e *osError) Error() string { return e.msg }

func itoa(v int) string {	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

/* 简单消息框（WebView2 缺失等致命错误用） */
func msgBox(title, text string) {
	const mbIconError = 0x00000010
	procMessageBoxW.Call(0,
		uintptr(unsafe.Pointer(utf16Ptr(text))),
		uintptr(unsafe.Pointer(utf16Ptr(title))),
		mbIconError)
}
