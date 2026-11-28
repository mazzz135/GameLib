package main

import (
	"embed"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/jchv/go-webview2"
)

//go:embed renderer
var rendererFS embed.FS

const appVersion = "1.0.0"

var wv webview2.WebView

func main() {
	// OLE 拖放 / 窗口消息都要固定在 UI 线程
	runtime.LockOSThread()

	logLine("=== start, WebView2 版", appVersion)

	migrateLegacy()
	loadStore()

	// 开发自测：LAUNCH_TEST=<exe 路径或已有条目 ID> 时直接走一遍启动流程
	if p := os.Getenv("LAUNCH_TEST"); p != "" {
		if g := findGame(p); g != nil {
			r := launchGame(g.ID, false)
			logLine("selftest launch(id):", g.Name, "ok="+fmt.Sprint(r.OK), r.Msg)
		} else if added := ingestPaths([]string{p}); len(added) > 0 {
			r := launchGame(added[0].ID, false)
			logLine("selftest launch:", added[0].Name, "ok="+fmt.Sprint(r.OK), r.Msg)
			removeGame(added[0].ID, true)
		} else {
			logLine("selftest: 入库失败")
		}
		if s := os.Getenv("SELFTEST_SLEEP"); s != "" {
			n, _ := strconv.Atoi(s)
			time.Sleep(time.Duration(n) * time.Second)
		}
		return
	}

	port, err := startAssetServer()
	if err != nil {
		logLine("http server failed:", err.Error())
		os.Exit(1)
	}

	wv = webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		DataPath:  filepath.Join(dataDir(), "webview2"),
		WindowOptions: webview2.WindowOptions{
			Title:  "游戏库-私人游戏库",
			Width:  1080,
			Height: 780,
			Center: true,
		},
	})
	if wv == nil {
		logLine("WebView2 初始化失败（可能没装 WebView2 运行时）")
		msgBox("游戏库-私人游戏库",
			"启动失败：系统里没有可用的 WebView2 运行时。\n\n"+
				"Windows 10/11 一般自带；如果确实没有，装一次微软的\n"+
				"“Microsoft Edge WebView2 Runtime” 即可（约 2MB 下载，装完永久生效）。")
		return
	}

	hwnd := uintptr(wv.Window())
	if hwnd == 0 {
		logLine("拿不到窗口句柄")
		return
	}
	setupFrameless(hwnd, 1080, 780, ensureAppIcon())
	applySavedBounds(hwnd, 1080, 780)

	// 关键：关掉 WebView2 自己的外部拖放，否则拖入会被 Chromium 吃掉、页面拿不到路径
	if err := wv.SetAllowExternalDrop(false); err != nil {
		logLine("SetAllowExternalDrop failed:", err.Error())
	} else {
		logLine("external drop disabled -> 拖放交给宿主 OLE target")
	}
	installDropTarget(hwnd)
	logLine("window created")

	if err := wv.Bind("launcherCall", handleCall); err != nil {
		logLine("bind failed:", err.Error())
	}

	// 资源管理器里把文件拖到 exe 上 / 命令行传参
	if targets := cliTargets(os.Args); len(targets) > 0 {
		if added := ingestPaths(targets); len(added) > 0 {
			logLine("cli ingest:", itoa(len(added)))
		}
	}

	wv.Navigate(fmt.Sprintf("http://127.0.0.1:%d/index.html", port))

	// 页面加载过程中 Chromium 会新建/重注册自己的拖放目标，持续抢注前 18 秒
	if os.Getenv("NO_REASSERT") != "1" {
		go func() {
			for i := 0; i < 12; i++ {
				time.Sleep(1500 * time.Millisecond)
				wv.Dispatch(reassertDropTarget)
			}
		}()
	}

	wv.Run()
	saveWindowBounds()
	logLine("exit")
}

/* 本地 HTTP 服务托管内嵌的 renderer */
func startAssetServer() (int, error) {
	sub, err := fs.Sub(rendererFS, "renderer")
	if err != nil {
		return 0, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	mux := http.NewServeMux()
	mux.Handle("/", noCache(http.FileServer(http.FS(sub))))
	go http.Serve(ln, mux)
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

/* 命令行里带进来的路径（拖到 exe 图标上也能入库） */
func cliTargets(argv []string) []string {
	if len(argv) <= 1 {
		return nil
	}
	self := exePath()
	var out []string
	for _, a := range argv[1:] {
		if a == "" || strings.HasPrefix(a, "-") {
			continue
		}
		p, err := filepath.Abs(a)
		if err != nil {
			continue
		}
		if self != "" && strings.EqualFold(p, self) {
			continue
		}
		if fileExists(p) {
			out = append(out, p)
		}
	}
	return out
}

/* 把内嵌图标落盘，窗口图标 / 任务栏图标都用它 */
func ensureAppIcon() string {
	dst := filepath.Join(dataDir(), "app.ico")
	if fileExists(dst) {
		return dst
	}
	if data, err := rendererFS.ReadFile("renderer/app.ico"); err == nil {
		os.MkdirAll(dataDir(), 0o755)
		os.WriteFile(dst, data, 0o644)
		return dst
	}
	return ""
}

/* 供 Go 侧主动通知前端刷新 */
func notifyStoreChanged() {
	if wv == nil {
		return
	}
	wv.Dispatch(func() {
		wv.Eval("window.__storeChanged && window.__storeChanged()")
	})
}
