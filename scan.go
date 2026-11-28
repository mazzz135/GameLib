package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var skipExeRe = regexp.MustCompile(`(?i)^(unins|uninst|unitycrashhandler|crashhandler|vcredist|dxwebsetup|setup|install)`)
var scanSkipExeRe = regexp.MustCompile(`(?i)^(unins|uninst|setup|install|vcredist|vc_redist|dxsetup|dxwebsetup|dotnet|oalinst|unitycrashhandler|crashhandler|crashreport|crashpad|updater|update|patcher|7z|7za|winrar|ffmpeg|ffplay)`)

var scanSkipDirs = map[string]bool{
	"windows": true, "program files": true, "program files (x86)": true, "programdata": true,
	"$recycle.bin": true, "system volume information": true, "appdata": true, "node_modules": true,
	".git": true, ".svn": true, "__pycache__": true, "windowsapps": true, "recovery": true,
	"perflogs": true, "intel": true, "amd": true, "nvidia": true, "common files": true,
	"microsoft": true, "packages": true, "temp": true, "tmp": true, "cache": true,
	"logs": true, "crashdumps": true, "installer": true,
}

type exeCand struct {
	path string
	size int64
}

/* 目录里的候选主程序（按体积降序，跳过安装器/运行库） */
func findExecutables(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []exeCand
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		low := strings.ToLower(name)
		if !strings.HasSuffix(low, ".exe") && !strings.HasSuffix(low, ".bat") && !strings.HasSuffix(low, ".cmd") {
			continue
		}
		if skipExeRe.MatchString(name) {
			continue
		}
		p := filepath.Join(dir, name)
		var size int64
		if st, err := os.Stat(p); err == nil {
			size = st.Size()
		}
		out = append(out, exeCand{p, size})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].size > out[j].size })
	paths := make([]string, 0, len(out))
	for _, c := range out {
		paths = append(paths, c.path)
	}
	return paths
}

type scanCandidate struct {
	Dir      string `json:"dir"`
	Name     string `json:"name"`
	Exe      string `json:"exe"`
	ExeCount int    `json:"exeCount"`
}

type scanResult struct {
	Candidates []scanCandidate `json:"candidates"`
	Visited    int             `json:"visited"`
	Truncated  bool            `json:"truncated"`
	MS         int64           `json:"ms"`
	Root       string          `json:"root"`
	Error      string          `json:"error,omitempty"`
}

func scanGameDirs(root string, maxDepth int) scanResult {
	const maxDirs = 40000
	const maxHits = 400
	out := []scanCandidate{}
	visited := 0

	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if len(out) >= maxHits || visited >= maxDirs {
			return
		}
		visited++
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		var exes []exeCand
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".exe") {
				continue
			}
			if scanSkipExeRe.MatchString(e.Name()) {
				continue
			}
			p := filepath.Join(dir, e.Name())
			var size int64
			if st, err := os.Stat(p); err == nil {
				size = st.Size()
			}
			exes = append(exes, exeCand{p, size})
		}
		if len(exes) > 0 {
			sort.SliceStable(exes, func(i, j int) bool { return exes[i].size > exes[j].size })
			name := filepath.Base(dir)
			if name == "" || name == "." {
				name = dir
			}
			out = append(out, scanCandidate{
				Dir:      dir,
				Name:     name,
				Exe:      filepath.Base(exes[0].path),
				ExeCount: len(exes),
			})
			return
		}
		if depth >= maxDepth {
			return
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			low := strings.ToLower(e.Name())
			if scanSkipDirs[low] || strings.HasPrefix(low, "$") {
				continue
			}
			walk(filepath.Join(dir, e.Name()), depth+1)
		}
	}

	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	walk(abs, 0)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
	return scanResult{
		Candidates: out,
		Visited:    visited,
		Truncated:  len(out) >= maxHits || visited >= maxDirs,
		Root:       abs,
	}
}
