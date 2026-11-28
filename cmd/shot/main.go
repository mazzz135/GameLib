// 开发用截图工具：按窗口标题抓一张 PNG（不随成品发布）
// go run ./cmd/shot "窗口标题" out.png
package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32 = syscall.NewLazyDLL("user32.dll")
	gdi32  = syscall.NewLazyDLL("gdi32.dll")

	pFindWindowW     = user32.NewProc("FindWindowW")
	pEnumWindows     = user32.NewProc("EnumWindows")
	pGetWindowTextW  = user32.NewProc("GetWindowTextW")
	pIsWindowVisible = user32.NewProc("IsWindowVisible")
	pSetForeground   = user32.NewProc("SetForegroundWindow")
	pPrintWindow     = user32.NewProc("PrintWindow")
	pGetWindowRect   = user32.NewProc("GetWindowRect")
	pGetDC           = user32.NewProc("GetDC")
	pReleaseDC       = user32.NewProc("ReleaseDC")

	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pBitBlt                 = gdi32.NewProc("BitBlt")
	pGetDIBits              = gdi32.NewProc("GetDIBits")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pDeleteDC               = gdi32.NewProc("DeleteDC")
)

type rect struct{ Left, Top, Right, Bottom int32 }

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

func main() {
	if len(os.Args) < 3 {
		fmt.Println("用法: shot <窗口标题> <输出.png>")
		return
	}
	title, _ := syscall.UTF16PtrFromString(os.Args[1])
	hwnd, _, _ := pFindWindowW.Call(0, uintptr(unsafe.Pointer(title)))
	if hwnd == 0 {
		hwnd = findByTitlePart(os.Args[1]) // 精确匹配失败就按子串找
	}
	if hwnd == 0 {
		fmt.Println("没找到窗口")
		return
	}
	pSetForeground.Call(hwnd)
	time.Sleep(900 * time.Millisecond)

	var r rect
	pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	w, h := int(r.Right-r.Left), int(r.Bottom-r.Top)
	if w <= 0 || h <= 0 {
		fmt.Println("窗口尺寸无效")
		return
	}

	screen, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, screen)
	mem, _, _ := pCreateCompatibleDC.Call(screen)
	defer pDeleteDC.Call(mem)
	bmp, _, _ := pCreateCompatibleBitmap.Call(screen, uintptr(w), uintptr(h))
	defer pDeleteObject.Call(bmp)
	old, _, _ := pSelectObject.Call(mem, bmp)
	defer pSelectObject.Call(mem, old)

	const srccopy = 0x00CC0020
	// 先用 PrintWindow 直接从窗口取内容（不受其他窗口遮挡），失败再退回抓屏
	ok, _, _ := pPrintWindow.Call(hwnd, mem, 2) // PW_RENDERFULLCONTENT
	if ok == 0 {
		pBitBlt.Call(mem, 0, 0, uintptr(w), uintptr(h), screen, uintptr(r.Left), uintptr(r.Top), srccopy)
	}

	bi := bitmapInfoHeader{
		Size: uint32(unsafe.Sizeof(bitmapInfoHeader{})), Width: int32(w), Height: int32(-h),
		Planes: 1, BitCount: 32, Compression: 0,
	}
	pix := make([]byte, w*h*4)
	pGetDIBits.Call(mem, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&pix[0])),
		uintptr(unsafe.Pointer(&bi)), 0)

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			o := img.PixOffset(x, y)
			img.Pix[o+0] = pix[i+2]
			img.Pix[o+1] = pix[i+1]
			img.Pix[o+2] = pix[i+0]
			img.Pix[o+3] = 255
		}
	}
	f, err := os.Create(os.Args[2])
	if err != nil {
		fmt.Println("写文件失败:", err)
		return
	}
	defer f.Close()
	png.Encode(f, img)
	fmt.Printf("saved %dx%d -> %s\n", w, h, os.Args[2])
}

/* 按标题子串找可见窗口 */
func findByTitlePart(part string) uintptr {
	var found uintptr
	cb := syscall.NewCallback(func(h, l uintptr) uintptr {
		vis, _, _ := pIsWindowVisible.Call(h)
		if vis == 0 {
			return 1
		}
		buf := make([]uint16, 512)
		n, _, _ := pGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n == 0 {
			return 1
		}
		t := syscall.UTF16ToString(buf[:n])
		if len(t) >= len(part) && contains(t, part) {
			found = h
			return 0 // 停止枚举
		}
		return 1
	})
	pEnumWindows.Call(cb, 0)
	return found
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
