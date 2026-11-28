# 游戏库 · GameLib

> 本地单机游戏库管理器 —— 把散落在硬盘各处的游戏收进一个界面，拖进来、双击启动。
> A local-only game library manager for Windows: drag games in, launch them with one click.
>
> 📖 图文说明：[游戏库 GameLib：把散落在硬盘里的单机游戏收进一个界面](https://mazzz.cc/archives/40/)

![界面截图](docs/screenshot.png)

## 解决的问题

单机游戏装多了之后：有的在 `D:\Games`，有的解压在桌面，有的还要先进启动器。
找游戏靠翻资源管理器，封面、存档目录、启动参数全靠记。

这个工具只做一件事：**把你指定的 exe / 文件夹收成一张卡片，双击就开**。不联网、不要账号、不扫描全盘。

## 功能

| | |
|---|---|
| **拖入即入库** | 从资源管理器拖 exe / 快捷方式 / 整个文件夹进来，自动识别主程序 |
| **自动封面** | 在游戏目录里按常见命名（cover / poster / 同名校验）找图，也可以手动指定 |
| **图标提取** | 直接取 exe 的系统图标，转成 PNG 存进库 |
| **标签 / 译名 / 备注 / 收藏** | 搜索框按 名字 + 译名 + 备注 + 标签 + 路径 一起匹配 |
| **一键启动** | 可选以管理员身份启动；启动计数、最后启动时间自动记录 |
| **存档目录** | 按游戏名猜常见存档位置，一键打开 |
| **失效检测** | 游戏被移动 / 删除后卡片标红，支持重新指定启动文件 |
| **卡片 / 列表视图** | 三种配色主题，窗口大小和位置会记住 |

全程离线：封面和图标都来自本地文件，没有任何网络请求。

## 快速开始

1. 从 [Releases](../../releases) 下载 `GameLib-v0.1-win64.exe`
2. 双击运行（首次启动会创建数据目录）
3. 把游戏 exe 或整个游戏文件夹**拖进窗口**
4. 双击卡片或点「启动游戏」

也可以点工具栏的 `＋` 选择文件、`扫描` 指定一个根目录批量导入，或者复制路径后按 `Ctrl+V`。

## 使用说明

**编辑信息**：卡片上的「编辑信息」可以改名字、译名、标签、备注、启动参数、工作目录、存档目录。

**换封面**：「更多 → 换封面」自己选图，「自动封面」在游戏目录里再找一次。

**失效的条目**：卡片变红说明原路径不存在了，点「重新指定...」重新选 exe，标签和备注不会丢。

**数据在哪**：`%APPDATA%\游戏库-私人游戏库\`

```
launcher-data.json   游戏列表与设置
covers\              封面图
icons\               提取出来的图标
launcher.log         运行日志（排查用）
```

**卸载**：删掉 exe，再删上面这个目录即可。不写注册表、不留服务。

## 技术实现

- **外壳**：Go + [go-webview2](https://github.com/jchv/go-webview2)，单文件 exe ≈ 7.3 MB
- **界面**：原生 HTML / CSS / JS，无框架、无构建步骤，`go:embed` 打进二进制
- **本机通信**：起一个只监听 `127.0.0.1` 的静态服务，前端通过 `window.external.invoke` 走 JSON-RPC 调 Go
- **拖放**：WebView2 默认不给 JS 暴露文件路径，所以撤销了 Chromium 的 `IDropTarget`，在宿主窗口上注册自己的 OLE 拖放目标，用 `CF_HDROP` 取真实路径
- **启动**：按 PE 头判断 GUI / 控制台程序，GUI 用 `DETACHED_PROCESS`、控制台给独立控制台窗口；优先 `CREATE_BREAKAWAY_FROM_JOB`，避免启动器退出时连带杀游戏

### 关于 vendor 里的补丁

`vendor/github.com/jchv/go-webview2` 打了两个小补丁，用来关掉 WebView2 自己的外部拖放
（`ICoreWebView2Controller4::put_AllowExternalDrop`），不关的话拖进来的文件会被 Chromium 吃掉、拿不到路径。

**重新执行 `go mod vendor` 会覆盖掉补丁**，之后拖放会失效。相关改动在：

```
vendor/github.com/jchv/go-webview2/common.go      WebView 接口新增 SetAllowExternalDrop
vendor/github.com/jchv/go-webview2/webview.go     browser 接口与实现
vendor/github.com/jchv/go-webview2/pkg/edge/chromium.go   按 vtable 调 Controller4
```

## 从源码构建

需要 Go 1.21+ 和 WebView2 Runtime（Windows 10/11 一般自带）。

```bash
GOFLAGS=-mod=vendor go build -trimpath -ldflags "-H windowsgui -s -w" -o dist/game-lib.exe .
```

跑测试：

```bash
GOFLAGS=-mod=vendor go test ./...
```

`cmd/shot` 是开发用的窗口截图工具（按标题抓一张 PNG），不参与构建。

## 已知限制

- 只支持 Windows（依赖 WebView2 与 Win32 API）
- 不做全盘扫描——游戏库是你自己指定的目录
- 封面只在本地目录里找，不联网抓取
- 拖放只接收文件，不接收文本 / 图片（拖放目标被宿主接管了）

## 目录结构

```
├─ main.go            入口：窗口、WebView2、内嵌 HTTP 服务
├─ window.go          无边框窗口：拖动、最大化、最小化、DPI
├─ bridge.go          JSON-RPC 方法表
├─ store.go           数据结构、读写、迁移
├─ scan.go            目录扫描 / 归档识别
├─ launch.go          启动游戏、存档目录、失效检测
├─ icon.go            exe 图标 → PNG
├─ dnd.go             OLE 拖放目标
├─ dialogs.go         系统文件对话框
├─ cmd/shot           开发用截图工具
└─ renderer/          前端（index.html / app.js / style.css / launcher-shim.js）
```

## 许可证

[MIT](LICENSE)

## 相关链接

- **图文使用说明**：[游戏库 GameLib：把散落在硬盘里的单机游戏收进一个界面](https://mazzz.cc/archives/40/)
- **同作者其他工具**：[GameIME](https://github.com/mazzz135/GameIME) —— 进游戏自动切英文，切出来自动回中文
