package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type callArgs []json.RawMessage

func (a callArgs) str(i int) string {
	if i >= len(a) {
		return ""
	}
	var s string
	json.Unmarshal(a[i], &s)
	return s
}

func (a callArgs) boolean(i int) bool {
	if i >= len(a) {
		return false
	}
	var b bool
	json.Unmarshal(a[i], &b)
	return b
}

func toJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

/* 前端调用的唯一入口：launcherCall(method, argsJSON) -> JSON 字符串 */
func handleCall(method, argsJSON string) (string, error) {
	var args callArgs
	if argsJSON != "" {
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			args = nil
		}
	}

	switch method {
	case "store.load":
		store.mu.Lock()
		payload := map[string]any{
			"games":    store.Data.Games,
			"settings": store.Data.Settings,
			"dataDir":  dataDir(),
		}
		store.mu.Unlock()
		return toJSON(payload)

	case "store.save":
		var games []*Game
		if len(args) > 0 {
			json.Unmarshal(args[0], &games)
		}
		store.mu.Lock()
		store.Data.Games = games
		store.mu.Unlock()
		saveStore()
		return "true", nil

	case "store.settings":
		var s Settings
		if len(args) > 0 {
			json.Unmarshal(args[0], &s)
		}
		store.mu.Lock()
		if s.Theme != "" {
			store.Data.Settings.Theme = s.Theme
		}
		if s.Sort != "" {
			store.Data.Settings.Sort = s.Sort
		}
		if s.View != "" {
			store.Data.Settings.View = s.View
		}
		out := store.Data.Settings
		store.mu.Unlock()
		saveStore()
		return toJSON(out)

	case "game.add":
		var paths []string
		if len(args) > 0 {
			json.Unmarshal(args[0], &paths)
		}
		before := len(store.Data.Games)
		added := ingestPaths(paths)
		errs := []string{}
		if dup := len(paths) - len(added); dup > 0 && len(added) == 0 {
			errs = append(errs, itoa(dup)+" 个目标已在库中")
		}
		store.mu.Lock()
		grew := len(store.Data.Games) - before
		store.mu.Unlock()
		return toJSON(map[string]any{"added": added, "errors": errs, "grew": grew})

	case "game.launch":
		forceAdmin := false
		if len(args) > 1 {
			var opts struct {
				Admin bool `json:"admin"`
			}
			json.Unmarshal(args[1], &opts)
			forceAdmin = opts.Admin
		}
		return toJSON(launchGame(args.str(0), forceAdmin))

	case "game.reveal":
		return toJSON(revealGame(args.str(0)))

	case "game.remove":
		return toJSON(removeGame(args.str(0), args.boolean(1)))

	case "game.update":
		return toJSON(updateGame(args.str(0), args))

	case "game.relink":
		return toJSON(relinkGame(args.str(0)))

	case "game.openSave":
		ok, msg := openSaveDir(args.str(0))
		return toJSON(map[string]any{"ok": ok, "msg": msg})

	case "cover.pick":
		p := dialogPickCover(mainHwnd)
		if p == "" {
			return "null", nil
		}
		rel := copyCoverToStore(p, args.str(0))
		if rel == "" {
			return "null", nil
		}
		if g := findGame(args.str(0)); g != nil {
			g.Cover = rel
			saveStore()
		}
		return toJSON(rel)

	case "cover.auto":
		g := findGame(args.str(0))
		if g == nil {
			return "null", nil
		}
		dir := g.Dir
		if dir == "" || !isDir(dir) {
			dir = filepath.Dir(g.Path)
		}
		c := findCoverIn(dir, g.Name)
		if c == "" {
			return "null", nil
		}
		rel := copyCoverToStore(c, g.ID)
		if rel == "" {
			return "null", nil
		}
		g.Cover = rel
		saveStore()
		return toJSON(rel)

	case "cover.clear":
		g := findGame(args.str(0))
		if g == nil {
			return "false", nil
		}
		if g.Cover != "" {
			os.Remove(filepath.Join(dataDir(), g.Cover))
		}
		g.Cover = ""
		saveStore()
		return "true", nil

	case "asset.url":
		return toJSON(assetDataURL(args.str(0)))

	case "dialog.pickFiles":
		return toJSON(dialogPickFiles(mainHwnd))

	case "dialog.pickFolder":
		title := args.str(0)
		if title == "" {
			title = "选择游戏目录"
		}
		p := dialogPickFolder(mainHwnd, title)
		if p == "" {
			return toJSON([]string{})
		}
		return toJSON([]string{p})

	case "scan.dir":
		root := args.str(0)
		if root == "" || !isDir(root) {
			return toJSON(scanResult{Error: "目录不存在"})
		}
		r := scanGameDirs(root, 4)
		return toJSON(r)

	case "app.openDataDir":
		openDataDir()
		return "true", nil

	case "app.info":
		return toJSON(appInfoJSON())

	case "app.openLog":
		return toJSON(openLogFile())

	case "app.openExternal":
		u := args.str(0)
		if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
			shellExecute("open", u, "", "", 1)
		}
		return "true", nil

	case "clipboard.paths":
		return toJSON(clipboardPaths())

	case "log":
		logLine("renderer:", args.str(0))
		return "true", nil

	case "dnd.status":
		return toJSON(dropIsReady())

	case "win.min":
		winMinimize()
		return "true", nil
	case "win.max":
		winMaximize()
		return "true", nil
	case "win.close":
		winClose()
		return "true", nil
	case "win.drag":
		winDrag()
		return "true", nil
	}
	return "null", nil
}

func removeGame(id string, delCover bool) bool {
	store.mu.Lock()
	idx := -1
	for i, g := range store.Data.Games {
		if g.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		store.mu.Unlock()
		return false
	}
	g := store.Data.Games[idx]
	store.Data.Games = append(store.Data.Games[:idx], store.Data.Games[idx+1:]...)
	store.mu.Unlock()

	if delCover && g.Cover != "" {
		os.Remove(filepath.Join(dataDir(), g.Cover))
	}
	if g.Icon != "" {
		os.Remove(filepath.Join(dataDir(), g.Icon))
	}
	saveStore()
	return true
}

func updateGame(id string, args callArgs) *Game {
	g := findGame(id)
	if g == nil || len(args) < 2 {
		return nil
	}
	var patch map[string]json.RawMessage
	if json.Unmarshal(args[1], &patch) != nil {
		return g
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if v, ok := patch["name"]; ok {
		json.Unmarshal(v, &g.Name)
	}
	if v, ok := patch["alias"]; ok {
		json.Unmarshal(v, &g.Alias)
	}
	if v, ok := patch["tags"]; ok {
		json.Unmarshal(v, &g.Tags)
		if g.Tags == nil {
			g.Tags = []string{}
		}
	}
	if v, ok := patch["note"]; ok {
		json.Unmarshal(v, &g.Note)
	}
	if v, ok := patch["cover"]; ok {
		json.Unmarshal(v, &g.Cover)
	}
	if v, ok := patch["favorite"]; ok {
		json.Unmarshal(v, &g.Favorite)
	}
	if v, ok := patch["args"]; ok {
		json.Unmarshal(v, &g.Args)
	}
	if v, ok := patch["admin"]; ok {
		json.Unmarshal(v, &g.Admin)
	}
	if v, ok := patch["cwd"]; ok {
		json.Unmarshal(v, &g.Cwd)
	}
	if v, ok := patch["saveDir"]; ok {
		json.Unmarshal(v, &g.SaveDir)
	}
	saveStoreLocked()
	return g
}

/* 失效条目重新指定启动文件 */
func relinkGame(id string) map[string]any {
	g := findGame(id)
	if g == nil {
		return map[string]any{"ok": false, "msg": "条目不存在"}
	}
	p := dialogPickOneFile(mainHwnd, "重新指定「"+g.Name+"」的启动文件")
	if p == "" {
		return map[string]any{"ok": false, "canceled": true}
	}
	st, err := os.Stat(p)
	if err != nil || st.IsDir() {
		return map[string]any{"ok": false, "msg": "请选择具体的 exe / lnk / bat 文件"}
	}
	g.Path = p
	g.Dir = filepath.Dir(p)
	switch {
	case hasExt(p, ".exe"):
		g.Kind = "exe"
	case hasExt(p, ".lnk"):
		g.Kind = "lnk"
	case hasExt(p, ".bat"), hasExt(p, ".cmd"):
		g.Kind = "bat"
	default:
		g.Kind = "file"
	}
	g.Missing = false
	if g.Icon != "" {
		os.Remove(filepath.Join(dataDir(), g.Icon))
	}
	g.Icon = grabIconPNG(p, g.ID)
	if g.SaveDir == "" {
		g.SaveDir = guessSaveDir(g.Dir)
	}
	saveStore()
	return map[string]any{"ok": true, "game": g}
}

/* 图片转 data URL（renderer 里直接用） */
func assetDataURL(rel string) string {
	if rel == "" {
		return ""
	}
	p := rel
	if !filepath.IsAbs(p) {
		p = filepath.Join(dataDir(), filepath.FromSlash(rel))
	}
	if !fileExists(p) {
		return ""
	}
	data, err := os.ReadFile(p)
	if err != nil || len(data) > 12*1024*1024 {
		return ""
	}
	mime := "image/png"
	switch strings.ToLower(filepath.Ext(p)) {
	case ".jpg", ".jpeg":
		mime = "image/jpeg"
	case ".webp":
		mime = "image/webp"
	case ".bmp":
		mime = "image/bmp"
	case ".gif":
		mime = "image/gif"
	case ".ico":
		mime = "image/x-icon"
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}
