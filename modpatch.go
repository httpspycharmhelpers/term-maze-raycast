package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Mod patch layers:
//  1. declarative resources (theme / UI / wall glyphs / structures / save)
//  2. declared commands & external executables / projections
//  3. WASM sandboxed gameplay code (story / structures / commands / rules)
//
// The game binary never changes when a patch is installed; applyMods() rebuilds
// these overlay layers so enabling/disabling a mod behaves like a patch pack.

type modThemePatch struct {
	ID         string
	Base       string
	Name       string
	Desc       string
	Mono       bool
	FGMode     bool
	Wall       [5]rune
	Floor      []rune
	Ceiling    rune
	DoorFrame  rune
	DoorCenter rune
	StairUp    rune
	StairDown  rune
	Core       rune
	Egg        rune
	WallRGB    uint32
	EdgeRGB    uint32
	FloorRGB   uint32
	CeilRGB    uint32
	AccentRGB  uint32
	SpecialRGB uint32
	Effect     string
}

var modThemeActive *theme
var modThemePatches []modThemePatch
var modThemeBaseline string

// Interaction rules for key 5. Lower priority number wins; core door/egg are
// 100/200 so a mod declaring interact_priority=10 can take over cleanly.
type modInteractRule struct {
	ID         string
	Priority   int
	Target     string // door | egg | media | x11 | custom
	When       string // door | egg | media | x11 | always | "" (ambient fallback)
	Fullscreen bool
	ExitKey    string
	Hint       string
	Action     string
	Args       []string
	ExecPath   string
}

// Ambient custom rules run after core door/media/egg interactions so a story
// or UI patch can never hijack key 5 and block opening doors.
const ambientInteractPriority = 300

var modInteractRules []modInteractRule

// Mod-declared structure templates, usable by the map generator.
type modStructureTemplate struct {
	ID      string
	ModID   string
	Name    string
	Kind    string // hall | ring | pillar | pyramid | vault | shrine | cavern | custom
	Weight  int
	MinSize int
	MaxSize int
	Pattern []string
	Script  string
}

var modStructures []modStructureTemplate

// WASM-declared commands handled inside the sandbox.
type modWasmCommand struct {
	ModID string
	Name  string
	Usage string
	Run   func(args []string) (string, int)
}

var modWasmCommands map[string]modWasmCommand

func parseHexRGB(s string) (uint32, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(s), "#"))
	if len(s) != 6 {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, false
	}
	return uint32(v), true
}

func firstRune(s string, fallback rune) rune {
	r := []rune(s)
	if len(r) == 0 {
		return fallback
	}
	return r[0]
}

func modThemeFromKV(m ModInfo) *modThemePatch {
	kv := m.Init
	baseID := firstNonEmpty(kv["theme"], kv["theme_base"], m.Manifest["theme"])
	if baseID == "" {
		return nil
	}
	t, ok := themeByName(baseID)
	if !ok {
		return nil
	}
	p := &modThemePatch{
		ID:         m.ID,
		Base:       t.ID,
		Name:       firstNonEmpty(kv["theme_name"], m.Manifest["theme_name"], m.Name),
		Desc:       firstNonEmpty(kv["theme_desc"], m.Manifest["theme_desc"], t.Desc),
		Mono:       t.Mono,
		FGMode:     t.FGMode,
		Wall:       t.Wall,
		Floor:      append([]rune{}, t.Floor...),
		Ceiling:    t.Ceiling,
		DoorFrame:  t.DoorFrame,
		DoorCenter: t.DoorCenter,
		StairUp:    t.StairUp,
		StairDown:  t.StairDown,
		Core:       t.Core,
		Egg:        t.Egg,
		WallRGB:    t.WallRGB,
		EdgeRGB:    t.EdgeRGB,
		FloorRGB:   t.FloorRGB,
		CeilRGB:    t.CeilRGB,
		AccentRGB:  t.AccentRGB,
		SpecialRGB: t.SpecialRGB,
		Effect:     t.Effect,
	}
	if v := strings.ToLower(kv["theme_mono"]); v == "1" || v == "true" || v == "yes" {
		p.Mono, p.FGMode = true, false
	}
	if v := strings.ToLower(kv["theme_fg"]); v == "1" || v == "true" || v == "yes" {
		p.Mono, p.FGMode = false, true
	}
	if c, ok := parseHexRGB(kv["theme_wall_rgb"]); ok {
		p.WallRGB, p.FGMode = c, true
		p.Mono = false
	}
	if c, ok := parseHexRGB(kv["theme_edge_rgb"]); ok {
		p.EdgeRGB = c
	}
	if c, ok := parseHexRGB(kv["theme_floor_rgb"]); ok {
		p.FloorRGB = c
	}
	if c, ok := parseHexRGB(kv["theme_ceil_rgb"]); ok {
		p.CeilRGB = c
	}
	if c, ok := parseHexRGB(kv["theme_accent_rgb"]); ok {
		p.AccentRGB = c
	}
	if c, ok := parseHexRGB(kv["theme_special_rgb"]); ok {
		p.SpecialRGB = c
	}
	if v := kv["theme_wall"]; v != "" {
		r := []rune(v)
		for i := 0; i < len(p.Wall) && i < len(r); i++ {
			p.Wall[i] = r[i]
		}
	}
	if v := kv["theme_floor"]; v != "" {
		p.Floor = []rune(v)
	}
	if v := kv["theme_ceiling"]; v != "" {
		p.Ceiling = firstRune(v, p.Ceiling)
	}
	if v := kv["theme_effect"]; v != "" {
		p.Effect = strings.ToLower(strings.TrimSpace(v))
	}
	if p.Mono {
		p.FGMode = false
	}
	return p
}

func (p modThemePatch) asTheme() theme {
	return theme{
		ID: p.ID, Name: p.Name, Desc: p.Desc, Mono: p.Mono, FGMode: p.FGMode,
		Wall: p.Wall, Floor: p.Floor, Ceiling: p.Ceiling,
		DoorFrame: p.DoorFrame, DoorCenter: p.DoorCenter,
		StairUp: p.StairUp, StairDown: p.StairDown, Core: p.Core, Egg: p.Egg,
		WallRGB: p.WallRGB, EdgeRGB: p.EdgeRGB, FloorRGB: p.FloorRGB,
		CeilRGB: p.CeilRGB, AccentRGB: p.AccentRGB, SpecialRGB: p.SpecialRGB,
		Effect: p.Effect,
	}
}

func modInteractFromKV(m ModInfo) *modInteractRule {
	target := strings.ToLower(strings.TrimSpace(firstNonEmpty(m.Init["interact_target"], m.Manifest["interact_target"])))
	prioRaw := firstNonEmpty(m.Init["interact_priority"], m.Manifest["interact_priority"])
	hasPriority := prioRaw != ""
	prio := 150
	if hasPriority {
		if n, err := strconv.Atoi(prioRaw); err == nil {
			prio = n
		}
	}
	if target == "" && !hasPriority && firstNonEmpty(m.Init["interact_fullscreen"], m.Init["interact_action"]) == "" {
		return nil
	}
	if target == "" {
		target = "custom"
	}
	when := strings.ToLower(strings.TrimSpace(firstNonEmpty(m.Init["interact_when"], m.Manifest["interact_when"])))
	r := &modInteractRule{
		ID:         m.ID,
		Priority:   prio,
		Target:     target,
		When:       when,
		Fullscreen: isModFlag(firstNonEmpty(m.Init["interact_fullscreen"], m.Manifest["interact_fullscreen"])),
		ExitKey:    strings.ToUpper(firstNonEmpty(m.Init["interact_exit"], m.Manifest["interact_exit"], "ESC")),
		Hint:       firstNonEmpty(m.Init["interact_hint"], m.Manifest["interact_hint"]),
		Action:     firstNonEmpty(m.Init["interact_action"], m.Manifest["interact_action"]),
		Args:       strings.Fields(firstNonEmpty(m.Init["interact_args"], m.Manifest["interact_args"])),
		ExecPath:   modExecutablePath(m),
	}
	if target == "custom" && when == "" && r.Priority < ambientInteractPriority {
		r.Priority = ambientInteractPriority
	}
	return r
}

func modStructuresFromKV(m ModInfo) []modStructureTemplate {
	path := modResourcePath(m, "structures")
	if path == "" {
		path = modRootAssetPath(m, firstNonEmpty(m.Init["structures"], m.Manifest["structures"]))
	}
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []modStructureTemplate
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		// name|kind|weight|minSize|maxSize
		parts := strings.Split(line, "|")
		if len(parts) < 6 {
			continue
		}
		weight, e1 := strconv.Atoi(strings.TrimSpace(parts[2]))
		minSz, e2 := strconv.Atoi(strings.TrimSpace(parts[3]))
		maxSz, e3 := strconv.Atoi(strings.TrimSpace(parts[4]))
		if e1 != nil || e2 != nil || e3 != nil || weight <= 0 {
			continue
		}
		out = append(out, modStructureTemplate{
			ID:      strings.TrimSpace(parts[0]),
			ModID:   m.ID,
			Name:    strings.TrimSpace(parts[0]),
			Kind:    strings.ToLower(strings.TrimSpace(parts[1])),
			Weight:  weight,
			MinSize: minSz,
			MaxSize: maxSz,
			Pattern: strings.Split(strings.TrimSpace(parts[5]), "/"),
		})
	}
	return out
}

func resetModPatches() {
	closeWasmPlugins()
	if modThemeBaseline != "" {
		currentThemeID = modThemeBaseline
		modThemeBaseline = ""
	}
	modThemeActive = nil
	modThemePatches = nil
	modInteractRules = nil
	modStructures = nil
	modWasmCommands = nil
	modUIStyle, modUIStyles = -1, nil
	modWallChars, modFloorChars, modCeilingChar = nil, nil, 0
	wasmNPCs = nil
	wasmLogLines = nil
	if len(eggPatterns) > 1 {
		eggPatterns[1] = [8][8]rune{}
	}
	gameMusic = nil
	gameMusicName = ""
}

func applyModThemePatch(p *modThemePatch) {
	if p == nil {
		return
	}
	t := p.asTheme()
	if modThemeBaseline == "" && currentThemeID != t.ID {
		modThemeBaseline = currentThemeID
	}
	modThemePatches = append(modThemePatches, *p)
	modThemeActive = &t
	currentThemeID = t.ID
}

func applyModInteractRule(r *modInteractRule) {
	if r == nil {
		return
	}
	rule := *r
	if rule.Target == "custom" && rule.When == "" && rule.Priority < ambientInteractPriority {
		rule.Priority = ambientInteractPriority
	}
	modInteractRules = append(modInteractRules, rule)
}

func patchApplyDelay(m ModInfo) string {
	v := strings.ToLower(strings.TrimSpace(firstNonEmpty(m.Init["patch"], m.Manifest["patch"])))
	if v == "restart" || v == "reboot" {
		return "restart"
	}
	return "instant"
}

func modPatchSummary() string {
	var parts []string
	if modThemeActive != nil {
		parts = append(parts, "theme="+modThemeActive.ID)
	}
	if len(modInteractRules) > 0 {
		parts = append(parts, fmt.Sprintf("interact=%d", len(modInteractRules)))
	}
	if len(modStructures) > 0 {
		parts = append(parts, fmt.Sprintf("structures=%d", len(modStructures)))
	}
	if len(modWasmCommands) > 0 {
		parts = append(parts, fmt.Sprintf("wasm_cmds=%d", len(modWasmCommands)))
	}
	if len(parts) == 0 {
		return "no active patches"
	}
	return strings.Join(parts, " ")
}

// ---- key 5 interaction rules ----

type interactRule struct {
	ID       string
	Priority int
	Hint     string
	Run      func() bool
}

func coreInteractRules() []interactRule {
	return []interactRule{
		{
			ID: "core:door", Priority: 100, Hint: "toggle door ahead",
			Run: func() bool {
				x, y, ok := frontCell()
				if !ok || doorIdxAt(x, y) < 0 {
					return false
				}
				return toggleDoorAhead()
			},
		},
		{
			ID: "core:media", Priority: 110, Hint: "fullscreen wall media (ESC exits)",
			Run: func() bool {
				if x, y, ok := frontCell(); ok && enterFullscreenMedia(x, y) {
					setStatus("Fullscreen wall media (ESC to exit)")
					return true
				}
				return false
			},
		},
		{ID: "core:egg", Priority: 200, Hint: "search ruins wall", Run: interactEggWall},
	}
}

// interactWhenMet gates a mod rule on the object directly in front of the player,
// so a high-priority mod rule that only applies near a door/rune/media falls
// through when that object is absent.
func interactWhenMet(when string) bool {
	switch strings.ToLower(strings.TrimSpace(when)) {
	case "", "always":
		return true
	case "door":
		x, y, ok := frontCell()
		return ok && doorIdxAt(x, y) >= 0
	case "egg":
		x, y, ok := frontCell()
		return ok && gameMap.EggAt(x, y) > 0 && gameMap.ClaimedAt(x, y) == 0
	case "media":
		x, y, ok := frontCell()
		if !ok {
			return false
		}
		_, _, im := imgLinkAt(x, y)
		return im != nil
	case "x11":
		x, y, ok := frontCell()
		return ok && projectionFrameAt(x, y) != nil
	}
	return false
}

func allInteractRules() []interactRule {
	rules := coreInteractRules()
	for _, r := range modInteractRules {
		rule := r
		rules = append(rules, interactRule{
			ID: rule.ID, Priority: rule.Priority, Hint: rule.Hint,
			Run: func() bool {
				if !interactWhenMet(rule.When) {
					return false
				}
				return runModInteractRule(rule)
			},
		})
	}
	sort.SliceStable(rules, func(i, j int) bool {
		return rules[i].Priority < rules[j].Priority
	})
	return rules
}

func runModInteractRule(r modInteractRule) bool {
	switch r.Target {
	case "media", "x11":
		if x, y, ok := frontCell(); ok {
			if enterFullscreenMedia(x, y) {
				msg := "Fullscreen " + r.Target + " (" + r.ExitKey + " to exit)"
				if r.Hint != "" {
					msg = r.Hint
				}
				setStatus(msg)
				return true
			}
		}
		return false
	case "door":
		return toggleDoorAhead()
	case "egg":
		return interactEggWall()
	case "custom":
		if r.Action == "" && r.ExecPath == "" {
			return false
		}
		argv := r.Args
		if r.Action != "" {
			argv = append([]string{}, strings.Fields(r.Action)...)
			argv = append(argv, r.Args...)
		} else if r.ExecPath != "" {
			argv = append([]string{r.ExecPath}, r.Args...)
		}
		if len(argv) == 0 {
			return false
		}
		if strings.HasPrefix(argv[0], "src/") || strings.HasPrefix(argv[0], "./") {
			if dir, err := modDir(r.ID); err == nil {
				argv[0] = filepath.Join(dir, argv[0])
			}
		}
		c := exec.Command(argv[0], argv[1:]...)
		c.Dir = os.Getenv("HOME")
		out, err := c.CombinedOutput()
		if err != nil {
			setStatus(r.ID + ": " + strings.TrimSpace(string(out) + " " + err.Error()))
			return true
		}
		msg := strings.TrimSpace(string(out))
		if r.Hint != "" {
			msg = r.Hint + " " + msg
		}
		if msg != "" {
			setStatus(msg)
		}
		return true
	}
	return false
}

func interactRuleListing() string {
	var lines []string
	for _, r := range allInteractRules() {
		hint := r.Hint
		if hint == "" {
			hint = r.ID
		}
		lines = append(lines, fmt.Sprintf("%3d  %-18s %s", r.Priority, r.ID, hint))
	}
	return strings.Join(lines, "\n")
}

// ---- JSON API for WASM layer 3 patches ----

type wasmPatchTheme struct {
	ID      string `json:"id"`
	Base    string `json:"base"`
	Name    string `json:"name"`
	Desc    string `json:"desc"`
	Mono    bool   `json:"mono"`
	FGMode  bool   `json:"fg"`
	Wall    string `json:"wall"`
	Floor   string `json:"floor"`
	Ceiling string `json:"ceiling"`
	WallRGB string `json:"wall_rgb"`
	EdgeRGB string `json:"edge_rgb"`
	Effect  string `json:"effect"`
}

type wasmPatchStructure struct {
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Weight  int      `json:"weight"`
	MinSize int      `json:"min_size"`
	MaxSize int      `json:"max_size"`
	Pattern []string `json:"pattern"`
}

type wasmPatchInteract struct {
	Priority   int      `json:"priority"`
	Target     string   `json:"target"`
	When       string   `json:"when"`
	Fullscreen bool     `json:"fullscreen"`
	ExitKey    string   `json:"exit_key"`
	Hint       string   `json:"hint"`
	Action     string   `json:"action"`
	Args       []string `json:"args"`
}

type wasmPatchCommand struct {
	Name  string `json:"name"`
	Usage string `json:"usage"`
}

func applyWasmThemeJSON(id string, raw string) error {
	var v wasmPatchTheme
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return err
	}
	baseID := v.Base
	if baseID == "" {
		baseID = "mono"
	}
	t, ok := themeByName(baseID)
	if !ok {
		return fmt.Errorf("unknown base theme %q", baseID)
	}
	p := modThemePatch{
		ID: id, Base: t.ID, Name: firstNonEmpty(v.Name, id), Desc: v.Desc,
		Mono: v.Mono, FGMode: v.FGMode, Wall: t.Wall, Floor: append([]rune{}, t.Floor...),
		Ceiling: t.Ceiling, DoorFrame: t.DoorFrame, DoorCenter: t.DoorCenter,
		StairUp: t.StairUp, StairDown: t.StairDown, Core: t.Core, Egg: t.Egg,
		WallRGB: t.WallRGB, EdgeRGB: t.EdgeRGB, FloorRGB: t.FloorRGB,
		CeilRGB: t.CeilRGB, AccentRGB: t.AccentRGB, SpecialRGB: t.SpecialRGB,
		Effect: v.Effect,
	}
	if !v.Mono && v.FGMode {
		p.Mono = false
	} else if v.Mono {
		p.FGMode = false
	}
	if c, ok := parseHexRGB(v.WallRGB); ok {
		p.WallRGB, p.Mono, p.FGMode = c, false, true
	}
	if c, ok := parseHexRGB(v.EdgeRGB); ok {
		p.EdgeRGB = c
	}
	if v.Wall != "" {
		r := []rune(v.Wall)
		for i := 0; i < len(p.Wall) && i < len(r); i++ {
			p.Wall[i] = r[i]
		}
	}
	if v.Floor != "" {
		p.Floor = []rune(v.Floor)
	}
	if v.Ceiling != "" {
		p.Ceiling = firstRune(v.Ceiling, p.Ceiling)
	}
	if p.Mono {
		p.FGMode = false
	}
	applyModThemePatch(&p)
	return nil
}
