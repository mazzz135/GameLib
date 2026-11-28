package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

/* ---------------- 数据模型 ---------------- */

type Game struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Alias       string   `json:"alias"`
	Path        string   `json:"path"`
	Dir         string   `json:"dir"`
	Kind        string   `json:"kind"`
	Icon        string   `json:"icon"`
	Cover       string   `json:"cover"`
	Tags        []string `json:"tags"`
	Note        string   `json:"note"`
	Args        string   `json:"args"`
	Admin       bool     `json:"admin"`
	Cwd         string   `json:"cwd"`
	SaveDir     string   `json:"saveDir"`
	Favorite    bool     `json:"favorite"`
	FirstLaunch int64    `json:"firstLaunch"`
	LastLaunch  int64    `json:"lastLaunch"`
	LaunchCount int      `json:"launchCount"`
	AddedAt     int64    `json:"addedAt"`
	Missing     bool     `json:"missing"`
}

type Bounds struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type Settings struct {
	Theme  string  `json:"theme"`
	Sort   string  `json:"sort"`
	View   string  `json:"view"`
	Bounds *Bounds `json:"bounds,omitempty"`
}

type Store struct {
	mu   sync.Mutex
	Data struct {
		Games    []*Game  `json:"games"`
		Settings Settings `json:"settings"`
	}
}

var store = &Store{}

func appDataDir() string {
	base := os.Getenv("APPDATA")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, "AppData", "Roaming")
	}
	return filepath.Join(base, "游戏库-私人游戏库")
}

func dataDir() string { return appDataDir() }
func dataFile() string { return filepath.Join(dataDir(), "launcher-data.json") }
func coversDir() string {
	d := filepath.Join(dataDir(), "covers")
	os.MkdirAll(d, 0o755)
	return d
}
func iconsDir() string {
	d := filepath.Join(dataDir(), "icons")
	os.MkdirAll(d, 0o755)
	return d
}

func logLine(parts ...string) {
	dir := dataDir()
	os.MkdirAll(dir, 0o755)
	lf := filepath.Join(dir, "launcher.log")
	if st, err := os.Stat(lf); err == nil && st.Size() > 512*1024 {
		os.Remove(lf)
	}
	f, err := os.OpenFile(lf, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	f.WriteString("[" + time.Now().UTC().Format(time.RFC3339) + "] " + strings.Join(parts, " ") + "\n")
}

/* 旧 Electron 版数据目录迁移 */
func migrateLegacy() {
	legacy := filepath.Join(os.Getenv("APPDATA"), "seagull-game-launcher")
	if samePath(legacy, dataDir()) {
		return
	}
	oldRaw, err := os.ReadFile(filepath.Join(legacy, "launcher-data.json"))
	if err != nil {
		return
	}
	var old struct {
		Games    []*Game  `json:"games"`
		Settings Settings `json:"settings"`
	}
	if json.Unmarshal(oldRaw, &old) != nil || len(old.Games) == 0 {
		return
	}
	// 新目录已有更全的数据就不动
	if cur, err := loadRaw(); err == nil && len(cur.Games) >= len(old.Games) {
		return
	}
	os.MkdirAll(dataDir(), 0o755)
	for _, sub := range []string{"icons", "covers"} {
		src := filepath.Join(legacy, sub)
		if st, err := os.Stat(src); err == nil && st.IsDir() {
			copyDir(src, filepath.Join(dataDir(), sub))
		}
	}
	store.mu.Lock()
	store.Data.Games = old.Games
	s := old.Settings
	if s.Theme == "" {
		s.Theme = "blue"
	}
	if s.Sort == "" {
		s.Sort = "recent"
	}
	if s.View == "" {
		s.View = "card"
	}
	store.Data.Settings = s
	store.mu.Unlock()
	saveStore()
	logLine("legacy data migrated:", itoa(len(old.Games)), "games")
}

func samePath(a, b string) bool {
	aa, _ := filepath.Abs(a)
	bb, _ := filepath.Abs(b)
	return strings.EqualFold(aa, bb)
}

func copyDir(src, dst string) {
	os.MkdirAll(dst, 0o755)
	entries, err := os.ReadDir(src)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			continue
		}
		target := filepath.Join(dst, e.Name())
		if _, err := os.Stat(target); err == nil {
			continue
		}
		os.WriteFile(target, data, 0o644)
	}
}

type rawStore struct {
	Games    []*Game  `json:"games"`
	Settings Settings `json:"settings"`
}

func loadRaw() (rawStore, error) {
	var rs rawStore
	b, err := os.ReadFile(dataFile())
	if err != nil {
		return rs, err
	}
	err = json.Unmarshal(b, &rs)
	return rs, err
}

func loadStore() {
	rs, err := loadRaw()
	store.mu.Lock()
	defer store.mu.Unlock()
	if err == nil {
		store.Data.Games = rs.Games
		store.Data.Settings = rs.Settings
	}
	if store.Data.Settings.Theme == "" {
		store.Data.Settings.Theme = "blue"
	}
	if store.Data.Settings.Sort == "" {
		store.Data.Settings.Sort = "recent"
	}
	if store.Data.Settings.View == "" {
		store.Data.Settings.View = "card"
	}
	// 补全旧字段 + 刷新失效状态
	for _, g := range store.Data.Games {
		if g.Tags == nil {
			g.Tags = []string{}
		}
		g.Missing = g.Path != "" && !fileExists(g.Path)
	}
}

func saveStore() {
	store.mu.Lock()
	defer store.mu.Unlock()
	saveStoreLocked()
}

/* 已经持有 store.mu 时用这个，避免自锁死（sync.Mutex 不可重入） */
func saveStoreLocked() {
	os.MkdirAll(dataDir(), 0o755)
	b, err := json.MarshalIndent(struct {
		Games    []*Game  `json:"games"`
		Settings Settings `json:"settings"`
	}{store.Data.Games, store.Data.Settings}, "", "  ")
	if err != nil {
		return
	}
	tmp := dataFile() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		logLine("save failed:", err.Error())
		return
	}
	os.Rename(tmp, dataFile())
}

func findGame(id string) *Game {
	store.mu.Lock()
	defer store.mu.Unlock()
	for _, g := range store.Data.Games {
		if g.ID == id {
			return g
		}
	}
	return nil
}

/* ---------------- 工具 ---------------- */

func rid() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st != nil
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func stripExt(name string) string {
	return strings.TrimSuffix(name, filepath.Ext(name))
}

func splitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	inSingle, inDouble := false, false
	flushed := false
	for _, r := range s {
		switch {
		case r == '\'' && !inDouble:
			inSingle = !inSingle
			flushed = true
		case r == '"' && !inSingle:
			inDouble = !inDouble
			flushed = true
		case (r == ' ' || r == '\t') && !inSingle && !inDouble:
			if cur.Len() > 0 || flushed {
				out = append(out, cur.String())
				cur.Reset()
				flushed = false
			}
		default:
			cur.WriteRune(r)
			flushed = true
		}
	}
	if cur.Len() > 0 || flushed {
		out = append(out, cur.String())
	}
	return out
}

func quoteArg(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " \t\"") {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

var saveDirNames = []string{"save", "savedata", "savedatas", "saveData", "saved", "saves", "存档", "セーブ", "savefile", "userdata"}

func guessSaveDir(dir string) string {
	if dir == "" {
		return ""
	}
	for _, n := range saveDirNames {
		p := filepath.Join(dir, n)
		if isDir(p) {
			return p
		}
	}
	return ""
}

var imgExt = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".bmp": true, ".gif": true, ".ico": true}

func findCoverIn(dir, baseName string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	rank := func(n string) int {
		l := strings.ToLower(n)
		s := 0
		switch {
		case strings.HasPrefix(l, "cover"), strings.HasPrefix(l, "poster"), strings.HasPrefix(l, "folder"),
			strings.HasPrefix(l, "front"), strings.HasPrefix(l, "封面"), strings.HasPrefix(l, "标题"):
			s += 100
		}
		if strings.Contains(l, "cover") || strings.Contains(l, "poster") || strings.Contains(l, "封面") {
			s += 50
		}
		if baseName != "" && strings.Contains(l, strings.ToLower(baseName)) {
			s += 80
		}
		if strings.Contains(l, "logo") || strings.Contains(l, "icon") || strings.Contains(l, "screenshot") || strings.Contains(l, "shot") {
			s -= 40
		}
		return s
	}
	type cand struct {
		name string
		sc   int
	}
	var cands []cand
	for _, e := range entries {
		if e.IsDir() || !imgExt[strings.ToLower(filepath.Ext(e.Name()))] {
			continue
		}
		cands = append(cands, cand{e.Name(), rank(e.Name())})
	}
	if len(cands) == 0 {
		return ""
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].sc > cands[j].sc })
	return filepath.Join(dir, cands[0].name)
}

func copyCoverToStore(src, id string) string {
	ext := strings.ToLower(filepath.Ext(src))
	if ext == "" {
		ext = ".png"
	}
	dst := filepath.Join(coversDir(), id+ext)
	data, err := os.ReadFile(src)
	if err != nil {
		return ""
	}
	if os.WriteFile(dst, data, 0o644) != nil {
		return ""
	}
	rel, err := filepath.Rel(dataDir(), dst)
	if err != nil {
		return ""
	}
	return filepath.ToSlash(rel)
}

/* 拖入的路径 -> 条目 */
func buildEntry(rawPath string) (*Game, error) {
	p, err := filepath.Abs(rawPath)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}

	kind := "file"
	exePath := p
	workDir := filepath.Dir(p)
	baseName := stripExt(filepath.Base(p))
	srcDir := filepath.Dir(p)

	if st.IsDir() {
		baseName = filepath.Base(p)
		exes := findExecutables(p)
		if len(exes) > 0 {
			kind = "exe"
			exePath = exes[0]
			workDir = p
		} else {
			kind = "dir"
			exePath = ""
			workDir = p
		}
		srcDir = p
	} else {
		switch {
		case hasExt(p, ".exe"):
			kind = "exe"
		case hasExt(p, ".lnk"):
			kind = "lnk"
		case hasExt(p, ".bat"), hasExt(p, ".cmd"):
			kind = "bat"
		}
	}

	id := rid()
	g := &Game{
		ID:      id,
		Name:    baseName,
		Path:    exePath,
		Dir:     workDir,
		Kind:    kind,
		Tags:    []string{},
		SaveDir: guessSaveDir(srcDir),
		AddedAt: time.Now().UnixMilli(),
	}
	if iconTarget := exePath; iconTarget != "" {
		g.Icon = grabIconPNG(iconTarget, id)
	} else {
		g.Icon = grabIconPNG(p, id)
	}
	if c := findCoverIn(srcDir, baseName); c != "" {
		g.Cover = copyCoverToStore(c, id)
	}
	return g, nil
}

func hasExt(p, ext string) bool { return strings.EqualFold(filepath.Ext(p), ext) }

/* 批量入库（重复路径跳过） */
func ingestPaths(paths []string) []*Game {
	added := []*Game{}
	for _, raw := range paths {
		if raw == "" {
			continue
		}
		g, err := buildEntry(raw)
		if err != nil {
			logLine("ingest failed:", raw, err.Error())
			continue
		}
		store.mu.Lock()
		dup := false
		if g.Path != "" {
			for _, x := range store.Data.Games {
				if strings.EqualFold(x.Path, g.Path) {
					dup = true
					break
				}
			}
		}
		if !dup {
			store.Data.Games = append(store.Data.Games, g)
		}
		store.mu.Unlock()
		if !dup {
			added = append(added, g)
		}
	}
	if len(added) > 0 {
		saveStore()
	}
	return added
}
