package main

import (
	"fmt"
	"strconv"
	"strings"
)

var commandUsage = map[string]string{
	"new":       "<size|infinite> [floors]  - generate a new world",
	"help":      "[command]  - list all commands, or show usage of one command",
	"clear":     "- clear command history and output",
	"where":     "- position, floor, shards, facing, pitch, height, FOV, theme",
	"home":      "- return to spawn",
	"tp":        "<x> <y>  - teleport to an open cell",
	"seed":      "[n]  - show seed, or regenerate the world with a fixed seed",
	"gen":       "[level0|maze|rooms|wonders]  - show or switch finite-floor generator",
	"engine":    "[dda|sdf [clean|shaded|dense]|view]  - switch hybrid render engine",
	"theme":     "[id|list|next|prev]  - switch visual theme",
	"model":     "[corridor|door|stairs|core|cube]  - show annotated 3D ASCII model",
	"map":       "[all]  - print overhead ASCII map (explored cells)",
	"fov":       "[value|wide|normal|+| -]  - field of view 0.5~5",
	"height":    "[value|high|low|ground|+| -]  - camera height -5~5",
	"reset":     "- reset pitch and height",
	"spin":      "[on|off]  - auto-rotate camera",
	"flip":      "- invert pitch",
	"party":     "- cycle wall glyph palette (0 = theme default)",
	"floorinfo": "- current floor info",
	"space":     "[close]  - flat 200x200 arena / return to generated world",
	"save":      "[name]  - save as ~/name.rmap (RAMAP)",
	"load":      "[name]  - load ~/name.rmap",
	"rename":    "<old> <new>  - rename a save",
	"file":      "<path>  - identify save / ELF / unknown",
	"music":     "load <file> | info | clear  - RAMAP music payload",
	"door":      "[x y|open|close [all]|list]  - doors",
	"stairs":    "[up|down|list|clear]  - stairs",
	"level":     "[n|new n size|save n name|load name n]  - floors",
	"elevator":  "[floor|home]  - change floor",
	"edit":      "[off]  - edit mode (Q quits; G grab, P place)",
	"img":       "load <file> [x y] | list | remove <id|all>",
	"video":     "play <file> [x y] | stop [id] | list | remove <id|all>",
	"mod":       "list|info|check|commands|rate|reviews|install|enable|disable|remove|use|exit|build",
	"mode":      "- alias of mod",
	"version":   "- show build marker",
}

func cmdEngine(args []string) (string, int) {
	if len(args) == 0 {
		mode := "DDA maze"
		if sdfWorld.active {
			mode = "SDF endless (" + sdfVisualName(sdfWorld.visual) + ")"
		}
		return fmt.Sprintf("Engine: %s  Theme: %s  Usage: engine [dda|sdf [clean|shaded|dense]|view]", mode, activeTheme().ID), 0
	}
	switch strings.ToLower(args[0]) {
	case "dda", "maze", "classic":
		exitInfiniteSDF()
		return "Engine: DDA maze", 0
	case "sdf", "endless", "infinite":
		visual := 0
		if len(args) > 1 {
			switch strings.ToLower(args[1]) {
			case "shaded":
				visual = 1
			case "dense":
				visual = 2
			}
		}
		startInfiniteSDF(visual)
		return fmt.Sprintf("Engine: SDF endless (%s, theme %s)", sdfVisualName(visual), activeTheme().ID), 0
	case "view", "visual":
		if !sdfWorld.active {
			return "SDF endless mode is not active", 1
		}
		cycleSDFVisual()
		return "SDF view: " + sdfVisualName(sdfWorld.visual), 0
	}
	return "Usage: engine [dda|sdf [clean|shaded|dense]|view]", 1
}

func cmdModel(args []string) (string, int) {
	if len(args) > 0 {
		kind := strings.ToLower(args[0])
		if _, ok := modelArt[kind]; !ok {
			return fmt.Sprintf("Unknown model %q; available: %s", args[0], strings.Join(modelKinds(), " ")), 1
		}
		modelKind = kind
	}
	ui.active, ui.closing = false, false
	openMenu(menuModel)
	return "", 0
}

func cmdMap(args []string) (string, int) {
	all := len(args) > 0 && strings.EqualFold(args[0], "all")
	px, py := int(player.x), int(player.y)
	x0, x1, y0, y1 := 0, gameMap.width-1, 0, gameMap.height-1
	if !all {
		x0, x1 = px-30, px+30
		y0, y1 = py-12, py+12
	}
	if gameMap.infinite {
		x0, x1 = px-30, px+30
		y0, y1 = py-12, py+12
	}
	var out []string
	for y := y0; y <= y1; y++ {
		var sb strings.Builder
		for x := x0; x <= x1; x++ {
			if !gameMap.InBounds(x, y) {
				sb.WriteByte(' ')
				continue
			}
			if !gameMap.infinite && gameMap.ExploredAt(x, y) == 0 && !all {
				sb.WriteByte(' ')
				continue
			}
			if x == px && y == py {
				sb.WriteByte('P')
				continue
			}
			if doorIdxAt(x, y) >= 0 {
				sb.WriteByte('D')
				continue
			}
			c := gameMap.Cell(x, y)
			switch c {
			case '#':
				if gameMap.EggAt(x, y) != 0 {
					sb.WriteByte('%')
				} else {
					sb.WriteByte('#')
				}
			case 'S':
				sb.WriteByte('>')
			case 's':
				sb.WriteByte('<')
			case 'C':
				sb.WriteByte('@')
			default:
				sb.WriteByte(' ')
			}
		}
		out = append(out, sb.String())
	}
	legend := "MAP: # wall  % egg wall  D door  >/< stairs  @ core  P player"
	return strings.Join(out, "\n") + "\n" + legend, 0
}

func cmdSeed(args []string) (string, int) {
	if len(args) == 0 {
		return fmt.Sprintf("Seed: %d", gameMap.seed), 0
	}
	if len(args) > 1 {
		return "Usage: seed [n]", 1
	}
	n, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return "Seed must be an integer", 1
	}
	size := gameMap.width
	if gameMap.infinite || size < 7 {
		size = 1000000
	}
	floors := floorCount
	if floors < 1 {
		floors = 10
	}
	initWorld(size, floors, n)
	player.init(float64(gameMap.startX), float64(gameMap.startY))
	openMode = false
	spinOn = false
	return fmt.Sprintf("Seed: %d (%dx%d, generator %s, world regenerated)", gameMap.seed, gameMap.width, gameMap.height, generatorName(activeGenerator)), 0
}
