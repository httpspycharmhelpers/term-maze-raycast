package main

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/eiannone/keyboard"
)

// ---- command mode UI state ----

type commandUI struct {
	active  bool
	closing bool
	openT   time.Time
	closeT  time.Time
	buf     []rune
	hist    []string
	histIdx int
	out     []string
	scroll  int
	visible int
}

var ui commandUI

const cmdAnimTime = 150 * time.Millisecond

func panelHeight(h int) int {
	ph := h / 3
	if ph < 10 {
		ph = 10
	}
	if ph > h-4 {
		ph = h - 4
	}
	return ph
}

func cmdPrint(s string) {
	ui.scroll = 0
	for _, l := range strings.Split(s, "\n") {
		ui.out = append(ui.out, l)
	}
	if len(ui.out) > 200 {
		ui.out = ui.out[len(ui.out)-200:]
	}
}

func handleCmdKey(char rune, key keyboard.Key) bool {
	if ui.closing {
		return true
	}
	switch {
	case key == keyboard.KeyEsc || char == 27:
		ui.closing = true
		ui.closeT = time.Now()
		ui.buf = ui.buf[:0]
		return true
	case key == keyboard.KeyEnter || char == '\r' || char == '\n':
		line := strings.TrimSpace(string(ui.buf))
		ui.buf = ui.buf[:0]
		if line == "" {
			return true
		}
		ui.hist = append(ui.hist, line)
		ui.histIdx = len(ui.hist)
		executeLine(line)
		return true
	case key == keyboard.KeyArrowUp:
		if ui.histIdx > 0 {
			ui.histIdx--
			ui.buf = []rune(ui.hist[ui.histIdx])
		}
		return true
	case key == keyboard.KeyArrowDown:
		if ui.histIdx < len(ui.hist)-1 {
			ui.histIdx++
			ui.buf = []rune(ui.hist[ui.histIdx])
		} else {
			ui.histIdx = len(ui.hist)
			ui.buf = ui.buf[:0]
		}
		return true
	case key == keyboard.KeyPgup || char == 0x15 || key == keyboard.KeyCtrlU: // PgUp or Ctrl+U scroll up
		scrollOutput(+1)
		return true
	case key == keyboard.KeyPgdn || char == 0x04 || key == keyboard.KeyCtrlD: // PgDn or Ctrl+D scroll down
		scrollOutput(-1)
		return true
	case key == keyboard.KeyTab || char == '\t':
		completeCmd()
		return true
	case key == keyboard.KeySpace:
		ui.buf = append(ui.buf, ' ')
		return true
	case key == keyboard.KeyBackspace || key == keyboard.KeyBackspace2 || char == 8 || char == 127:
		if len(ui.buf) > 0 {
			ui.buf = ui.buf[:len(ui.buf)-1]
		}
		return true
	case char >= 32 && char != 127:
		ui.buf = append(ui.buf, char)
		return true
	}
	return true
}

func allCommandNames() []string {
	seen := map[string]bool{}
	for name := range builtins {
		seen[name] = true
	}
	for name := range enabledModCommands() {
		seen[name] = true
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func completeCmd() {
	text := string(ui.buf)
	// Only complete the first word of a pipeline segment (after ; && || |).
	start := 0
	for i, r := range text {
		if r == ';' || r == '|' || r == '&' {
			start = i + 1
		}
	}
	prefix := strings.TrimLeft(text[start:], " \t")
	wordEnd := 0
	for wordEnd < len(prefix) && prefix[wordEnd] != ' ' && prefix[wordEnd] != '\t' {
		wordEnd++
	}
	word := prefix[:wordEnd]
	if word == "" {
		return
	}
	var matches []string
	for _, name := range allCommandNames() {
		if strings.HasPrefix(name, word) {
			matches = append(matches, name)
		}
	}
	if len(matches) == 0 {
		return
	}
	if len(matches) == 1 {
		ui.buf = []rune(text[:start] + strings.Repeat(" ", len(prefix)-len(word)) + matches[0] + " ")
		return
	}
	common := matches[0]
	for _, m := range matches[1:] {
		for len(common) > 0 && !strings.HasPrefix(m, common) {
			common = common[:len(common)-1]
		}
	}
	if len(common) > len(word) {
		ui.buf = []rune(text[:start] + strings.Repeat(" ", len(prefix)-len(word)) + common)
		return
	}
	cmdPrint("Commands: " + strings.Join(matches, "  "))
}

func scrollOutput(dir int) {
	step := ui.visible / 2
	if step < 1 {
		step = 1
	}
	ui.scroll += dir * step
	if ui.scroll < 0 {
		ui.scroll = 0
	}
}

func drawCmdPanel(w, h int) bool {
	now := time.Now()
	var progress float64
	if ui.closing {
		el := now.Sub(ui.closeT)
		if el >= cmdAnimTime {
			ui.active = false
			ui.closing = false
			return false
		}
		progress = 1 - float64(el)/float64(cmdAnimTime)
	} else if !ui.active {
		return false
	} else {
		progress = float64(now.Sub(ui.openT)) / float64(cmdAnimTime)
		if progress > 1 {
			progress = 1
		}
	}
	if progress < 1 {
		e := 1 - progress
		progress = 1 - e*e*e
	}
	total := panelHeight(h)
	if total < 3 {
		return false
	}
	ph := int(progress * float64(total))
	if ph < 1 {
		return false
	}
	top := h - ph
	for yy := top; yy < top+ph && yy < h; yy++ {
		for i := range colorRows[yy] {
			colorRows[yy][i] = 0
		}
	}
	borderRow := func(idx int) {
		r := rows[idx]
		for i := range r {
			if i == 0 || i == w-1 {
				r[i] = '+'
			} else {
				r[i] = '-'
			}
		}
	}
	borderRow(top)
	if ph >= 2 {
		borderRow(top + ph - 1)
	}
	if ph < 3 {
		return true
	}
	nvis := ph - 3
	ui.visible = nvis
	totalOut := len(ui.out)
	maxScroll := totalOut - nvis
	if maxScroll < 0 {
		maxScroll = 0
	}
	if ui.scroll > maxScroll {
		ui.scroll = maxScroll
	}
	start := totalOut - nvis - ui.scroll
	if start < 0 {
		start = 0
	}
	for i := 0; i < nvis; i++ {
		r := rows[top+1+i]
		fillPanelRow(r, w, "")
	}
	for i := 0; i < nvis && start+i < totalOut; i++ {
		r := rows[top+1+i]
		fillPanelRow(r, w, ui.out[start+i])
	}
	promptRune := []rune("> ")
	full := append([]rune{}, promptRune...)
	full = append(full, ui.buf...)
	cursorRune := rune(0x2588) // █
	promptLen := len(full)
	inRow := rows[top+ph-2]
	fillPanelRow(inRow, w, string(full))
	for i := range colorRows[top+ph-2] {
		colorRows[top+ph-2][i] = 0
	}
	if promptLen < w-2 {
		inRow[1+promptLen] = cursorRune
	}
	hint := ""
	if ui.scroll > 0 || totalOut > nvis {
		hint = fmt.Sprintf("[%d..%d/%d↑]", start+1, start+nvis, totalOut)
	}
	if hint != "" {
		hintRune := []rune(hint)
		base := 1 + promptLen + 1
		for i := 0; i < len(hintRune) && base+i < w-2; i++ {
			inRow[base+i] = hintRune[i]
		}
	}
	if ph >= total && ph >= 4 {
		keys := "PgUp/PgDn or Ctrl+U/D scroll  Up/Dn history  ESC close"
		keysRune := []rune(keys)
		r := rows[top+1]
		base := w - 2 - len(keysRune)
		if base < 2 {
			base = 2
		}
		for i := 0; i < len(keysRune) && base+i < w-1; i++ {
			r[base+i] = keysRune[i]
		}
	}
	return true
}

func fillPanelRow(r []rune, w int, text string) {
	for i := range r {
		r[i] = ' '
	}
	if w <= 2 {
		return
	}
	r[0] = '|'
	r[w-1] = '|'
	t := []rune(text)
	for i := 0; i < len(t) && 1+i < w-1; i++ {
		r[1+i] = t[i]
	}
}

var wallStyle int

var wallPalettes = [][5]rune{
	{'|', '_', '/', '\\', '·'},
	{'│', '─', '╱', '╲', '┼'},
	{'█', '█', '█', '█', '█'},
	{'#', '=', '/', '\\', '+'},
	{':', '-', '/', '\\', '+'},
}

// wallGlyphs returns the active theme's wall glyphs unless the player
// explicitly cycled to a legacy wall palette with /party.
func wallGlyphs() [5]rune {
	if wallStyle <= 0 {
		return activeTheme().Wall
	}
	return wallPalettes[wallStyle%len(wallPalettes)]
}

var spinOn bool

var openMode bool
var mazeSize int

type builtinFunc func([]string) (string, int)

var builtins = map[string]builtinFunc{
	"new":       cmdNewWorld,
	"help":      cmdHelp,
	"clear":     cmdClear,
	"where":     cmdWhere,
	"home":      cmdHome,
	"tp":        cmdTP,
	"seed":      cmdSeed,
	"gen":       cmdGen,
	"engine":    cmdEngine,
	"fov":       cmdFov,
	"height":    cmdHeight,
	"reset":     cmdReset,
	"spin":      cmdSpin,
	"flip":      cmdFlip,
	"party":     cmdParty,
	"floorinfo": cmdFloorInfo,
	"space":     cmdSpace,
	"save":      cmdSave,
	"load":      cmdLoad,
	"rename":    cmdRename,
	"file":      cmdFile,
	"music":     cmdMusic,
	"door":      cmdDoor,
	"stairs":    cmdStairs,
	"level":     cmdLevel,
	"version":   cmdVersion,
	"mode":      cmdMode,
	"elevator":  cmdElevator,
	"edit":      cmdEdit,
	"img":       cmdImg,
	"video":     cmdVideo,
	"mod":       cmdMod,
	"theme":     cmdTheme,
	"model":     cmdModel,
	"map":       cmdMap,
}

func cmdHelp(args []string) (string, int) {
	if len(args) > 0 {
		name := strings.ToLower(args[0])
		if usage, ok := commandUsage[name]; ok {
			return name + "  " + usage, 0
		}
		if spec, ok := findEnabledModCommand(name); ok {
			u := spec.Usage
			if u == "" {
				u = "[args]"
			}
			return fmt.Sprintf("Mod command %s (mod %s): %s %s", name, spec.ID, name, u), 0
		}
		return fmt.Sprintf("Unknown command %q; use help to list all commands", name), 1
	}
	help := `Available commands:
   help              Show help      clear Clear history
   where             Position / floor count / facing / shards
   home              Return to spawn   tp x y Teleport
     seed              Show map seed
     gen [level0|maze] Show/switch map generator
     version           Show build marker

   fov [value|wide|normal|+| -]  FOV 0.5~5
   height [value|high|low|ground|+| -]
   reset             Reset pitch and height
   spin [on|off]     Auto-rotate   flip Invert pitch
   party             Cycle wall style   floorinfo Floor info
   new <size|infinite> [floors]  Generate world (infinite is single-floor)
   level [n|new n size|save n name|load name n]  Floors
   stairs [up|down|list|clear]   Place/list/clear stairs
    space [close]     200x200 flat mode / return to generated world
    door [x y|open|close [all]|list]  Doors; key 5 interacts with door/egg/media

    elevator [floor|home]  Change floor
    edit [off]        Enter/leave edit mode (Q quits; G grab, P place)
    save [name]       Save as ~/name.rmap (RAMAP)
   load [name]       Load ~/name.rmap
    file <path>       Identify save / ELF / unknown
    music load <file> | info | clear  RAMAP music payload

   img load <file> [x y]  Color ASCII from png/jpg/gif or text art
   img list | remove <id|all>  List / remove wall images
   video play <file> [x y]  mp4/gif/image/text frames on a wall
    video stop [id] | list | remove <id|all>  Control videos
     mod list | info | check | install | enable | disable | remove | use | exit | build [--yes]  Mods

    mode                  Alias of mod (init.r overrides manifest)

    [5]               Interaction key (not a command): door / ruins / mod rules / fullscreen media (ESC exits)
    E                 Talk to NPC / take core / search wall
     Operators: && and  || or  ; sequence  quotes and backslash escapes

   NEW IN 1.1 (themes / models / map / mod reviews):
     theme [id|list|next|prev]  Switch theme (mono/classic/amber/green/christmas/newyear/cyber)
     model [corridor|door|stairs|core|cube]  Show annotated 3D ASCII model
     map [all]        Print overhead ASCII map of explored cells
     seed [n]         Show or set world seed (sets a reproducible world)
     help <command>   Show detailed usage of one built-in or enabled mod command
     Tab              Complete command names in the command panel
     mod commands     List commands declared by enabled mods
     mod rate <id> 1-5 [comment]   Rate a mod's playability (unofficial player review)
     mod reviews [id]              Show player ratings / comments
     mod check <id>   Compatibility + playability score (0-100)

   NEW IN 1.2 (patch mods / wonders / hybrid SDF engine):
     gen wonders     Procedural wonders: rings, colonnades, spirals, pyramids, vaults, shrines
     engine dda|sdf   Switch between DDA maze and infinite 3D SDF ASCII engine
     mod rules       Show key-5 interaction priority rules (core + mod declarations)
     mod patches     Show active patch layers from enabled mods
 }`
	var names []string
	for name := range enabledModCommands() {
		names = append(names, name)
	}
	if len(names) > 0 {
		sort.Strings(names)
		help += "\n   Mod commands: " + strings.Join(names, " ")
		for _, name := range names {
			if spec, ok := findEnabledModCommand(name); ok && spec.Usage != "" {
				help += "\n   " + name + " " + spec.Usage
			}
		}
	}
	return help, 0
}

func cmdClear(_ []string) (string, int) {
	ui.out = nil
	ui.hist = nil
	ui.histIdx = 0
	return "", 0
}

func dirText(a float64) string {
	deg := int(math.Mod(a*(180/math.Pi)+720, 360))
	switch {
	case deg >= 315 || deg < 45:
		return "N"
	case deg < 135:
		return "E"
	case deg < 225:
		return "S"
	default:
		return "W"
	}
}

func cmdWhere(_ []string) (string, int) {
	return fmt.Sprintf("Position (%d,%d)  Floor %d/%d (%dx%d)  Shards %d/%d  Facing %s (%.1f deg)  Pitch %.2f  Height %.2f  FOV %.2f  Theme %s  Gen %s",
		int(player.x), int(player.y), currentFloor, floorCount, gameMap.width, gameMap.height, shardProgress(), shardCount, dirText(player.angle), player.angle*180/math.Pi,
		player.pitch, player.camHeight, settings.FOV, activeTheme().ID, generatorName(activeGenerator)), 0
}

func cmdHome(_ []string) (string, int) {
	player.x = float64(gameMap.startX)
	player.y = float64(gameMap.startY)
	return "Teleported to spawn", 0
}

func cmdTP(args []string) (string, int) {
	if len(args) < 2 {
		return "Usage: tp x y", 1
	}
	x, err1 := strconv.Atoi(args[0])
	y, err2 := strconv.Atoi(args[1])
	if err1 != nil || err2 != nil {
		return "Coordinates must be integers", 1
	}
	if !gameMap.infinite {
		if x < 1 || y < 1 || x >= gameMap.width || y >= gameMap.height {
			return fmt.Sprintf("(%d,%d) outside map %dx%d", x, y, gameMap.width, gameMap.height), 1
		}
	}
	if gameMap.isWall(x, y) {
		return fmt.Sprintf("(%d,%d) is a wall", x, y), 1
	}
	player.x = float64(x) + 0.5
	player.y = float64(y) + 0.5
	return fmt.Sprintf("Teleported to (%d,%d)", x, y), 0
}

func cmdFov(args []string) (string, int) {
	if len(args) == 0 {
		return fmt.Sprintf("FOV %.2f", settings.FOV), 0
	}
	switch args[0] {
	case "wide":
		settings.FOV = 4.0
	case "normal":
		settings.FOV = 1.0
	case "+":
		settings.FOV = clampF(settings.FOV+0.2, 0.5, 5.0)
	case "-":
		settings.FOV = clampF(settings.FOV-0.2, 0.5, 5.0)
	default:
		v, err := strconv.ParseFloat(args[0], 64)
		if err != nil {
			return "Usage: fov [value|wide|normal|+| -]", 1
		}
		settings.FOV = clampF(v, 0.5, 5.0)
	}
	return fmt.Sprintf("FOV %.2f", settings.FOV), 0
}

func cmdHeight(args []string) (string, int) {
	if len(args) == 0 {
		return fmt.Sprintf("Height %.2f", player.camHeight), 0
	}
	switch args[0] {
	case "high":
		player.camHeight = 2.0
	case "low":
		player.camHeight = -1.0
	case "ground":
		player.camHeight = 0.0
	case "+":
		player.camHeight = clampF(player.camHeight+0.2, -5.0, 5.0)
	case "-":
		player.camHeight = clampF(player.camHeight-0.2, -5.0, 5.0)
	default:
		v, err := strconv.ParseFloat(args[0], 64)
		if err != nil {
			return "Usage: height [value|high|low|ground|+| -]", 1
		}
		player.camHeight = clampF(v, -5.0, 5.0)
	}
	return fmt.Sprintf("Height %.2f", player.camHeight), 0
}

func cmdReset(_ []string) (string, int) {
	player.pitch = 0
	player.camHeight = 0
	return "Pitch and height reset", 0
}

func cmdSpin(args []string) (string, int) {
	if len(args) > 0 && (args[0] == "off" || args[0] == "0") {
		spinOn = false
		return "Auto-rotate stopped", 0
	}
	spinOn = true
	return "Auto-rotating (press any game key to stop)", 0
}

func cmdFlip(_ []string) (string, int) {
	player.pitch = -player.pitch
	return fmt.Sprintf("Pitch inverted, pitch %.2f", player.pitch), 0
}

func cmdParty(_ []string) (string, int) {
	wallStyle = rand.Intn(len(wallPalettes))
	return fmt.Sprintf("Wall style changed to #%d", wallStyle), 0
}

func cmdFloorInfo(_ []string) (string, int) {
	if openMode {
		return fmt.Sprintf("Floor %d: open flat land (200x200)", currentFloor), 0
	}
	if gameMap.infinite {
		return fmt.Sprintf("Floor %d: infinite chunked maze (seed %d)", currentFloor, gameMap.seed), 0
	}
	kind := generatorName(gameMap.generator)
	if gameMap.generator == genMaze {
		return fmt.Sprintf("Floor %d: %s (%dx%d, seed %d), all paths connected", currentFloor, kind, gameMap.width, gameMap.height, gameMap.seed), 0
	}
	return fmt.Sprintf("Floor %d: %s (%dx%d, seed %d)", currentFloor, kind, gameMap.width, gameMap.height, gameMap.seed), 0
}

func cmdSpace(args []string) (string, int) {
	if gameMap.infinite {
		return "Flat mode is unavailable in infinite worlds", 1
	}
	if len(args) > 0 && args[0] == "close" {
		if !openMode {
			return "Already in maze mode", 0
		}
		openMode = false
		gameMap.regenWithGenerator(mazeSize, time.Now().UnixNano(), nil, activeGenerator)
		return fmt.Sprintf("Back to %s mode (%dx%d)", generatorName(activeGenerator), gameMap.width, gameMap.height), 0
	}
	if openMode {
		return "Already in flat mode", 0
	}
	mazeSize = gameMap.width
	gameMap.makeFlat(200)
	openMode = true
	return "Flat mode 200x200 (use 'space close' to return)", 0
}

func cmdNewWorld(args []string) (string, int) {
	if len(args) < 1 || len(args) > 2 {
		return "Usage: new <size|infinite> [floors]", 1
	}
	size, err := strconv.Atoi(args[0])
	infinite := args[0] == "infinite" || (err == nil && size >= 1000000)
	floors := 10
	if len(args) == 2 {
		if n, e := strconv.Atoi(args[1]); e == nil && n > 0 {
			floors = n
		} else {
			return "Floors must be a positive integer", 1
		}
	}
	t0 := time.Now()
	if infinite {
		initWorld(1000000, 1, time.Now().UnixNano())
		openMode = false
		mazeSize = gameMap.width
		out := fmt.Sprintf("Infinite chunked world ready (seed %d, %dms)", gameMap.seed, time.Since(t0).Milliseconds())
		if floors != 1 {
			out += fmt.Sprintf(" (floors=%d ignored; infinite worlds are single-floor)", floors)
		}
		return out, 0
	}
	if err != nil || size < 7 {
		return "Size must be an integer >= 7, or infinite", 1
	}
	if size >= 600 {
		floorProgress = drawProgressBar
	}
	initWorld(size, floors, time.Now().UnixNano())
	floorProgress = nil
	mazeSize = gameMap.width
	openMode = false
	return fmt.Sprintf("New world: %d floors %dx%d, generator %s, seed %d, %dms", floorCount, gameMap.width, gameMap.height, generatorName(activeGenerator), gameMap.seed, time.Since(t0).Milliseconds()), 0
}
