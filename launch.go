package main

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	createNewProcessGroup  = 0x00000200
	createNewConsole       = 0x00000010
	detachedProcess        = 0x00000008
	createBreakawayFromJob = 0x01000000
	errorElevationRequired = 740
)

type launchResult struct {
	OK   bool   `json:"ok"`
	Msg  string `json:"msg,omitempty"`
	Game *Game  `json:"game,omitempty"`
}

func launchGame(id string, forceAdmin bool) launchResult {
	g := findGame(id)
	if g == nil {
		return launchResult{OK: false, Msg: "条目不存在"}
	}

	target := g.Path
	if target == "" {
		target = g.Dir
	}
	// 路径失效但目录还在：自动在同一目录里重新找主程序
	if !fileExists(target) && g.Dir != "" && isDir(g.Dir) {
		if exes := findExecutables(g.Dir); len(exes) > 0 {
			target = exes[0]
			g.Path = exes[0]
			g.Kind = "exe"
			g.Missing = false
		}
	}
	if target == "" || !fileExists(target) {
		g.Missing = true
		saveStore()
		msg := "文件不存在：" + target
		if target == "" {
			msg = "文件不存在：(未设置启动路径)"
		}
		return launchResult{OK: false, Msg: msg}
	}

	args := splitArgs(g.Args)
	cwd := g.Cwd
	if cwd == "" || !isDir(cwd) {
		if g.Dir != "" && isDir(g.Dir) {
			cwd = g.Dir
		} else {
			cwd = filepath.Dir(target)
		}
	}

	useAdmin := g.Admin
	if forceAdmin {
		useAdmin = true
	}

	if err := startTarget(g, target, args, cwd, useAdmin); err != nil {
		logLine("launch failed:", target, err.Error())
		return launchResult{OK: false, Msg: err.Error()}
	}

	now := time.Now().UnixMilli()
	if g.FirstLaunch == 0 {
		g.FirstLaunch = now
	}
	g.LastLaunch = now
	g.LaunchCount++
	saveStore()
	return launchResult{OK: true, Game: g}
}

func startTarget(g *Game, target string, args []string, cwd string, admin bool) error {
	// 管理员：ShellExecute 的 runas，会弹 UAC
	if admin {
		params := make([]string, 0, len(args))
		for _, a := range args {
			params = append(params, quoteArg(a))
		}
		return shellExecute("runas", target, strings.Join(params, " "), cwd, 1)
	}
	switch g.Kind {
	case "exe":
		return startExe(target, args, cwd)
	case "bat":
		// 批处理给独立控制台窗口，否则它没有地方输出、也可能立刻结束
		all := append([]string{"/c", target}, args...)
		cmd := exec.Command("cmd.exe", all...)
		cmd.Dir = cwd
		cmd.SysProcAttr = &syscall.SysProcAttr{
			CreationFlags: createNewConsole,
		}
		if err := cmd.Start(); err != nil {
			return &osError{msg: "启动失败：" + err.Error()}
		}
		cmd.Process.Release()
		return nil
	default:
		return shellExecute("open", target, "", cwd, 1)
	}
}

/*
 * 启动 exe。
 * 关键：不能用 HideWindow —— 它会塞 STARTF_USESHOWWINDOW+SW_HIDE，
 * 游戏主窗口第一次 ShowWindow 就被隐藏，很多程序检测到不可见会自己退出。
 * 控制台程序给独立控制台，GUI 程序用 DETACHED_PROCESS 不带窗口。
 */
func startExe(target string, args []string, cwd string) error {
	flags := uint32(createNewProcessGroup)
	if peIsConsole(target) {
		flags |= createNewConsole
	} else {
		flags |= detachedProcess
	}

	run := func(f uint32) error {
		cmd := exec.Command(target, args...)
		cmd.Dir = cwd
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: f}
		if err := cmd.Start(); err != nil {
			return err
		}
		cmd.Process.Release()
		return nil
	}

	// 先尝试脱离父进程的 Job。跑在终端 / IDE / 沙箱里时，启动器一退出，
	// 同一 Job 里的游戏会被连带杀掉 —— 这是"过一会就关闭"的原因之一。
	err := run(flags | createBreakawayFromJob)
	if err == nil {
		return nil
	}
	// Job 不允许 breakaway：退回普通 CreateProcess（窗口/控制台标志不变）
	if err2 := run(flags); err2 != nil {
		return &osError{msg: "启动失败：" + err2.Error()}
	}
	return nil
}

/* 读 PE 头判断是控制台程序还是 GUI 程序 */
func peIsConsole(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	// DOS 头 0x3C 处是 PE 头偏移
	var dos [64]byte
	if _, err := f.ReadAt(dos[:], 0); err != nil {
		return false
	}
	if dos[0] != 'M' || dos[1] != 'Z' {
		return false
	}
	peOff := int64(binary.LittleEndian.Uint32(dos[0x3C:]))
	var sig [4]byte
	if _, err := f.ReadAt(sig[:], peOff); err != nil {
		return false
	}
	if sig[0] != 'P' || sig[1] != 'E' || sig[2] != 0 || sig[3] != 0 {
		return false
	}
	// COFF 头 20 字节，之后是可选头；Subsystem 在可选头偏移 68（PE32/PE32+ 相同）
	var sub [2]byte
	if _, err := f.ReadAt(sub[:], peOff+4+20+68); err != nil {
		return false
	}
	return binary.LittleEndian.Uint16(sub[:]) == 3 // 3 = IMAGE_SUBSYSTEM_WINDOWS_CUI
}

func revealGame(id string) bool {
	g := findGame(id)
	if g == nil {
		return false
	}
	t := g.Path
	if t == "" {
		t = g.Dir
	}
	if t == "" || !fileExists(t) {
		return false
	}
	return shellExecute("open", "explorer.exe", `/select,"`+t+`"`, "", 1) == nil
}

func openSaveDir(id string) (bool, string) {
	g := findGame(id)
	if g == nil {
		return false, "条目不存在"
	}
	dir := g.SaveDir
	if dir == "" {
		if dir = guessSaveDir(g.Dir); dir != "" {
			g.SaveDir = dir
			saveStore()
		}
	}
	if dir == "" {
		return false, "还没设置存档目录，右键 → 编辑信息 里填一个"
	}
	if !isDir(dir) {
		return false, "存档目录不存在：" + dir
	}
	if err := shellExecute("open", dir, "", "", 1); err != nil {
		return false, err.Error()
	}
	return true, ""
}

func openDataDir() { shellExecute("open", dataDir(), "", "", 1) }

func openLogFile() bool {
	lf := filepath.Join(dataDir(), "launcher.log")
	if !fileExists(lf) {
		return false
	}
	return shellExecute("open", lf, "", "", 1) == nil
}

/* 剪贴板里复制的文件 / 路径 */
func clipboardPaths() []string {
	if r, _, _ := procOpenClipboard.Call(0); r == 0 {
		return nil
	}
	defer procCloseClipboard.Call()

	if ok, _, _ := procIsClipboardFormat.Call(cfHDrop); ok != 0 {
		h, _, _ := procGetClipboardData.Call(cfHDrop)
		if h != 0 {
			n, _, _ := procDragQueryFileW.Call(h, 0xFFFFFFFF, 0, 0)
			var out []string
			for i := uintptr(0); i < n; i++ {
				buf := make([]uint16, syscall.MAX_PATH*2)
				procDragQueryFileW.Call(h, i, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
				p := utf16SliceToString(buf)
				if p != "" && fileExists(p) {
					out = append(out, p)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	if ok, _, _ := procIsClipboardFormat.Call(cfUnicodeText); ok != 0 {
		h, _, _ := procGetClipboardData.Call(cfUnicodeText)
		if h == 0 {
			return nil
		}
		ptr, _, _ := procGlobalLock.Call(h)
		if ptr == 0 {
			return nil
		}
		text := utf16PtrToString(ptr, 1<<16)
		procGlobalUnlock.Call(h)
		var out []string
		for _, line := range strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n") {
			line = strings.Trim(strings.TrimSpace(line), `"`)
			if line != "" && fileExists(line) {
				out = append(out, line)
			}
		}
		return out
	}
	return nil
}

func utf16PtrToString(ptr uintptr, max int) string {
	var runes []uint16
	for i := 0; i < max; i++ {
		c := *(*uint16)(unsafe.Pointer(ptr + uintptr(i*2)))
		if c == 0 {
			break
		}
		runes = append(runes, c)
	}
	return string(utf16Decode(runes))
}

func appInfoJSON() map[string]any {
	return map[string]any{
		"name":     "游戏库-私人游戏库",
		"version":  appVersion,
		"runtime":  "WebView2",
		"dataDir":  dataDir(),
		"logPath":  filepath.Join(dataDir(), "launcher.log"),
		"exePath":  exePath(),
	}
}

func exePath() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	return p
}
