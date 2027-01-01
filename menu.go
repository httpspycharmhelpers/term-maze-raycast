package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/eiannone/keyboard"
)

type menuMode int

const (
	menuOff menuMode = iota
	menuStart
	menuInfinite
	menuPause
	menuSettings
	menuLoad
	menuNewWorld
	menuMods
	menuSaveManager
	menuSaveAction
	menuHelp
	menuModel
	menuConfirm
)

var newWorldSizes = []int{200, 101, 301, 501, 1001, 2001, 1000000}

type menuState struct {
	mode         menuMode
	prev         menuMode
	cursor       int
	note         string
	saves        []string
	selectedSave string
}

var menu menuState

func openMenu(m menuMode) {
	menu.mode = m
	menu.cursor = 0
	menu.note = ""
	if m == menuLoad {
		menu.saves = listSaves()
	}
}

func openSub(m menuMode) {
	menu.prev = menu.mode
	openMenu(m)
}

func closeMenu() {
	menu.mode = menuOff
	menu.note = ""
	heldMu.Lock()
	for k := range pressCount {
		seenPress[k] = pressCount[k]
	}
	heldMu.Unlock()
	jumpNext = false
}

func listSaves() []string {
	home := os.Getenv("HOME")
	if home == "" {
		return nil
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".rmap") {
			continue
		}
		out = append(out, filepath.Join(home, e.Name()))
	}
	sort.Strings(out)
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

func menuItems() []string {
	switch menu.mode {
	case menuStart:
		return []string{"Start Game", "Infinite Mode", "New World", "Load Save", "Settings", "Mods", "Saves", "Help", "Quit"}
	case menuInfinite:
		return []string{"Start: ASCII Clean", "Start: ASCII Shaded", "Start: ASCII Dense", "Back"}
	case menuPause:
		if sdfWorld.active {
			return []string{"Resume", "Visual: " + sdfVisualName(sdfWorld.visual), "Restart Level", "Exit to Classic World", "Quit"}
		}
		return []string{"Resume", "Save Game", "New World", "Load Save", "Settings", "Mods", "Saves", "Help", "Quit"}
	case menuSettings:
		onOff := "OFF"
		if settings.showMinimap {
			onOff = "ON"
		}
		fps := 0
		if settings.drawInterval > 0 {
			fps = int(time.Second / settings.drawInterval)
		}
		return []string{
			fmt.Sprintf("Minimap       : %s", onOff),
			fmt.Sprintf("Field of view : %.1f", settings.FOV),
			fmt.Sprintf("Wall style    : #%d", wallStyle),
			fmt.Sprintf("UI style      : %s", activeUIStyleLabel()),
			fmt.Sprintf("Frame limit   : %d fps", fps),
			fmt.Sprintf("Theme         : %s", activeTheme().ID),
			"Back",
		}
	case menuLoad:
		if len(menu.saves) == 0 {
			return []string{"(no saves)", "Back"}
		}
		items := make([]string, 0, len(menu.saves)+1)
		for _, p := range menu.saves {
			items = append(items, filepath.Base(p))
		}
		return append(items, "Back")
	case menuSaveManager:
		if len(menu.saves) == 0 {
			return []string{"(no saves)", "Back"}
		}
		items := make([]string, 0, len(menu.saves)+1)
		for _, p := range menu.saves {
			items = append(items, filepath.Base(p))
		}
		return append(items, "Back")
	case menuSaveAction:
		return []string{"Copy to .bak", "Rename", "Delete", "Back"}
	case menuMods:
		items := []string{}
		for _, m := range installedMods {
			state := "OFF"
			if m.Enabled {
				state = "ON"
			}
			items = append(items, fmt.Sprintf("%s [%s] %s v%s by %s deps:%s", m.ID, state,
				blankDash(m.Name), blankDash(m.Version), blankDash(m.Author), blankDash(m.Depends)))
		}
		if len(items) == 0 {
			items = append(items, "(no mods)")
		}
		return append(items, "Back")
	case menuNewWorld:
		items := make([]string, 0, len(newWorldSizes)+1)
		for _, n := range newWorldSizes {
			if n >= 1000000 {
				items = append(items, "Generate infinite chunked world")
			} else {
				items = append(items, fmt.Sprintf("Generate %d x %d", n, n))
			}
		}
		return append(items, "Back")
	case menuConfirm:
		return []string{"Cancel", "Quit"}
	}
	return nil
}

func handleMenuKey(char rune, key keyboard.Key) {
	if menu.mode == menuOff {
		return
	}
	if menu.mode == menuHelp || menu.mode == menuModel {
		menu.mode = menu.prev
		menu.cursor = 0
		return
	}
	items := menuItems()
	n := len(items)
	if n == 0 {
		return
	}
	switch {
	case key == keyboard.KeyArrowUp || char == 'k' || char == 'w':
		menu.cursor = (menu.cursor - 1 + n) % n
		menu.note = ""
	case key == keyboard.KeyArrowDown || char == 'j' || char == 's':
		menu.cursor = (menu.cursor + 1) % n
		menu.note = ""
	case key == keyboard.KeyArrowLeft || char == 'h':
		menuAdjust(-1)
	case key == keyboard.KeyArrowRight || char == 'l':
		menuAdjust(+1)
	case key == keyboard.KeyEsc || char == 27:
		menuBack()
	case key == keyboard.KeyEnter || char == '\r' || char == '\n' || char == ' ':
		menuActivate()
	}
}

func menuAdjust(dir int) {
	if menu.mode != menuSettings {
		return
	}
	switch menu.cursor {
	case 0:
		settings.showMinimap = !settings.showMinimap
	case 1:
		settings.FOV = clampF(settings.FOV+0.1*float64(dir), 0.3, 2.0)
	case 2:
		wallStyle = (wallStyle + dir + len(wallPalettes)) % len(wallPalettes)
	case 3:
		cycleUIStyle(dir)
	case 4:
		if settings.drawInterval <= 20*time.Millisecond {
			settings.drawInterval = 33 * time.Millisecond
		} else {
			settings.drawInterval = defaultDrawInterval()
		}
	case 5:
		cycleTheme(dir)
	}
}

func menuBack() {
	if menu.mode == menuPause || menu.mode == menuStart {
		closeMenu()
		return
	}
	menu.mode = menu.prev
	menu.cursor = 0
	menu.note = ""
}

func menuActivate() {
	switch menu.mode {
	case menuStart:
		switch menu.cursor {
		case 0:
			sdfWorld.active = false
			closeMenu()
		case 1:
			openSub(menuInfinite)
		case 2:
			openSub(menuNewWorld)
		case 3:
			openSub(menuLoad)
		case 4:
			openSub(menuSettings)
		case 5:
			openSub(menuMods)
		case 6:
			openSub(menuSaveManager)
		case 7:
			openSub(menuHelp)
		case 8:
			openSub(menuConfirm)
		}
	case menuInfinite:
		if menu.cursor >= len(sdfVisualNames) {
			menuBack()
			return
		}
		startInfiniteSDF(menu.cursor)
	case menuPause:
		if sdfWorld.active {
			switch menu.cursor {
			case 0:
				closeMenu()
			case 1:
				cycleSDFVisual()
				menu.note = "Visual: " + sdfVisualName(sdfWorld.visual)
			case 2:
				resetSDFLevel()
				closeMenu()
				setStatus(fmt.Sprintf("Infinite mode: sector %d restarted", sdfWorld.level+1))
			case 3:
				exitInfiniteSDF()
			case 4:
				openSub(menuConfirm)
			}
			return
		}
		switch menu.cursor {
		case 0:
			closeMenu()
		case 1:
			out, _ := cmdSave([]string{"world"})
			menu.note = out
		case 2:
			openSub(menuNewWorld)
		case 3:
			openSub(menuLoad)
		case 4:
			openSub(menuSettings)
		case 5:
			openSub(menuMods)
		case 6:
			openSub(menuSaveManager)
		case 7:
			openSub(menuHelp)
		case 8:
			openSub(menuConfirm)
		}
	case menuSaveManager:
		if menu.cursor >= len(menu.saves) {
			menuBack()
			return
		}
		menu.selectedSave = menu.saves[menu.cursor]
		openSub(menuSaveAction)
	case menuSaveAction:
		switch menu.cursor {
		case 0:
			src := menu.selectedSave
			dst := src + ".bak"
			if data, err := os.ReadFile(src); err == nil {
				if err := os.WriteFile(dst, data, 0o644); err == nil {
					menu.note = "Copied to " + filepath.Base(dst)
				} else {
					menu.note = "Copy failed: " + err.Error()
				}
			} else {
				menu.note = "Copy failed: " + err.Error()
			}
		case 1:
			name := filepath.Base(menu.selectedSave)
			ui.buf = []rune("rename " + name + " ")
			ui.active = true
			ui.closing = false
			ui.openT = time.Now()
			ui.histIdx = len(ui.hist)
			closeMenu()
		case 2:
			if err := os.Remove(menu.selectedSave); err != nil {
				menu.note = "Delete failed: " + err.Error()
			} else {
				menu.saves = listSaves()
				menu.cursor = 0
				menu.note = "Deleted " + filepath.Base(menu.selectedSave)
			}
		case 3:
			menuBack()
		}
	case menuMods:
		if menu.cursor >= len(installedMods) {
			menuBack()
			return
		}
		id := installedMods[menu.cursor].ID
		if installedMods[menu.cursor].Enabled {
			cmdMod([]string{"disable", id})
		} else {
			cmdMod([]string{"enable", id})
		}
		menu.note = "Mod " + id + " toggled"
	case menuSettings:
		if menu.cursor == 6 {
			menuBack()
		} else {
			menuAdjust(+1)
		}
	case menuLoad:
		if menu.cursor >= len(menu.saves) {
			menuBack()
			return
		}
		out, code := loadSaveFromPath(menu.saves[menu.cursor])
		if code != 0 {
			menu.note = out
			return
		}
		player.jumpY, player.jumpV = 0, 0
		sdfWorld.active = false
		closeMenu()
		setStatus(out)
	case menuNewWorld:
		if menu.cursor >= len(newWorldSizes) {
			menuBack()
			return
		}
		menuGenerate(newWorldSizes[menu.cursor])
	case menuConfirm:
		if menu.cursor == 1 {
			exitChan <- true
			return
		}
		menuBack()
	}
}

func menuGenerate(size int) {
	t0 := time.Now()
	if size >= 600 {
		floorProgress = drawProgressBar
	}
	initWorld(size, 10, time.Now().UnixNano())
	floorProgress = nil
	doors = nil
	openMode = false
	spinOn = false
	player.init(float64(gameMap.startX), float64(gameMap.startY))
	sdfWorld.active = false
	msg := "New world"
	if gameMap.infinite {
		msg = fmt.Sprintf("Infinite chunked world ready, seed %d, %dms", gameMap.seed, time.Since(t0).Milliseconds())
	} else {
		msg = fmt.Sprintf("New world: %d floors %dx%d, generator %s, seed %d, %dms", floorCount, gameMap.width, gameMap.height, generatorName(activeGenerator), gameMap.seed, time.Since(t0).Milliseconds())
	}
	closeMenu()
	setStatus(msg)
}

func menuTitle() string {
	switch menu.mode {
	case menuStart:
		return "TERM MAZE RAYCAST"
	case menuInfinite:
		return "INFINITE MODE"
	case menuPause:
		return "PAUSED"
	case menuSettings:
		return "SETTINGS"
	case menuLoad:
		return "LOAD SAVE"
	case menuNewWorld:
		return "NEW WORLD"
	case menuMods:
		return "MODS"
	case menuSaveManager:
		return "SAVE MANAGER"
	case menuSaveAction:
		return "SAVE ACTIONS"
	case menuHelp:
		return "HELP & CONTROLS"
	case menuModel:
		return "3D ASCII MODEL: " + strings.ToUpper(modelKind)
	case menuConfirm:
		return "QUIT GAME?"
	}
	return ""
}

func menuHelpLines() []string {
	return []string{
		"2 / 8   forward / back",
		"4 / 6   strafe left / right",
		"1 / 3   turn left / right",
		"5       interact: door / ruins / mod rules / fullscreen media",
		"0       lower camera",
		"7 / 9   look up / down",
		"+ / -   widen / narrow FOV",
		"%       minimap on/off",
		"space   jump",
		"/       command panel (Tab completes commands)",
		"/theme  mono/classic/amber/green/christmas/newyear/cyber",
		"/model  show annotated 3D ASCII model",
		"/map    overhead ASCII map   /seed n  fixed seed",
		"E       search wall / take world core / talk",
		"level   list floors, new/save/load a floor",
		"stairs  place up/down stairs ahead",
		"/ mod   install/list/enable mods",
		"Esc     pause menu",
		"q       quit",
	}
}

func centerText(s string, width int) string {
	r := []rune(s)
	if len(r) >= width {
		return string(r[:width])
	}
	pad := width - len(r)
	return strings.Repeat(" ", pad/2) + s + strings.Repeat(" ", pad-pad/2)
}

func clearFrame(w, h int) {
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			rows[y][x] = ' '
			colorRows[y][x] = 0
		}
	}
}

func menuWindow(items []string, cursor, maxRows int) ([]string, int) {
	if maxRows < 1 {
		maxRows = 1
	}
	if len(items) <= maxRows {
		return items, 0
	}
	start := cursor - maxRows/2
	if start < 0 {
		start = 0
	}
	if start+maxRows > len(items) {
		start = len(items) - maxRows
	}
	return items[start : start+maxRows], start
}

func drawMenu(w, h int) {
	if menu.mode == menuOff || w < 20 || h < 10 {
		return
	}
	start := menu.mode == menuStart
	contentW := 34
	if start {
		clearFrame(w, h)
		contentW = w - 4
	}
	inner := []string{centerText(menuTitle(), contentW), strings.Repeat("-", contentW)}
	if start {
		if banner := bannerLines(w); len(banner) > 0 {
			inner = append(append([]string{}, banner...), inner...)
		}
	}
	if menu.mode == menuHelp {
		inner = append(inner, menuHelpLines()...)
	} else if menu.mode == menuModel {
		inner = append(inner, modelArt[modelKind]...)
		inner = append(inner, "", "Models: "+strings.Join(modelKinds(), " ")+"   Esc: back")
	} else {
		items := menuItems()
		maxItems := h - 8
		shown, offset := menuWindow(items, menu.cursor, maxItems)
		for i, item := range shown {
			prefix := "  "
			if i+offset == menu.cursor {
				prefix = "> "
			}
			inner = append(inner, prefix+item)
		}
		if menu.note != "" {
			note := menu.note
			if len(note) > contentW {
				note = note[:contentW]
			}
			inner = append(inner, "", note)
		}
	}
	footer := "Arrows: move/change  Enter: OK  Esc: back"
	if len(footer) > contentW {
		footer = footer[:contentW]
	}
	inner = append(inner, strings.Repeat("-", contentW), footer)
	if len(inner) > h-2 {
		inner = inner[:h-2]
	}

	width := 0
	for _, s := range inner {
		if n := len([]rune(s)); n > width {
			width = n
		}
	}
	width += 4
	if start {
		width = w
	} else if width > w-2 {
		width = w - 2
	}
	if width < 20 {
		return
	}
	innerW := width - 4
	x0, y0 := (w-width)/2, (h-len(inner)-2)/2
	if start {
		x0, y0 = 0, 0
	}
	if y0 < 0 {
		y0 = 0
	}
	put := func(x, y int, r rune) {
		if x >= 0 && x < w && y >= 0 && y < h {
			rows[y][x] = r
			colorRows[y][x] = 0
		}
	}
	b := currentUIBorder()
	put(x0, y0, b.tl)
	put(x0+width-1, y0, b.tr)
	for x := x0 + 1; x < x0+width-1; x++ {
		put(x, y0, b.h)
	}
	for i, s := range inner {
		y := y0 + 1 + i
		if y > y0+len(inner) {
			break
		}
		put(x0, y, b.v)
		put(x0+width-1, y, b.v)
		r := []rune(s)
		if len(r) > innerW {
			r = r[:innerW]
		}
		for j := 0; j < innerW; j++ {
			ch := ' '
			if j < len(r) {
				ch = r[j]
			}
			put(x0+2+j, y, ch)
		}
	}
	last := y0 + len(inner) + 1
	if start {
		last = h - 1
	}
	if last < h {
		put(x0, last, b.bl)
		put(x0+width-1, last, b.br)
		for x := x0 + 1; x < x0+width-1; x++ {
			put(x, last, b.h)
		}
	}
}
