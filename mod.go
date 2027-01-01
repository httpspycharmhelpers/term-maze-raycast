package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const modsDirName = "mods"
const modGameName = "term-maze-raycast"
const modAPIVersion = "1"

type ModInfo struct {
	ID       string
	Name     string
	Version  string
	Author   string
	Depends  string
	Type     string
	World    string
	Game     string
	API      string
	Enabled  bool
	Init     map[string]string
	Manifest map[string]string
}

type ModNPC struct {
	Name     string
	X, Y     int
	Dialogue string
}

var installedMods []ModInfo
var activeNPCs []ModNPC
var wasmNPCs []ModNPC

type modCommandSpec struct {
	ID          string
	Name        string
	Path        string
	Usage       string
	Terminal    bool
	Projection  bool
	X           int
	Y           int
	Cols        int
	Rows        int
	Interactive bool
	Args        []string
	ArgC        string
	ArgCPrefix  string
	ArgW        string
	ArgS        string
	ArgSDivX    int
	ArgSDivY    int
	ArgCols     string
	ArgRows     string
}

var interactiveCommandRunner func(path string, args []string) error

func allNPCs() []ModNPC {
	out := make([]ModNPC, 0, len(activeNPCs)+len(wasmNPCs))
	out = append(out, activeNPCs...)
	out = append(out, wasmNPCs...)
	return out
}

var activeModPack string

var modWallChars []rune
var modFloorChars []rune
var modCeilingChar rune

func modsRoot() (string, error) {
	home := os.Getenv("HOME")
	if home == "" {
		return "", fmt.Errorf("HOME directory not found")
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
		return "", fmt.Errorf("invalid mod ID")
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

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func modManifestFile(dir string) string {
	for _, name := range []string{"manifest", "manifest.txt", "manifest.json"} {
		if p := filepath.Join(dir, name); fileExists(p) {
			return p
		}
	}
	return ""
}

func modInitFile(dir string) string {
	for _, name := range []string{"init.r", "init.txt"} {
		if p := filepath.Join(filepath.Join(dir, "res"), name); fileExists(p) {
			return p
		}
	}
	return ""
}

func validateModDir(dir, id string) error {
	if modManifestFile(dir) == "" {
		return fmt.Errorf("mod %s is invalid: manifest is missing", id)
	}
	if modInitFile(dir) == "" {
		return fmt.Errorf("mod %s is invalid: res/init.r is missing", id)
	}
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func modCompatibilityError(m ModInfo) error {
	game := strings.ToLower(strings.TrimSpace(m.Game))
	if game != modGameName {
		return fmt.Errorf("mod %s is incompatible: game=%q, want %q", m.ID, blankDash(m.Game), modGameName)
	}
	api := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(m.API), "v"))
	if api != modAPIVersion {
		return fmt.Errorf("mod %s is incompatible: api=%q, want %q", m.ID, blankDash(m.API), modAPIVersion)
	}
	switch strings.ToLower(m.Type) {
	case "texture", "asset", "map", "ui", "story", "structure", "command", "bundle", "patch":
	default:
		return fmt.Errorf("mod %s has unknown type %q", m.ID, blankDash(m.Type))
	}
	return nil
}

func loadModInfo(id string) (ModInfo, error) {
	dir, err := modDir(id)
	if err != nil {
		return ModInfo{}, err
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return ModInfo{}, fmt.Errorf("no mod named %s", id)
	}
	if err := validateModDir(dir, id); err != nil {
		return ModInfo{}, err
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
	m.Type = strings.ToLower(mf["type"])
	if m.Type == "" {
		m.Type = "texture"
	}
	m.World = mf["world"]
	if m.World == "" {
		m.World = mf["save"]
	}
	if m.World == "" {
		m.World = m.Init["save"]
	}
	m.Game = firstNonEmpty(m.Init["game"], mf["game"])
	m.API = firstNonEmpty(m.Init["api"], mf["api"])
	if err := modCompatibilityError(m); err != nil {
		return ModInfo{}, err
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
	resetModPatches()
	for _, m := range installedMods {
		if !m.Enabled {
			continue
		}
		applyModThemePatch(modThemeFromKV(m))
		applyModInteractRule(modInteractFromKV(m))
		modStructures = append(modStructures, modStructuresFromKV(m)...)
		styleName := strings.ToLower(m.Init["style"])
		if styleName == "" {
			styleName = strings.ToLower(m.Manifest["style"])
		}
		if styleName != "" {
			if idx := uiStyleByName(styleName); idx >= 0 {
				found := false
				for _, existing := range modUIStyles {
					if existing == idx {
						found = true
						break
					}
				}
				if !found {
					modUIStyles = append(modUIStyles, idx)
				}
			}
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
		if p := modResourcePath(m, "music"); p != "" {
			if data, err := os.ReadFile(p); err == nil {
				gameMusic = append([]byte{}, data...)
				gameMusicName = filepath.Base(p)
			}
		}
		if p := modResourcePath(m, "wasm"); p != "" {
			if plugin, err := loadWasmMod(m.ID, p); err == nil {
				wasmNPCs = append(wasmNPCs, plugin.npcs...)
			}
		}
	}
	if len(modUIStyles) > 0 {
		modUIStyle = modUIStyles[0]
	}
	syncProjections()
}

func modWarn(m ModInfo) string {
	if cmd, ok := m.Init["build"]; ok && cmd != "" {
		return "WARNING: mod " + m.ID + " contains a build command. Only run 'mod build " + m.ID + "' if you trust it."
	}
	return ""
}

func cmdMod(args []string) (string, int) {
	if len(args) == 0 {
		return "Usage: mod list | info <id> | check <id> | commands [enabled] | rules | patches | rate <id> 1-5 [comment] | reviews [id] | install <file.zip> | enable <id> | disable <id> | remove <id> | use <id> | exit | build <id> [--yes]", 1
	}
	switch args[0] {
	case "list":
		if len(installedMods) == 0 {
			return "No mods installed", 0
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
			out = append(out, fmt.Sprintf("%s [%s/%s] %s v%s by %s deps:%s", m.ID, state, blankDash(m.Type), name, ver, author, deps))
		}
		return strings.Join(out, "\n"), 0
	case "info":
		if len(args) < 2 {
			return "Usage: mod info <id>", 1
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
		return fmt.Sprintf("ID=%s\nType=%s\nName=%s\nVersion=%s\nAuthor=%s\nDepends=%s\nGame=%s\nAPI=%s\nWorld=%s\nNPCs=%d\nInit=%v",
			m.ID, blankDash(m.Type), blankDash(m.Name), blankDash(m.Version), blankDash(m.Author), blankDash(m.Depends), blankDash(m.Game), blankDash(m.API), blankDash(m.World), len(loadModNPCs(m)), keys), 0
	case "check":
		if len(args) < 2 {
			return "Usage: mod check <id>", 1
		}
		m, err := loadModInfo(args[1])
		if err != nil {
			return err.Error(), 1
		}
		return modCheck(m)
	case "commands":
		return cmdModCommands(args[1:])
	case "rules":
		return "Key 5 interaction rules (priority ascending):\n" + interactRuleListing(), 0
	case "patches":
		var lines []string
		for _, m := range installedMods {
			if !m.Enabled {
				continue
			}
			lines = append(lines, fmt.Sprintf("%s: %s", m.ID, patchApplyDelay(m)))
		}
		return "Active patch layers: " + modPatchSummary() + "\n" + strings.Join(lines, "\n"), 0
	case "rate":
		return cmdModRate(args[1:])
	case "reviews":
		return cmdModReviews(args[1:])
	case "install":
		if len(args) < 2 {
			return "Usage: mod install <file.zip>", 1
		}
		return modInstall(args[1])
	case "enable", "disable":
		if len(args) < 2 {
			return "Usage: mod " + args[0] + " <id>", 1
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
		if args[0] == "enable" {
			m, err := loadModInfo(id)
			if err == nil {
				autoBuild := strings.EqualFold(firstNonEmpty(m.Init["auto_build"], m.Manifest["auto_build"]), "1") ||
					strings.EqualFold(firstNonEmpty(m.Init["auto_build"], m.Manifest["auto_build"]), "true") ||
					strings.EqualFold(firstNonEmpty(m.Init["auto_build"], m.Manifest["auto_build"]), "yes")
				if autoBuild {
					out, err := runModBuild(m)
					if err != nil {
						syncProjections()
						return "Enabled " + id + " but auto build failed: " + err.Error() + "\n" + out, 0
					}
					syncProjections()
					return "Enabled " + id + "\nAuto build complete\n" + out, 0
				}
			}
		}
		return args[0] + " " + id, 0
	case "remove":
		if len(args) < 2 {
			return "Usage: mod remove <id>", 1
		}
		dir, err := modDir(args[1])
		if err != nil {
			return err.Error(), 1
		}
		if err := os.RemoveAll(dir); err != nil {
			return "Remove failed: " + err.Error(), 1
		}
		scanMods()
		saveEnabledMods()
		return "Removed " + args[1], 0
	case "use":
		if len(args) < 2 {
			return "Usage: mod use <id>", 1
		}
		m, err := loadModInfo(args[1])
		if err != nil {
			return err.Error(), 1
		}
		return enterModPack(m)
	case "exit":
		return exitModPack()
	case "build":
		if len(args) < 2 {
			return "Usage: mod build <id> [--yes]", 1
		}
		m, err := loadModInfo(args[1])
		if err != nil {
			return err.Error(), 1
		}
		if firstNonEmpty(m.Init["build"], m.Manifest["build"]) == "" {
			return "Mod has no init.r build= command", 1
		}
		warn := modWarn(m)
		confirmed := false
		for _, a := range args[2:] {
			if a == "--yes" || a == "-y" {
				confirmed = true
			}
		}
		if !confirmed {
			return warn + "\nTo run: mod build " + m.ID + " --yes", 1
		}
		out, err := runModBuild(m)
		if err != nil {
			return "Build failed: " + err.Error() + "\n" + out, 1
		}
		return "Build complete\n" + out, 0
	}
	return "Unknown mod subcommand", 1
}

func modRootAssetPath(m ModInfo, rel string) string {
	clean := filepath.Clean(strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/"))
	if clean == "." || filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return ""
	}
	dir, err := modDir(m.ID)
	if err != nil {
		return ""
	}
	p := filepath.Join(dir, clean)
	if fileExists(p) {
		return p
	}
	return ""
}

func modCheck(m ModInfo) (string, int) {
	var problems []string
	if err := modCompatibilityError(m); err != nil {
		problems = append(problems, err.Error())
	}
	for _, key := range []string{"wall", "floor", "ceiling", "egg", "music", "npcs", "wasm", "structures"} {
		if strings.TrimSpace(m.Init[key]) != "" && modResourcePath(m, key) == "" {
			problems = append(problems, "resource missing: res/"+m.Init[key])
		}
	}
	if strings.EqualFold(m.Type, "map") {
		world := firstNonEmpty(m.Init["world"], m.Init["save"], m.Manifest["world"], m.Manifest["save"])
		if world == "" || (modRootAssetPath(m, world) == "" && modResourcePath(m, world) == "") {
			problems = append(problems, "map mod world save is missing")
		}
	}
	if len(modCommandNames(m)) > 0 && modExecutablePath(m) == "" {
		problems = append(problems, "mod declares command but exec path is missing")
	}
	if len(problems) > 0 {
		return "Mod check failed:\n- " + strings.Join(problems, "\n- "), 1
	}
	build := firstNonEmpty(m.Init["build"], m.Manifest["build"])
	if build == "" {
		build = "-"
	}
	commands := strings.Join(modCommandNames(m), ",")
	if commands == "" {
		commands = "-"
	}
	score, notes := modPlayabilityScore(m)
	verdict := "needs work"
	if score >= 80 {
		verdict = "great"
	} else if score >= 60 {
		verdict = "playable"
	}
	out := fmt.Sprintf("Mod %s compatible: type=%s game=%s api=%s patch=%s build=%s commands=%s", m.ID, m.Type, m.Game, m.API, patchApplyDelay(m), build, commands)
	out += fmt.Sprintf("\nPlayability score: %d/100 (%s)", score, verdict)
	if len(notes) > 0 {
		out += "\nNotes: " + strings.Join(notes, "; ")
	}
	return out, 0
}

func cmdMode(args []string) (string, int) {
	return cmdMod(args)
}

func parseDivisors(v string) (int, int) {
	parts := strings.Split(strings.TrimSpace(v), "x")
	if len(parts) != 2 {
		return 0, 0
	}
	a, err1 := strconv.Atoi(parts[0])
	b, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || a <= 0 || b <= 0 {
		return 0, 0
	}
	return a, b
}

func blankDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func modCommandNames(m ModInfo) []string {
	raw := firstNonEmpty(m.Init["command"], m.Init["commands"], m.Manifest["command"], m.Manifest["commands"])
	fields := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
	var out []string
	seen := map[string]bool{}
	for _, name := range fields {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

func modExecutablePath(m ModInfo) string {
	rel := firstNonEmpty(m.Init["exec"], m.Init["binary"], m.Manifest["exec"])
	if rel == "" {
		return ""
	}
	if p := modRootAssetPath(m, rel); p != "" {
		return p
	}
	if p := modResourcePath(m, rel); p != "" {
		return p
	}
	return ""
}

func enabledModCommands() map[string]modCommandSpec {
	out := map[string]modCommandSpec{}
	// WASM layer-3 commands registered by enabled plugins.
	for _, p := range loadedWasmPlugins {
		enabled := false
		for _, m := range installedMods {
			if m.ID == p.id && m.Enabled {
				enabled = true
				break
			}
		}
		if !enabled {
			continue
		}
		for name, wc := range p.commands {
			out[name] = modCommandSpec{
				ID: p.id, Name: name, Usage: wc.Usage,
				Path: "__wasm__", Interactive: false,
			}
		}
	}
	projByID := map[string]projectionWanted{}
	for _, w := range wantedProjections() {
		projByID[w.id] = w
	}
	for _, m := range installedMods {
		if !m.Enabled {
			continue
		}
		path := modExecutablePath(m)
		if path == "" {
			continue
		}
		terminal := isModFlag(firstNonEmpty(m.Init["terminal"], m.Manifest["terminal"]))
		var args []string
		for _, a := range strings.Fields(firstNonEmpty(m.Init["args"], m.Manifest["args"])) {
			args = append(args, a)
		}
		spec := modCommandSpec{
			ID: m.ID, Path: path, Terminal: terminal, Args: args,
			Usage:      firstNonEmpty(m.Init["usage"], m.Manifest["usage"]),
			ArgC:       firstNonEmpty(m.Init["arg_c"], m.Manifest["arg_c"]),
			ArgCPrefix: firstNonEmpty(m.Init["arg_c_prefix"], m.Manifest["arg_c_prefix"]),
			ArgW:       firstNonEmpty(m.Init["arg_w"], m.Manifest["arg_w"]),
			ArgS:       firstNonEmpty(m.Init["arg_s"], m.Manifest["arg_s"]),
			ArgCols:    firstNonEmpty(m.Init["arg_cols"], m.Manifest["arg_cols"]),
			ArgRows:    firstNonEmpty(m.Init["arg_rows"], m.Manifest["arg_rows"]),
		}
		if div := firstNonEmpty(m.Init["arg_s_div"], m.Manifest["arg_s_div"]); div != "" {
			spec.ArgSDivX, spec.ArgSDivY = parseDivisors(div)
		}
		if w, ok := projByID[m.ID]; ok {
			spec.Projection, spec.X, spec.Y = true, w.x, w.y
			spec.Cols, spec.Rows, spec.Interactive = w.cols, w.rows, w.interactive
		}
		for _, name := range modCommandNames(m) {
			spec.Name = name
			out[name] = spec
		}
	}
	return out
}

func findEnabledModCommand(name string) (modCommandSpec, bool) {
	spec, ok := enabledModCommands()[name]
	return spec, ok
}

func runModCommand(spec modCommandSpec, args []string, stdin []byte) cmdResult {
	if spec.Path == "__wasm__" {
		if wc, ok := modWasmCommands[spec.Name]; ok {
			out, code := wc.Run(args)
			return cmdResult{text: out, code: code}
		}
		return cmdResult{text: spec.Name + ": WASM command not loaded", code: 127}
	}
	if !fileExists(spec.Path) {
		return cmdResult{text: spec.Name + ": executable missing; run 'mod build " + spec.ID + " --yes'", code: 127}
	}
	if spec.Projection {
		return runProjectionModCommand(spec, args)
	}
	if spec.Terminal {
		var err error
		if interactiveCommandRunner != nil {
			err = interactiveCommandRunner(spec.Path, append(append([]string{}, spec.Args...), args...))
		} else {
			c := exec.Command(spec.Path, append(append([]string{}, spec.Args...), args...)...)
			c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
			err = c.Run()
		}
		if err != nil {
			return cmdResult{text: spec.Name + ": " + err.Error(), code: 1}
		}
		return cmdResult{text: "", code: 0}
	}
	c := exec.Command(spec.Path, append(append([]string{}, spec.Args...), args...)...)
	c.Dir = filepath.Dir(spec.Path)
	c.Stdin = bytes.NewReader(stdin)
	out, err := c.CombinedOutput()
	if err != nil {
		return cmdResult{text: string(out) + "\n" + err.Error(), code: 1}
	}
	return cmdResult{text: string(out), code: 0}
}

func runModBuild(m ModInfo) (string, error) {
	cmd := firstNonEmpty(m.Init["build"], m.Manifest["build"])
	if cmd == "" {
		return "", fmt.Errorf("mod has no init.r build= command")
	}
	dir, err := modDir(m.ID)
	if err != nil {
		return "", err
	}
	c := exec.Command("sh", "-c", cmd)
	c.Dir = dir
	out, err := c.CombinedOutput()
	return string(out), err
}

func modInstall(path string) (string, int) {
	root, err := modsRoot()
	if err != nil {
		return err.Error(), 1
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return "Cannot open mod zip: " + err.Error(), 1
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
		return "Invalid mod filename", 1
	}
	dir := filepath.Join(root, id)
	if _, err := os.Stat(dir); err == nil {
		return "Mod already exists: " + id, 1
	}
	total := int64(0)
	names := map[string]bool{}
	for _, f := range zr.File {
		name := filepath.Clean(strings.ReplaceAll(f.Name, "\\", "/"))
		if filepath.IsAbs(name) || strings.HasPrefix(name, "..") {
			return "Mod contains illegal path, refused: " + f.Name, 1
		}
		total += int64(f.UncompressedSize64)
		if total > 128<<20 {
			return "Mod larger than 128MB, refused", 1
		}
		names[name] = true
	}
	if !names["manifest"] && !names["manifest.txt"] && !names["manifest.json"] {
		return "Mod is invalid: manifest is missing", 1
	}
	if !names["res/init.r"] && !names["res/init.txt"] {
		return "Mod is invalid: res/init.r is missing", 1
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "Cannot create mod directory: " + err.Error(), 1
	}
	for _, f := range zr.File {
		name := filepath.Clean(strings.ReplaceAll(f.Name, "\\", "/"))
		target := filepath.Join(dir, name)
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return "Extract failed: " + err.Error(), 1
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "Extract failed: " + err.Error(), 1
		}
		rc, err := f.Open()
		if err != nil {
			return "Extract failed: " + err.Error(), 1
		}
		mode := os.FileMode(0o644)
		if f.Mode()&0o111 != 0 {
			mode = 0o755
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
		if err != nil {
			rc.Close()
			return "Extract failed: " + err.Error(), 1
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if err != nil {
			return "Extract failed: " + err.Error(), 1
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
		_ = os.RemoveAll(dir)
		scanMods()
		saveEnabledMods()
		return "Install failed: " + err.Error(), 1
	}
	autoBuild := strings.EqualFold(firstNonEmpty(m.Init["auto_build"], m.Manifest["auto_build"]), "1") ||
		strings.EqualFold(firstNonEmpty(m.Init["auto_build"], m.Manifest["auto_build"]), "true") ||
		strings.EqualFold(firstNonEmpty(m.Init["auto_build"], m.Manifest["auto_build"]), "yes")
	note := ""
	if autoBuild {
		out, err := runModBuild(m)
		if err != nil {
			syncProjections()
			return "Installed " + id + " but auto build failed: " + err.Error() + "\n" + out, 0
		}
		syncProjections()
		note = "Auto build complete\n" + out
	}
	return "Installed " + id + ", manifest: " + blankDash(m.Name) + " v" + blankDash(m.Version) + "\n" + modWarn(m) + note, 0
}

func loadModNPCs(m ModInfo) []ModNPC {
	p := modResourcePath(m, "npcs")
	if p == "" {
		return nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var out []ModNPC
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		parts := strings.SplitN(line, "|", 4)
		if len(parts) < 4 {
			continue
		}
		x, err1 := strconv.Atoi(strings.TrimSpace(parts[1]))
		y, err2 := strconv.Atoi(strings.TrimSpace(parts[2]))
		if err1 != nil || err2 != nil {
			continue
		}
		out = append(out, ModNPC{Name: strings.TrimSpace(parts[0]), X: x, Y: y, Dialogue: strings.TrimSpace(parts[3])})
	}
	return out
}

type gameStateBackup struct {
	gameMap        Map
	worldFloors    map[int]Map
	floorDoors     map[int][]Door
	doors          []Door
	currentFloor   int
	floorCount     int
	defaultSize    int
	coreTaken      bool
	gameWon        bool
	worldMode      bool
	mazeSize       int
	openMode       bool
	shards         [shardCount]bool
	player         Player
	settings       Settings
	wallStyle      int
	wallImages     []WallImage
	videos         []Video
	modWallChars   []rune
	modFloorChars  []rune
	modCeilingChar rune
	eggPattern     [8][8]rune
	uiStyle        int
	modUIStyle     int
	modUIStyles    []int
}

var savedGameState *gameStateBackup

func snapshotGameState() *gameStateBackup {
	b := &gameStateBackup{
		gameMap: gameMap, worldFloors: worldFloors, floorDoors: floorDoors, doors: doors,
		currentFloor: currentFloor, floorCount: floorCount, defaultSize: defaultFloorSize,
		coreTaken: coreTaken, gameWon: gameWon, worldMode: worldMode, mazeSize: mazeSize,
		openMode: openMode, shards: shards, player: player, settings: settings,
		wallStyle: wallStyle, wallImages: wallImages, videos: videos,
		modWallChars: append([]rune{}, modWallChars...), modFloorChars: append([]rune{}, modFloorChars...),
		modCeilingChar: modCeilingChar, uiStyle: uiStyle, modUIStyle: modUIStyle,
		modUIStyles: append([]int{}, modUIStyles...),
	}
	if len(eggPatterns) > 1 {
		b.eggPattern = eggPatterns[1]
	}
	return b
}

func restoreGameState(b *gameStateBackup) {
	gameMap, worldFloors, floorDoors, doors = b.gameMap, b.worldFloors, b.floorDoors, b.doors
	currentFloor, floorCount, defaultFloorSize = b.currentFloor, b.floorCount, b.defaultSize
	coreTaken, gameWon, worldMode, mazeSize, openMode = b.coreTaken, b.gameWon, b.worldMode, b.mazeSize, b.openMode
	shards, player, settings = b.shards, b.player, b.settings
	wallStyle, wallImages, videos = b.wallStyle, b.wallImages, b.videos
	modWallChars, modFloorChars, modCeilingChar = b.modWallChars, b.modFloorChars, b.modCeilingChar
	if len(eggPatterns) > 1 {
		eggPatterns[1] = b.eggPattern
	}
	uiStyle, modUIStyle = b.uiStyle, b.modUIStyle
	modUIStyles = append([]int{}, b.modUIStyles...)
}

func enterModPack(m ModInfo) (string, int) {
	p := modResourcePath(m, "save")
	if p == "" || m.World != "" {
		if root, err := modDir(m.ID); err == nil && m.World != "" {
			candidate := filepath.Clean(strings.ReplaceAll(m.World, "\\", "/"))
			if !filepath.IsAbs(candidate) && !strings.HasPrefix(candidate, "..") {
				p = filepath.Join(root, candidate)
			}
		}
	}
	if p == "" {
		return "Map mod has no save resource", 1
	}
	if _, err := os.Stat(p); err != nil {
		return "Map save missing: " + err.Error(), 1
	}
	if savedGameState == nil {
		savedGameState = snapshotGameState()
	}
	activeModPack = m.ID
	activeNPCs = loadModNPCs(m)
	out, code := loadSaveFromPath(p)
	if code != 0 {
		activeModPack, activeNPCs = "", nil
		restoreGameState(savedGameState)
		savedGameState = nil
		return out, code
	}
	return "Entered map mod " + m.ID + " (use 'mod exit' to return)\n" + out, 0
}

func exitModPack() (string, int) {
	if savedGameState == nil {
		return "No active map mod", 1
	}
	restoreGameState(savedGameState)
	savedGameState = nil
	activeModPack = ""
	activeNPCs = nil
	return "Exited map mod; original world restored", 0
}
