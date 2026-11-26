package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const modsDirName = "mods"

type ModInfo struct {
	ID       string
	Name     string
	Version  string
	Author   string
	Depends  string
	Enabled  bool
	Init     map[string]string
	Manifest map[string]string
}

var installedMods []ModInfo

var modWallChars []rune
var modFloorChars []rune
var modCeilingChar rune

func modsRoot() (string, error) {
	home := os.Getenv("HOME")
	if home == "" {
		return "", fmt.Errorf("无法确定 HOME 目录")
	}
	p := filepath.Join(home, modsDirName)
	if err := os.MkdirAll(p, 0o755); err != nil {
		return "", err
	}
	return p, nil
}

func modDir(id string) (string, error) {
	root, err := modsRoot()
	if err != nil {
		return "", err
	}
	id = filepath.Base(strings.TrimSpace(id))
	if id == "." || id == ".." || id == "" {
		return "", fmt.Errorf("无效的模组 ID")
	}
	return filepath.Join(root, id), nil
}

func parseKeyValues(body string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		kv := strings.SplitN(line, "=", 2)
		if len(kv) != 2 {
			kv = strings.SplitN(line, ":", 2)
		}
		if len(kv) != 2 {
			continue
		}
		out[strings.ToLower(strings.TrimSpace(kv[0]))] = strings.TrimSpace(kv[1])
	}
	return out
}

func readModFile(dir string, names ...string) (string, string) {
	for _, name := range names {
		p := filepath.Join(dir, name)
		if data, err := os.ReadFile(p); err == nil {
			return name, string(data)
		}
	}
	return "", ""
}

func loadModInfo(id string) (ModInfo, error) {
	dir, err := modDir(id)
	if err != nil {
		return ModInfo{}, err
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return ModInfo{}, fmt.Errorf("没有模组 %s", id)
	}
	_, body := readModFile(dir, "manifest", "manifest.txt", "manifest.json")
	mf := parseKeyValues(body)
	_, initBody := readModFile(filepath.Join(dir, "res"), "init.r", "init.txt")
	m := ModInfo{ID: id, Manifest: mf, Init: parseKeyValues(initBody)}
	m.Name = mf["name"]
	m.Version = mf["version"]
	m.Author = mf["author"]
	m.Depends = mf["depends"]
	if m.Depends == "" {
		m.Depends = mf["dependencies"]
	}
	return m, nil
}

func loadEnabledMods() map[string]bool {
	out := map[string]bool{}
	root, err := modsRoot()
	if err != nil {
		return out
	}
	data, err := os.ReadFile(filepath.Join(root, "enabled.txt"))
	if err != nil {
		return out
	}
	for _, id := range strings.Fields(string(data)) {
		out[id] = true
	}
	return out
}

func saveEnabledMods() {
	root, err := modsRoot()
	if err != nil {
		return
	}
	var ids []string
	for _, m := range installedMods {
		if m.Enabled {
			ids = append(ids, m.ID)
		}
	}
	sort.Strings(ids)
	_ = os.WriteFile(filepath.Join(root, "enabled.txt"), []byte(strings.Join(ids, "\n")+"\n"), 0o644)
}

func scanMods() {
	installedMods = nil
	root, err := modsRoot()
	if err != nil {
		return
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	enabled := loadEnabledMods()
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		m, err := loadModInfo(e.Name())
		if err != nil {
			continue
		}
		m.Enabled = enabled[e.Name()]
		installedMods = append(installedMods, m)
	}
	sort.Slice(installedMods, func(i, j int) bool { return installedMods[i].ID < installedMods[j].ID })
	applyMods()
}

func modResourcePath(m ModInfo, key string) string {
	rel, ok := m.Init[key]
	if !ok || strings.TrimSpace(rel) == "" {
		return ""
	}
	root, err := modDir(m.ID)
	if err != nil {
		return ""
	}
	clean := filepath.Clean(strings.ReplaceAll(rel, "\\", "/"))
	if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return ""
	}
	p := filepath.Join(root, clean)
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return filepath.Join(root, "res", clean)
}

func applyMods() {
	modWallChars, modFloorChars, modCeilingChar = nil, nil, 0
	if len(eggPatterns) > 1 {
		eggPatterns[1] = [8][8]rune{}
	}
	for _, m := range installedMods {
		if !m.Enabled {
			continue
		}
		if p := modResourcePath(m, "wall"); p != "" {
			if lines, err := readArtFile(p); err == nil && len(lines) > 0 {
				modWallChars = []rune(lines[0])
			}
		}
		if p := modResourcePath(m, "floor"); p != "" {
			if lines, err := readArtFile(p); err == nil && len(lines) > 0 {
				modFloorChars = []rune(lines[0])
			}
		}
		if p := modResourcePath(m, "ceiling"); p != "" {
			if lines, err := readArtFile(p); err == nil && len(lines) > 0 && len(lines[0]) > 0 {
				modCeilingChar = []rune(lines[0])[0]
			}
		}
		if p := modResourcePath(m, "egg"); p != "" {
			if lines, err := readArtFile(p); err == nil {
				for y := 0; y < 8 && y < len(lines); y++ {
					r := []rune(lines[y])
					for x := 0; x < 8 && x < len(r); x++ {
						eggPatterns[1][y][x] = r[x]
					}
				}
			}
		}
	}
}

func modWarn(m ModInfo) string {
	if cmd, ok := m.Init["build"]; ok && cmd != "" {
		return "WARNING: mod " + m.ID + " contains a build command. Only run 'mod build " + m.ID + "' if you trust it."
	}
	return ""
}

func cmdMod(args []string) (string, int) {
	if len(args) == 0 {
		return "用法: mod list | info <id> | install <file.zip> | enable <id> | disable <id> | remove <id> | use <id> | build <id> [--yes]", 1
	}
	switch args[0] {
	case "list":
		if len(installedMods) == 0 {
			return "没有已安装的模组", 0
		}
		var out []string
		for _, m := range installedMods {
			state := "off"
			if m.Enabled {
				state = "on"
			}
			name, ver, author, deps := m.Name, m.Version, m.Author, m.Depends
			if name == "" {
				name = "-"
			}
			if ver == "" {
				ver = "-"
			}
			if author == "" {
				author = "-"
			}
			if deps == "" {
				deps = "-"
			}
			out = append(out, fmt.Sprintf("%s [%s] %s v%s by %s deps:%s", m.ID, state, name, ver, author, deps))
		}
		return strings.Join(out, "\n"), 0
	case "info":
		if len(args) < 2 {
			return "用法: mod info <id>", 1
		}
		m, err := loadModInfo(args[1])
		if err != nil {
			return err.Error(), 1
		}
		var keys []string
		for k := range m.Init {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return fmt.Sprintf("ID=%s\nName=%s\nVersion=%s\nAuthor=%s\nDepends=%s\nInit=%v",
			m.ID, blankDash(m.Name), blankDash(m.Version), blankDash(m.Author), blankDash(m.Depends), keys), 0
	case "install":
		if len(args) < 2 {
			return "用法: mod install <file.zip>", 1
		}
		return modInstall(args[1])
	case "enable", "disable":
		if len(args) < 2 {
			return "用法: mod " + args[0] + " <id>", 1
		}
		id := args[1]
		if _, err := loadModInfo(id); err != nil {
			return err.Error(), 1
		}
		for i := range installedMods {
			if installedMods[i].ID == id {
				installedMods[i].Enabled = args[0] == "enable"
			}
		}
		saveEnabledMods()
		applyMods()
		return args[0] + " " + id, 0
	case "remove":
		if len(args) < 2 {
			return "用法: mod remove <id>", 1
		}
		dir, err := modDir(args[1])
		if err != nil {
			return err.Error(), 1
		}
		if err := os.RemoveAll(dir); err != nil {
			return "删除失败: " + err.Error(), 1
		}
		scanMods()
		saveEnabledMods()
		return "已删除 " + args[1], 0
	case "use":
		if len(args) < 2 {
			return "用法: mod use <id>", 1
		}
		m, err := loadModInfo(args[1])
		if err != nil {
			return err.Error(), 1
		}
		p := modResourcePath(m, "save")
		if p == "" {
			return "模组没有 init.r save= 指向的存档", 1
		}
		return loadSaveFromPath(p)
	case "build":
		if len(args) < 2 {
			return "用法: mod build <id> [--yes]", 1
		}
		m, err := loadModInfo(args[1])
		if err != nil {
			return err.Error(), 1
		}
		cmd, ok := m.Init["build"]
		if !ok || cmd == "" {
			return "模组没有 init.r build= 构建命令", 1
		}
		warn := modWarn(m)
		confirmed := false
		for _, a := range args[2:] {
			if a == "--yes" || a == "-y" {
				confirmed = true
			}
		}
		if !confirmed {
			return warn + "\n确认后执行: mod build " + m.ID + " --yes", 1
		}
		dir, _ := modDir(m.ID)
		c := exec.Command("sh", "-c", cmd)
		c.Dir = dir
		out, err := c.CombinedOutput()
		if err != nil {
			return "构建失败: " + err.Error() + "\n" + string(out), 1
		}
		return "构建完成\n" + string(out), 0
	}
	return "未知 mod 子命令", 1
}

func blankDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func modInstall(path string) (string, int) {
	root, err := modsRoot()
	if err != nil {
		return err.Error(), 1
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return "无法打开模组 zip: " + err.Error(), 1
	}
	defer zr.Close()

	id := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	id = strings.Map(func(r rune) rune {
		if r == '.' || r == '/' || r == '\\' || r == ':' {
			return '_'
		}
		return r
	}, id)
	if id == "" {
		return "无效的模组文件名", 1
	}
	dir := filepath.Join(root, id)
	if _, err := os.Stat(dir); err == nil {
		return "模组已存在: " + id, 1
	}
	total := int64(0)
	for _, f := range zr.File {
		name := filepath.Clean(strings.ReplaceAll(f.Name, "\\", "/"))
		if filepath.IsAbs(name) || strings.HasPrefix(name, "..") {
			return "模组包含非法路径，拒绝安装: " + f.Name, 1
		}
		total += int64(f.UncompressedSize64)
		if total > 128<<20 {
			return "模组超过 128MB，拒绝安装", 1
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "创建模组目录失败: " + err.Error(), 1
	}
	for _, f := range zr.File {
		name := filepath.Clean(strings.ReplaceAll(f.Name, "\\", "/"))
		target := filepath.Join(dir, name)
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return "解压失败: " + err.Error(), 1
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "解压失败: " + err.Error(), 1
		}
		rc, err := f.Open()
		if err != nil {
			return "解压失败: " + err.Error(), 1
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return "解压失败: " + err.Error(), 1
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if err != nil {
			return "解压失败: " + err.Error(), 1
		}
	}
	scanMods()
	for i := range installedMods {
		if installedMods[i].ID == id {
			installedMods[i].Enabled = true
		}
	}
	saveEnabledMods()
	applyMods()
	m, err := loadModInfo(id)
	if err != nil {
		return "已安装 " + id + "，但缺少 manifest（UI 将显示空白）", 0
	}
	return "已安装 " + id + "，manifest: " + blankDash(m.Name) + " v" + blankDash(m.Version) + "\n" + modWarn(m), 0
}
