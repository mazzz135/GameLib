package main

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

/* 构造 GetOpenFileName 的过滤器（\0 分隔，末尾双 \0） */
func buildFilter(pairs ...string) *uint16 {
	var b strings.Builder
	for i := 0; i+1 < len(pairs); i += 2 {
		b.WriteString(pairs[i])
		b.WriteByte(0)
		b.WriteString(pairs[i+1])
		b.WriteByte(0)
	}
	b.WriteByte(0)
	u := utf16DecodeString(b.String())
	return &u[0]
}

func utf16DecodeString(s string) []uint16 {
	r := []rune(s)
	out := make([]uint16, 0, len(r)+1)
	for _, c := range r {
		if c > 0xFFFF {
			c -= 0x10000
			out = append(out, uint16(0xD800+(c>>10)), uint16(0xDC00+(c&0x3FF)))
		} else {
			out = append(out, uint16(c))
		}
	}
	return out
}

/* 多选文件 */
func dialogPickFiles(hwnd uintptr) []string {
	buf := make([]uint16, 64*1024)
	ofn := openFileNameW{
		LStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		HwndOwner:   hwnd,
		LpstrFilter: buildFilter("游戏/程序", "*.exe;*.lnk;*.bat;*.cmd;*.url;*.iso", "所有文件", "*.*"),
		LpstrFile:   &buf[0],
		NMaxFile:    uint32(len(buf)),
		LpstrTitle:  utf16Ptr("选择要添加的游戏"),
		Flags:       ofnExplorer | ofnFileMustExist | ofnPathMustExist | ofnAllowMultiSelect | ofnNoChangeDir,
	}
	r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return []string{}
	}
	out := parseMultiFileBuffer(buf)
	if out == nil {
		return []string{}
	}
	return out
}

func parseMultiFileBuffer(buf []uint16) []string {
	var parts []string
	start := 0
	for i := 0; i < len(buf); i++ {
		if buf[i] == 0 {
			if i == start {
				break // 双 \0 结束
			}
			parts = append(parts, string(utf16Decode(buf[start:i])))
			start = i + 1
		}
	}
	if len(parts) == 0 {
		return nil
	}
	if len(parts) == 1 {
		return []string{parts[0]}
	}
	dir := parts[0]
	out := make([]string, 0, len(parts)-1)
	for _, name := range parts[1:] {
		out = append(out, filepath.Join(dir, name))
	}
	return out
}

/* 只选一个文件（重新定位启动文件用） */
func dialogPickOneFile(hwnd uintptr, title string) string {
	buf := make([]uint16, 4096)
	ofn := openFileNameW{
		LStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		HwndOwner:   hwnd,
		LpstrFilter: buildFilter("游戏/程序", "*.exe;*.lnk;*.bat;*.cmd;*.url", "所有文件", "*.*"),
		LpstrFile:   &buf[0],
		NMaxFile:    uint32(len(buf)),
		LpstrTitle:  utf16Ptr(title),
		Flags:       ofnExplorer | ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir,
	}
	r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return ""
	}
	return utf16SliceToString(buf)
}

/* 选目录 */
func dialogPickFolder(hwnd uintptr, title string) string {
	display := make([]uint16, 260)
	bi := browseInfoW{
		HwndOwner:      hwnd,
		PszDisplayName: &display[0],
		LpszTitle:      utf16Ptr(title),
		UlFlags:        bifReturnOnlyFSDirs | bifNewDialogStyle,
	}
	r, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if r == 0 {
		return ""
	}
	defer procCoTaskMemFree.Call(r) // pidl 用 CoTaskMemFree 释放
	pathBuf := make([]uint16, syscall.MAX_PATH)
	ok, _, _ := procSHGetPathFromIDListW.Call(r, uintptr(unsafe.Pointer(&pathBuf[0])))
	if ok == 0 {
		return ""
	}
	return utf16SliceToString(pathBuf)
}

/* 选封面图 */
func dialogPickCover(hwnd uintptr) string {
	buf := make([]uint16, 4096)
	ofn := openFileNameW{
		LStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		HwndOwner:   hwnd,
		LpstrFilter: buildFilter("图片", "*.png;*.jpg;*.jpeg;*.webp;*.bmp;*.gif", "所有文件", "*.*"),
		LpstrFile:   &buf[0],
		NMaxFile:    uint32(len(buf)),
		LpstrTitle:  utf16Ptr("选择封面图片"),
		Flags:       ofnExplorer | ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir,
	}
	r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return ""
	}
	return utf16SliceToString(buf)
}
