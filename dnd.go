package main

import (
	"encoding/json"
	"syscall"
	"unsafe"
)

/*
 * WebView2 不给 JS 暴露拖入文件的真实路径，只能走 OLE 拖放：
 *   1) 把 WebView2 子窗口上 Chromium 自己注册的 IDropTarget 撤掉
 *   2) 在顶层窗口挂我们自己的 IDropTarget，收 CF_HDROP 拿路径
 *   3) 把路径丢给页面，复用现有的 addPaths 流程
 */

var (
	ole32                = syscall.NewLazyDLL("ole32.dll")
	procOleInitialize    = ole32.NewProc("OleInitialize")
	procOleUninitialize  = ole32.NewProc("OleUninitialize")
	procRegisterDragDrop = ole32.NewProc("RegisterDragDrop")
	procRevokeDragDrop   = ole32.NewProc("RevokeDragDrop")
	procReleaseStgMedium = ole32.NewProc("ReleaseStgMedium")

	procEnumChildWindows = user32.NewProc("EnumChildWindows")
	procGetClassNameW    = user32.NewProc("GetClassNameW")
)

const (
	sOK              = 0
	dvAspectContent  = 1
	tymedHGlobal     = 1
	dropeffectCopy   = 1
	dropeffectNone   = 0
	formatHDrop      = 15
	sFalse           = 1
)

type formatEtc struct {
	CfFormat uint16
	_        [6]byte
	Ptd      uintptr
	DwAspect uint32
	Lindex   int32
	Tymed    uint32
}

type stgMedium struct {
	Tymed          uint32
	_              [4]byte
	Data           uintptr // hGlobal / hBitmap / ...
	PUnkForRelease uintptr
}

/* IDataObject 只需要 GetData(3) / QueryGetData(5) */
type dataObjVtbl struct {
	QueryInterface      uintptr
	AddRef              uintptr
	Release             uintptr
	GetData             uintptr
	GetDataHere         uintptr
	QueryGetData        uintptr
	GetCanonicalFormatEtc uintptr
	SetData             uintptr
	EnumFormatEtc       uintptr
	DAdvise             uintptr
	DUnadvise           uintptr
	EnumDAdvise         uintptr
}

/* IDropTarget vtable */
var (
	dropVtbl [7]uintptr
	dropObj  struct {
		Vtbl *[7]uintptr
	}
	dropReady bool
	dropOnTop bool
	dropHwnd  uintptr
)

func initDropTarget() {
	dropVtbl[0] = syscall.NewCallback(dropQueryInterface)
	dropVtbl[1] = syscall.NewCallback(dropAddRef)
	dropVtbl[2] = syscall.NewCallback(dropRelease)
	dropVtbl[3] = syscall.NewCallback(dropDragEnter)
	dropVtbl[4] = syscall.NewCallback(dropDragOver)
	dropVtbl[5] = syscall.NewCallback(dropDragLeave)
	dropVtbl[6] = syscall.NewCallback(dropDrop)
	dropObj.Vtbl = &dropVtbl
}

func dropThis() uintptr { return uintptr(unsafe.Pointer(&dropObj)) }

func dropQueryInterface(this, riid, ppv uintptr) uintptr {
	if ppv != 0 {
		*(*uintptr)(unsafe.Pointer(ppv)) = this
	}
	return 0 // S_OK
}

func dropAddRef(this uintptr) uintptr  { return 2 }
func dropRelease(this uintptr) uintptr  { return 1 }

func (f *formatEtc) setHDrop() {
	f.CfFormat = formatHDrop
	f.Ptd = 0
	f.DwAspect = dvAspectContent
	f.Lindex = -1
	f.Tymed = tymedHGlobal
}

/* 拖进来的东西里有没有文件 */
func hasFiles(dataObj uintptr) bool {
	if dataObj == 0 {
		return false
	}
	vtbl := *(**dataObjVtbl)(unsafe.Pointer(dataObj))
	var f formatEtc
	f.setHDrop()
	hr, _, _ := syscall.SyscallN(vtbl.QueryGetData, dataObj, uintptr(unsafe.Pointer(&f)))
	return int32(hr) == 0
}

func dropDragEnter(this, dataObj, keyState, pt, effect uintptr) uintptr {
	if effect != 0 {
		if hasFiles(dataObj) {
			*(*uint32)(unsafe.Pointer(effect)) = dropeffectCopy
		} else {
			*(*uint32)(unsafe.Pointer(effect)) = dropeffectNone
		}
	}
	return 0
}

func dropDragOver(this, keyState, pt, effect uintptr) uintptr {
	if effect != 0 {
		*(*uint32)(unsafe.Pointer(effect)) = dropeffectCopy
	}
	return 0
}

func dropDragLeave(this uintptr) uintptr { return 0 }

func dropDrop(this, dataObj, keyState, pt, effect uintptr) uintptr {
	if effect != 0 {
		*(*uint32)(unsafe.Pointer(effect)) = dropeffectCopy
	}
	paths := extractHDropPaths(dataObj)
	logLine("drop received:", itoa(len(paths)))
	if len(paths) > 0 {
		sendPathsToRenderer(paths)
	}
	return 0
}

func extractHDropPaths(dataObj uintptr) []string {
	if dataObj == 0 {
		return nil
	}
	vtbl := *(**dataObjVtbl)(unsafe.Pointer(dataObj))
	var f formatEtc
	f.setHDrop()
	var med stgMedium
	hr, _, _ := syscall.SyscallN(vtbl.GetData, dataObj,
		uintptr(unsafe.Pointer(&f)), uintptr(unsafe.Pointer(&med)))
	if int32(hr) != 0 || med.Data == 0 {
		return nil
	}
	defer procReleaseStgMedium.Call(uintptr(unsafe.Pointer(&med)))

	n, _, _ := procDragQueryFileW.Call(med.Data, 0xFFFFFFFF, 0, 0)
	var out []string
	for i := uintptr(0); i < n; i++ {
		buf := make([]uint16, syscall.MAX_PATH*4)
		procDragQueryFileW.Call(med.Data, i, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		p := utf16SliceToString(buf)
		if p != "" && fileExists(p) {
			out = append(out, p)
		}
	}
	return out
}

/* 交给页面走原来的 addPaths（有 toast、去重、自动找主程序/封面） */
func sendPathsToRenderer(paths []string) {
	if wv == nil {
		return
	}
	b, err := json.Marshal(paths)
	if err != nil {
		return
	}
	js := "window.__dropPaths ? window.__dropPaths(" + string(b) + ") : 0"
	logLine("dispatch drop paths:", string(b))
	wv.Dispatch(func() {
		logLine("eval drop paths")
		wv.Eval(js)
	})
}

var revokeCb = syscall.NewCallback(func(h, l uintptr) uintptr {
	procRevokeDragDrop.Call(h)
	return 1
})

var classCb = syscall.NewCallback(func(h, l uintptr) uintptr {
	buf := make([]uint16, 256)
	n, _, _ := procGetClassNameW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	class := string(utf16Decode(buf[:n]))
	if dropHwnd == 0 && containsFold(class, "Chrome") {
		dropHwnd = h
	}
	return 1
})

func containsFold(s, sub string) bool {
	if len(sub) == 0 {
		return true
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if equalFold(s[i:i+len(sub)], sub) {
			return true
		}
	}
	return false
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 32
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 32
		}
		if ca != cb {
			return false
		}
	}
	return true
}

/* 挂载拖放：顶层 + 所有子窗口都注册我们的 IDropTarget
 * 只挂顶层时，鼠标下面是 Chromium 的子窗口，OLE 会优先用子窗口自己的目标，
 * 所以必须逐个窗口抢注（RevokeDragDrop + RegisterDragDrop）。 */
func installDropTarget(hwnd uintptr) {
	hr, _, _ := procOleInitialize.Call(0)
	logLine("OleInitialize hr=" + itoa(int(int32(hr))))

	initDropTarget()
	if registerOnWindow(hwnd) {
		dropReady = true
		dropOnTop = true
	}
	applyToDescendants(hwnd)
	if dropReady {
		logLine("drop target registered (top + children)")
	} else {
		// 顶层失败就只靠子窗口
		dropHwnd = 0
		procEnumChildWindows.Call(hwnd, classCb, 0)
		if dropHwnd != 0 {
			registerOnWindow(dropHwnd)
			dropReady = true
		}
		logLine("顶层注册失败，退回子窗口注册, ready=" + boolStr(dropReady))
	}
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func registerOnWindow(h uintptr) bool {
	procRevokeDragDrop.Call(h)
	r, _, _ := procRegisterDragDrop.Call(h, dropThis())
	return int32(r) == 0
}

var applyCb = syscall.NewCallback(func(h, l uintptr) uintptr {
	registerOnWindow(h)
	return 1
})

/* 给所有后代窗口抢注（新窗口由定时器兜底） */
func applyToDescendants(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	procEnumChildWindows.Call(hwnd, applyCb, 0)
}

func dropIsReady() bool { return dropReady }

/* Chromium 可能在导航完成后重新注册自己的拖放目标，这里再抢一遍 */
func reassertDropTarget() {
	if !dropReady || mainHwnd == 0 {
		return
	}
	applyToDescendants(mainHwnd)
}
