package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"unsafe"
)

/* 用 SHGetFileInfoW 取系统图标，再画到 32 位 DIB 上转成 PNG */
func grabIconPNG(target, id string) string {
	if target == "" {
		return ""
	}
	var shfi shFileInfoW
	r, _, _ := procSHGetFileInfoW.Call(
		uintptr(unsafe.Pointer(utf16Ptr(target))),
		0,
		uintptr(unsafe.Pointer(&shfi)),
		unsafe.Sizeof(shfi),
		shgfiIcon|shgfiLargeIcon,
	)
	if r == 0 || shfi.HIcon == 0 {
		return ""
	}
	defer procDestroyIcon.Call(shfi.HIcon)

	buf, err := hiconToPNG(shfi.HIcon)
	if err != nil || len(buf) == 0 {
		return ""
	}
	dst := filepath.Join(iconsDir(), id+".png")
	if os.WriteFile(dst, buf, 0o644) != nil {
		return ""
	}
	return "icons/" + id + ".png"
}

func hiconToPNG(hicon uintptr) ([]byte, error) {
	var ii iconInfo
	if r, _, _ := procGetIconInfo.Call(hicon, uintptr(unsafe.Pointer(&ii))); r == 0 {
		return nil, &osError{msg: "GetIconInfo 失败"}
	}
	if ii.HbmColor != 0 {
		defer procDeleteObject.Call(ii.HbmColor)
	}
	if ii.HbmMask != 0 {
		defer procDeleteObject.Call(ii.HbmMask)
	}

	var bm bitmap
	src := ii.HbmColor
	if src == 0 {
		src = ii.HbmMask
	}
	procGetObjectW.Call(src, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm)))
	w, h := int(bm.BmWidth), int(bm.BmHeight)
	if w <= 0 || h <= 0 {
		return nil, &osError{msg: "图标尺寸无效"}
	}
	if ii.HbmColor == 0 {
		h /= 2
	}
	if w > 512 {
		w, h = 512, 512
	}

	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, &osError{msg: "GetDC 失败"}
	}
	defer procReleaseDC.Call(0, hdcScreen)

	memDC, _, _ := procCreateCompatibleDC.Call(hdcScreen)
	if memDC == 0 {
		return nil, &osError{msg: "CreateCompatibleDC 失败"}
	}
	defer procDeleteDC.Call(memDC)

	bi := bitmapInfoHeader{
		BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		BiWidth:       int32(w),
		BiHeight:      int32(-h), // 负高度 = 自上而下
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: biRGB,
	}
	var bits unsafe.Pointer
	hbm, _, _ := procCreateDIBSection.Call(memDC, uintptr(unsafe.Pointer(&bi)), dibRGBColors,
		uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbm == 0 || bits == nil {
		return nil, &osError{msg: "CreateDIBSection 失败"}
	}
	defer procDeleteObject.Call(hbm)

	old, _, _ := procSelectObject.Call(memDC, hbm)
	defer procSelectObject.Call(memDC, old)

	procDrawIconEx.Call(memDC, 0, 0, hicon, uintptr(w), uintptr(h), 0, 0, diNormal)

	pix := unsafe.Slice((*byte)(bits), w*h*4)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			b, g, r, a := pix[i+0], pix[i+1], pix[i+2], pix[i+3]
			if a == 0 {
				continue
			}
			// DrawIconEx 已在透明底上做过混合，这里还原直通 alpha
			if a < 255 {
				r = uint8(uint32(r) * 255 / uint32(a))
				g = uint8(uint32(g) * 255 / uint32(a))
				b = uint8(uint32(b) * 255 / uint32(a))
			}
			o := img.PixOffset(x, y)
			img.Pix[o+0] = r
			img.Pix[o+1] = g
			img.Pix[o+2] = b
			img.Pix[o+3] = a
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
