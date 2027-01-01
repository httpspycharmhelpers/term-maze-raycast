package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Offline frame export: produce deterministic ASCII frames for demos,
// README screenshots and video material without touching raw terminal mode.
var (
	frameExportMode  string
	frameExportCols  = 80
	frameExportRows  = 28
	frameExportSeed   int64
	frameExportAngle  float64
	frameExportPlain  bool
	frameExportEngine string
	frameExportVisual int
)

func parseExportArgs(a string) bool {
	switch {
	case a == "--frame":
		frameExportMode = "scene"
		return true
	case strings.HasPrefix(a, "--frame="):
		frameExportMode = strings.TrimPrefix(a, "--frame=")
		return true
	case strings.HasPrefix(a, "--model="):
		frameExportMode = "model"
		modelKind = strings.TrimPrefix(a, "--model=")
		return true
	case strings.HasPrefix(a, "--theme="):
		currentThemeID = strings.TrimPrefix(a, "--theme=")
		return true
	case strings.HasPrefix(a, "--cols="):
		if n, err := strconv.Atoi(strings.TrimPrefix(a, "--cols=")); err == nil && n >= 20 {
			frameExportCols = n
		}
		return true
	case strings.HasPrefix(a, "--rows="):
		if n, err := strconv.Atoi(strings.TrimPrefix(a, "--rows=")); err == nil && n >= 10 {
			frameExportRows = n
		}
		return true
	case strings.HasPrefix(a, "--seed="):
		if n, err := strconv.ParseInt(strings.TrimPrefix(a, "--seed="), 10, 64); err == nil {
			frameExportSeed = n
		}
		return true
	case strings.HasPrefix(a, "--angle="):
		if v, err := strconv.ParseFloat(strings.TrimPrefix(a, "--angle="), 64); err == nil {
			frameExportAngle = v
		}
		return true
	case a == "--plain":
		frameExportPlain = true
		return true
	case strings.HasPrefix(a, "--engine="):
		frameExportEngine = strings.ToLower(strings.TrimPrefix(a, "--engine="))
		return true
	case strings.HasPrefix(a, "--visual="):
		if n, err := strconv.Atoi(strings.TrimPrefix(a, "--visual=")); err == nil {
			frameExportVisual = n
		}
		return true
	}
	return false
}

func exportFrame() {
	w, h := frameExportCols, frameExportRows
	screen.width, screen.height = w, h
	ensureBuffers(w, h)
	menu.mode = menuOff
	ui.active, ui.closing = false, false
	statusMsg = ""
	showMinimapSaved := settings.showMinimap
	settings.showMinimap = false
	frameCapture = true
	defer func() {
		settings.showMinimap = showMinimapSaved
		frameCapture = false
	}()

	switch frameExportMode {
	case "model":
		clearFrame(w, h)
		lines, ok := modelArt[modelKind]
		if !ok {
			lines = modelArt["corridor"]
		}
		placeCentered(lines, w, h)
	case "banner":
		clearFrame(w, h)
		lines := bannerLines(w)
		lines = append(lines, "", "  3D ASCII RAYCAST MAZE  |  /theme  /model  /map  /mod")
		placeCentered(lines, w, h)
	default:
		if frameExportEngine == "sdf" || frameExportEngine == "endless" {
			sdfWorld.active = true
			sdfWorld.seed = frameExportSeed
			if sdfWorld.seed == 0 {
				sdfWorld.seed = 2026
			}
			sdfWorld.level = 0
			sdfWorld.visual = frameExportVisual
			resetSDFLevel()
			sdfWorld.yaw = frameExportAngle
			renderInfiniteSDF(w, h)
		} else {
			if frameExportAngle != 0 {
				player.angle = frameExportAngle
			}
			render()
		}
	}
	dumpFrame(w, h)
}

func placeCentered(lines []string, w, h int) {
	y0 := (h - len(lines)) / 2
	if y0 < 0 {
		y0 = 0
	}
	for i, line := range lines {
		y := y0 + i
		if y >= h {
			break
		}
		x0 := (w - len(line)) / 2
		if x0 < 0 {
			x0 = 0
		}
		for j, r := range []rune(line) {
			x := x0 + j
			if x >= 0 && x < w {
				rows[y][x] = r
			}
		}
	}
}

func dumpFrame(w, h int) {
	th := activeTheme()
	useColor := !th.Mono && !frameExportPlain && th.FGMode
	cur := uint32(0)
	for y := 0; y < h; y++ {
		last := w - 1
		for last >= 0 && rows[y][last] == ' ' {
			last--
		}
		if last < 0 {
			fmt.Println()
			continue
		}
		var sb strings.Builder
		for x := 0; x <= last; x++ {
			c := uint32(0)
			if useColor {
				c = colorRows[y][x]
			}
			if c != cur {
				if c == 0 {
					sb.WriteString("\x1b[0m")
				} else {
					fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm", c>>16&0xff, c>>8&0xff, c&0xff)
				}
				cur = c
			}
			sb.WriteRune(rows[y][x])
		}
		if cur != 0 {
			sb.WriteString("\x1b[0m")
		}
		fmt.Println(sb.String())
	}
}
