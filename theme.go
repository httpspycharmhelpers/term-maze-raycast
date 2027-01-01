package main

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
)

// Color is packed 0xRRGGBB. 0 means "no color" (plain terminal text).
type theme struct {
	ID          string
	Name        string
	Desc        string
	Mono        bool   // emit no ANSI color at all
	FGMode      bool   // colorRows are foreground glyph colors, not background tiles
	Wall        [5]rune // vertical, horizontal, pitch-up, pitch-down, corner
	Floor       []rune // near -> far ground ramp
	Ceiling     rune
	DoorFrame   rune
	DoorCenter  rune
	StairUp     rune
	StairDown   rune
	Core        rune
	Egg         rune
	WallRGB     uint32
	EdgeRGB     uint32
	FloorRGB    uint32
	CeilRGB     uint32
	AccentRGB   uint32
	SpecialRGB  uint32
	Effect      string // "", "snow", "fireworks", "garland"
}

var themes = []theme{
	{
		ID: "mono", Name: "Monochrome", Desc: "Pure 7-bit ASCII, zero ANSI color",
		Mono: true,
		Wall: [5]rune{'|', '_', '/', '\\', '+'}, Floor: []rune{',', '.', ':', '-'},
		Ceiling: ' ', DoorFrame: '|', DoorCenter: '+', StairUp: '/', StairDown: '\\', Core: '@', Egg: '%',
	},
	{
		ID: "classic", Name: "Classic Stone", Desc: "Warm sandstone, foreground glyph color",
		FGMode: true,
		Wall: [5]rune{'|', '_', '/', '\\', '+'}, Floor: []rune{',', '.', ':', '-'},
		Ceiling: 'o', DoorFrame: '|', DoorCenter: '+', StairUp: '/', StairDown: '\\', Core: '@', Egg: '%',
		WallRGB: 0xb8ad8c, EdgeRGB: 0x6f6859, FloorRGB: 0x7d735f, CeilRGB: 0x9a927e,
		AccentRGB: 0xd8c35b, SpecialRGB: 0xe8e0c8,
	},
	{
		ID: "amber", Name: "Amber Terminal", Desc: "Single-hue amber phosphor, no full color",
		FGMode: true,
		Wall: [5]rune{'|', '_', '/', '\\', '+'}, Floor: []rune{',', '.', ':', '-'},
		Ceiling: 'o', DoorFrame: '|', DoorCenter: '+', StairUp: '/', StairDown: '\\', Core: '@', Egg: '%',
		WallRGB: 0xffb000, EdgeRGB: 0x805500, FloorRGB: 0xa87000, CeilRGB: 0xcc8c00,
		AccentRGB: 0xffd070, SpecialRGB: 0xffe0a0,
	},
	{
		ID: "green", Name: "Green Phosphor", Desc: "Single-hue CRT green, no full color",
		FGMode: true,
		Wall: [5]rune{'|', '_', '/', '\\', '+'}, Floor: []rune{',', '.', ':', '-'},
		Ceiling: 'o', DoorFrame: '|', DoorCenter: '+', StairUp: '/', StairDown: '\\', Core: '@', Egg: '%',
		WallRGB: 0x33ff66, EdgeRGB: 0x0f7a30, FloorRGB: 0x22aa44, CeilRGB: 0x2acc55,
		AccentRGB: 0xaaffbb, SpecialRGB: 0xd0ffd8,
	},
	{
		ID: "christmas", Name: "Christmas", Desc: "Snow, pine green, holly red & gold lights",
		FGMode: true,
		Wall: [5]rune{'|', '_', '/', '\\', '*'}, Floor: []rune{',', '.', ':', '-'},
		Ceiling: '*', DoorFrame: '|', DoorCenter: '*', StairUp: '/', StairDown: '\\', Core: '@', Egg: '%',
		WallRGB: 0x2e8b57, EdgeRGB: 0xb22222, FloorRGB: 0x8fa8a0, CeilRGB: 0xd8e8ee,
		AccentRGB: 0xffd700, SpecialRGB: 0xff4444,
		Effect: "snow",
	},
	{
		ID: "newyear", Name: "New Year", Desc: "Fireworks, lantern red & gold for New Year's Eve",
		FGMode: true,
		Wall: [5]rune{'|', '_', '/', '\\', '+'}, Floor: []rune{',', '.', ':', '-'},
		Ceiling: '*', DoorFrame: '|', DoorCenter: '@', StairUp: '/', StairDown: '\\', Core: '@', Egg: '%',
		WallRGB: 0xd4a017, EdgeRGB: 0xc0392b, FloorRGB: 0x8a6d3b, CeilRGB: 0xffcc66,
		AccentRGB: 0xffee88, SpecialRGB: 0xff5544,
		Effect: "fireworks",
	},
	{
		ID: "cyber", Name: "Cyber Neon", Desc: "Cyan & magenta terminal noir",
		FGMode: true,
		Wall: [5]rune{'|', '_', '/', '\\', '+'}, Floor: []rune{',', '.', ':', '-'},
		Ceiling: 'o', DoorFrame: '|', DoorCenter: '+', StairUp: '/', StairDown: '\\', Core: '@', Egg: '%',
		WallRGB: 0x00d8ff, EdgeRGB: 0xff2bd6, FloorRGB: 0x4a6a8a, CeilRGB: 0x7a4dff,
		AccentRGB: 0xffe600, SpecialRGB: 0xff2bd6,
	},
}

// Default to pure monochrome ASCII: backward-compatible with no-color terminals
// and with the original game's colorless wireframe rendering.
var currentThemeID = "mono"

func initTheme() {
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("TMR_THEME"))); v != "" {
		if _, ok := themeByName(v); ok {
			currentThemeID = v
		}
	}
}

func activeTheme() theme {
	if currentThemeID == modThemeActiveID() && modThemeActive != nil {
		return *modThemeActive
	}
	if t, ok := themeByName(currentThemeID); ok {
		return t
	}
	return themes[0]
}

func modThemeActiveID() string {
	if modThemeActive != nil {
		return modThemeActive.ID
	}
	return ""
}

func themeByName(name string) (theme, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	switch name {
	case "ascii", "plain", "bw", "b&w", "nocolor", "no-color":
		name = "mono"
	case "xmas", "christmas":
		name = "christmas"
	case "ny", "new-year", "new_year", "newyear", "跨年", "新年":
		name = "newyear"
	case "neon":
		name = "cyber"
	}
	for _, t := range themes {
		if t.ID == name || strings.EqualFold(t.Name, name) {
			return t, true
		}
	}
	for i := len(modThemePatches) - 1; i >= 0; i-- {
		t := modThemePatches[i].asTheme()
		if t.ID == name || strings.EqualFold(t.Name, name) {
			return t, true
		}
	}
	return theme{}, false
}

func themeNames() []string {
	out := make([]string, 0, len(themes)+len(modThemePatches))
	for _, t := range themes {
		out = append(out, t.ID)
	}
	for _, p := range modThemePatches {
		out = append(out, p.ID)
	}
	return out
}

func setTheme(id string) (theme, bool) {
	t, ok := themeByName(id)
	if ok {
		currentThemeID = t.ID
	}
	return t, ok
}

func cycleTheme(dir int) theme {
	all := make([]theme, 0, len(themes)+len(modThemePatches))
	all = append(all, themes...)
	for i := len(modThemePatches) - 1; i >= 0; i-- {
		all = append(all, modThemePatches[i].asTheme())
	}
	if len(all) == 0 {
		return themes[0]
	}
	idx := 0
	for i, t := range all {
		if t.ID == currentThemeID {
			idx = i
			break
		}
	}
	idx = (idx + dir + len(all)) % len(all)
	currentThemeID = all[idx].ID
	return all[idx]
}

func cmdTheme(args []string) (string, int) {
	if len(args) == 0 {
		t := activeTheme()
		return fmt.Sprintf("Theme: %s (%s)  Available: %s", t.ID, t.Desc, strings.Join(themeNames(), " ")), 0
	}
	switch args[0] {
	case "list":
		var out []string
		for _, t := range themes {
			mark := "  "
			if t.ID == currentThemeID {
				mark = "> "
			}
			out = append(out, fmt.Sprintf("%s%-10s %s", mark, t.ID, t.Desc))
		}
		return strings.Join(out, "\n"), 0
	case "next", "prev":
		dir := 1
		if args[0] == "prev" {
			dir = -1
		}
		t := cycleTheme(dir)
		return fmt.Sprintf("Theme: %s (%s)", t.ID, t.Name), 0
	}
	t, ok := setTheme(args[0])
	if !ok {
		return fmt.Sprintf("Unknown theme %q; available: %s", args[0], strings.Join(themeNames(), " ")), 1
	}
	return fmt.Sprintf("Theme: %s (%s)", t.ID, t.Desc), 0
}

// sdfBase maps legacy SDF palette colors into the active theme.
func sdfBase(c uint32) uint32 {
	t := activeTheme()
	if t.Mono || t.ID == "classic" {
		return c
	}
	switch c {
	case 0xb8ad8c, 0x6f6859, 0xd0c8a8:
		return t.WallRGB
	case 0x9a927e:
		return t.CeilRGB
	case 0x7d735f:
		return t.FloorRGB
	case 0xd8c35b:
		return t.AccentRGB
	}
	return c
}

// themeColor scales an RGB color by a brightness factor k in the active theme.
func themeColor(c uint32, k float64) uint32 {
	t := activeTheme()
	if t.Mono || c == 0 {
		return 0
	}
	if k > 1 {
		k = 1
	}
	if k < 0 {
		k = 0
	}
	// Quantize brightness into 8 steps: fewer ANSI switches and a crisp,
	// deliberate ASCII-art shading banding instead of noisy gradients.
	k = math.Round(k*8) / 8
	r := uint32(float64(c>>16&0xff) * k)
	g := uint32(float64(c>>8&0xff) * k)
	b := uint32(float64(c&0xff) * k)
	return r<<16 | g<<8 | b
}

// modelArt: human-readable ASCII 3D diagrams. Only 7-bit ASCII so every
// terminal and every theme (including monochrome) renders them identically.
var modelArt = map[string][]string{
	"corridor": {
		"         +---------------------------+",
		"        /  o     o     o     o     o   /|",
		"       +---------------------------+  |",
		"       |\\  .....................  /|  |",
		"       | |  ____________________  | |  |",
		"       | | |                  | | | |  +",
		"       | | |     @  CORE      | | | | /",
		"       | | |__________________| | | |/  ",
		"       | |  ,  .  :  -  :  .  ,  | |   ",
		"       |  \\_____________________/  |   ",
		"       +---------------------------+   ",
		"",
		"  MODEL: 3D first-person raycast corridor",
		"  |  _   wall edges    , . : -  floor depth",
		"  o      ceiling light @  world core (goal)",
		"  Each terminal column casts one ray via DDA.",
	},
	"door": {
		"        +-----------------------+",
		"       /  o       o       o     /|",
		"      +-----------------------+  |",
		"      |\\                     /|  |",
		"      | |   +-----------+   | |  +",
		"      | |   |     |     |   | | /",
		"      | |   |  +  |  +  |   | |/   CLOSED DOOR",
		"      | |   |     |     |   | |",
		"      | |   |  +  |  +  |   | |   press 5 to open",
		"      | |   +-----------+   | |",
		"      | |   ,  .  :  -  .   | |",
		"      |  \\_________________/  |",
		"      +-----------------------+",
		"",
		"  MODEL: closed door (patterned ASCII texture)",
		"  door open all / door close all  -> batch control",
	},
	"stairs": {
		"        +-----------------------+",
		"       /   o      o      o      /|",
		"      +-----------------------+  |",
		"      |\\    /           \\     /|  |",
		"      | |  /             \\   | |  +",
		"      | | /  UP  >        \\  | | /",
		"      | |/_________________\\ | |/",
		"      | |  ,  .  :  -  :  .   | |",
		"      |  \\___________________/  |",
		"      +-----------------------+",
		"",
		"  MODEL: sloped stair walls (> up, < down)",
		"  /stairs up | down | list | clear",
		"  Stepping on a stair moves between floors.",
	},
	"core": {
		"             .   *   .",
		"          .    /|\\    .",
		"        *     / @ \\     *",
		"          .   \\|/   .",
		"             *   *",
		"        +-------------------+",
		"       /  o    o    o     /|",
		"      +-------------------+  |",
		"      |\\    ___________   /|  |",
		"      | |  |    @      |  | |  +",
		"      | |  |___________|  | | /",
		"      | |   ,  .  :  -  .  | |/",
		"      |  \\_______________/  |",
		"      +-------------------+",
		"",
		"  MODEL: world core (10 relic shards -> win)",
		"  Face egg walls (%) and press 5 / E to search.",
	},
	"cube": {
		"          +---------------+",
		"         /               /|",
		"        /               / |",
		"       +---------------+  |",
		"       |               |  |",
		"       |    +------+   |  +",
		"       |   /      /|   | /",
		"       |  /      / |   |/",
		"       | +------+  |   +",
		"       | |  \\   |  |  /",
		"       | |   \\  |  | /",
		"       | +----+-+--|/",
		"       +-----------+",
		"",
		"  MODEL: cube / perspective projection basics",
		"  A 3D cell is projected to one terminal column;",
		"  near columns are tall, far columns are short.",
	},
}

var modelKind = "corridor"

func modelKinds() []string {
	keys := make([]string, 0, len(modelArt))
	for k := range modelArt {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// bannerLines returns a compact 3D ASCII title banner for the start menu.
func bannerLines(w int) []string {
	t := activeTheme()
	v, h, c, e := t.Wall[0], t.Wall[1], t.Wall[4], t.Wall[2]
	_ = e
	lines := []string{
		"          +----------------------------------+",
		"         /   o      o      o      o         /|",
		"        +----------------------------------+ |",
		"        |\\  ............................  /| |",
		"        | |  ____________________________  | | +",
		"        | | |                          | | | |/",
		"        | | |   T E R M   M A Z E      | | | | ",
		"        | | |    R A Y C A S T 3D      | | | | ",
		"        | | |__________________________| | | | ",
		"        | |  ,  .  :  -  :  .  ,         | | ",
		"        |  \\____________________________/  | ",
		"        +----------------------------------+ ",
	}
	// Substitute theme glyphs where they make sense without breaking the drawing.
	if t.Mono {
		// Keep classic 7-bit shape above; replace only corner/light hints.
		_ = v
	} else {
		_ = h
		_ = c
	}
	if w > 0 {
		maxW := 0
		for _, l := range lines {
			if len(l) > maxW {
				maxW = len(l)
			}
		}
		if maxW > w-4 {
			return nil
		}
	}
	return lines
}
