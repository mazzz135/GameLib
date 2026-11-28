package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

const (
	gwlWndProc   = -4
	wsClipChildren  = 0x02000000
	wsClipSiblings  = 0x04000000
	iconSmall    = 0
	iconBig      = 1
)

var (
	mainHwnd   uintptr
	oldWndProc uintptr
	wndProcCb  = syscall.NewCallback(windowProc)
)

/* 去掉系统标题栏，改成自绘（保留缩放 / 最大化 / 贴边） */
func setupFrameless(hwnd uintptr, width, height int, iconPath string) {
	mainHwnd = hwnd

	style := getWindowLong(hwnd, gwlStyle)
	style &^= uintptr(wsCaption | wsThickFrame | wsSysMenu | wsMinimizeBox | wsMaximizeBox)
	style |= uintptr(wsPopup | wsClipChildren | wsClipSiblings)
	setWindowLong(hwnd, gwlStyle, style)

	ex := getWindowLong(hwnd, gwlExStyle)
	setWindowLong(hwnd, gwlExStyle, ex|uintptr(wsExAppWindow))

	procSetWindowPos.Call(hwnd, 0, 0, 0, uintptr(width), uintptr(height),
		uintptr(swpFrameChanged|swpNoZOrder|swpNoMove))

	oldWndProc = setWindowLong(hwnd, gwlWndProc, wndProcCb)

	if iconPath != "" && fileExists(iconPath) {
		h, _, _ := procLoadImageW.Call(0, uintptr(unsafe.Pointer(utf16Ptr(iconPath))),
			imageIcon, 0, 0, lrLoadFromFile|lrDefaultSize)
		if h != 0 {
			procSendMessageW.Call(hwnd, wmSetIcon, iconBig, h)
			procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, h)
		}
	}
	runtime.KeepAlive(wndProcCb)
}

func windowProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case wmNCHitTest:
		if zoomed, _, _ := procIsZoomed.Call(hwnd); zoomed == 0 {
			b := int32(6 * dpiScale(hwnd))
			x := int32(int16(lp & 0xFFFF))
			y := int32(int16((lp >> 16) & 0xFFFF))
			r := getWindowRect(hwnd)
			left := x < r.Left+b
			right := x >= r.Right-b
			top := y < r.Top+b
			bottom := y >= r.Bottom-b
			switch {
			case left && top:
				return htTopLeft
			case right && top:
				return htTopRight
			case left && bottom:
				return htBottomLeft
			case right && bottom:
				return htBottomRight
			case left:
				return htLeft
			case right:
				return htRight
			case top:
				return htTop
			case bottom:
				return htBottom
			}
		}
	case wmGetMinMaxInfo:
		scale := dpiScale(hwnd)
		mmi := (*minMaxInfo)(unsafe.Pointer(lp))
		mmi.PtMinTrackSize.X = int32(900 * scale)
		mmi.PtMinTrackSize.Y = int32(560 * scale)
		return 0
	case wmClose:
		saveWindowBounds()
	}
	r, _, _ := procCallWindowProcW.Call(oldWndProc, hwnd, msg, wp, lp)
	return r
}

func saveWindowBounds() {
	if mainHwnd == 0 {
		return
	}
	if z, _, _ := procIsZoomed.Call(mainHwnd); z != 0 {
		return
	}
	r := getWindowRect(mainHwnd)
	if r.Right-r.Left < 200 || r.Bottom-r.Top < 120 {
		return
	}
	store.mu.Lock()
	store.Data.Settings.Bounds = &Bounds{
		X:      int(r.Left),
		Y:      int(r.Top),
		Width:  int(r.Right - r.Left),
		Height: int(r.Bottom - r.Top),
	}
	store.mu.Unlock()
	saveStore()
}

func applySavedBounds(hwnd uintptr, defW, defH int) {
	b := store.Data.Settings.Bounds
	if b == nil || b.Width < 900 || b.Height < 560 {
		return
	}
	procSetWindowPos.Call(hwnd, 0, uintptr(b.X), uintptr(b.Y), uintptr(b.Width), uintptr(b.Height),
		uintptr(swpNoZOrder|swpNoActivate))
}

/* ---- 窗口按钮 ---- */
func winMinimize() {
	if mainHwnd != 0 {
		procShowWindow.Call(mainHwnd, swMinimize)
	}
}

func winMaximize() {
	if mainHwnd == 0 {
		return
	}
	if z, _, _ := procIsZoomed.Call(mainHwnd); z != 0 {
		procShowWindow.Call(mainHwnd, swRestore)
	} else {
		procShowWindow.Call(mainHwnd, swMaximize)
	}
}

func winClose() {
	if mainHwnd != 0 {
		procPostMessageW.Call(mainHwnd, wmClose, 0, 0)
	}
}

/* 无边框窗口拖动：交给系统非客户区移动循环 */
func winDrag() {
	if mainHwnd == 0 {
		return
	}
	procReleaseCapture.Call()
	procSendMessageW.Call(mainHwnd, wmNCLButtonDown, htCaption, 0)
}
