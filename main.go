package main

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/eiannone/keyboard"
	"golang.org/x/sys/unix"
)

var exitChan = make(chan bool)

var gameMap Map
var player Player
var settings Settings
var screen Screen

var statusMsg string
var statusUntil int64

var colStart, colEnd []int
var colWallX []float64
var colRayX, colRayY []float64
var colEgg []int
var colDist []float64
var colSide []int
var colImg []*WallImage
var colStair []bool
var colStairDown []bool
var colDoorHit []bool
var colCoreHit []bool
var rows [][]rune
var prevRows [][]rune
var rowDirty []bool
var colorRows, prevColorRows [][]uint32
var frameBuf = newFrameWriter()
var frameCapture bool

func termSize() (int, int) {
	ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0, 0
	}
	return int(ws.Col), int(ws.Row)
}

func setStatus(s string) {
	statusMsg = s
	statusUntil = time.Now().UnixNano() + int64(1500*time.Millisecond)
}

func main() {
	stdinFD := int(os.Stdin.Fd())
	origTermios, _ := unix.IoctlGetTermios(stdinFD, unix.TCGETS)
	restoreTermios := func() {
		if origTermios != nil {
			unix.IoctlSetTermios(stdinFD, unix.TCSETS, origTermios)
		}
	}
	defer restoreTermios()
	initTheme()

	interactiveCommandRunner = func(path string, args []string) error {
		_ = keyboard.Close()
		restoreTermios()
		fmt.Print("\x1b[0m\x1b[?25h\x1b[?1049l")
		defer func() {
			fmt.Print("\x1b[?1049h\x1b[2J\x1b[?25l")
			_ = keyboard.Open()
		}()
		c := exec.Command(path, args...)
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		return c.Run()
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	go func() {
		<-sig
		restoreTermios()
		fmt.Println("\r\nExited with Ctrl-C")
		os.Exit(0)
	}()

	size, saveFile := parseArgs(os.Args[1:])
	loaded := false
	status := ""
	if saveFile != "" {
		p, err := resolveStartupSavePath(saveFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		out, code := loadSaveFromPath(p)
		if code != 0 {
			fmt.Fprintln(os.Stderr, out)
			os.Exit(1)
		}
		loaded = true
		status = out
	} else {
		t0 := time.Now()
		floors := requestedFloors
		if floors < 1 {
			floors = 10
		}
		if size >= 600 {
			floorProgress = drawProgressBar
		}
		initWorld(size, floors, time.Now().UnixNano())
		floorProgress = nil
		if gameMap.infinite {
			status = fmt.Sprintf("[%s/%d cores] Infinite chunked world ready in %dms", platformName(), maxWorkers(), time.Since(t0).Milliseconds())
		} else {
			status = fmt.Sprintf("[%s/%d cores] %d floors %dx%d %s generated in %dms", platformName(), maxWorkers(), floorCount, gameMap.width, gameMap.height, generatorName(activeGenerator), time.Since(t0).Milliseconds())
		}
	}

	settings.init()
	screen.init()
	if frameExportMode != "" {
		if frameExportSeed != 0 {
			initWorld(gameMap.width, floorCount, frameExportSeed)
			if !loaded {
				player.init(float64(gameMap.startX), float64(gameMap.startY))
			}
		}
		exportFrame()
		return
	}
	if !loaded {
		player.init(float64(gameMap.startX), float64(gameMap.startY))
	}
	setStatus(status)
	scanMods()
	openMenu(menuStart)

	go player.move()

	defer func() {
		for _, v := range videos {
			stopAudio(v.Audio)
		}
		stopAllProjections()
	}()

	fmt.Printf("\x1b[?1049h\x1b[2J\x1b[?25l")
	defer fmt.Printf("\x1b[?25h\x1b[?1049l")

	var lastTermCheck = time.Now()
	var lastFrame = time.Now()
	var lastDraw = time.Now()

	for {
		select {
		case <-exitChan:
			fmt.Println("Exiting game loop...")
			return
		default:
		}

		now := time.Now()

		if now.Sub(lastTermCheck) >= 100*time.Millisecond {
			lastTermCheck = now
			if cw, ch := termSize(); cw > 0 && ch > 0 {
				if cw != screen.width || ch != screen.height {
					screen.width, screen.height = cw, ch
					if screen.width < 20 {
						screen.width = 20
					}
					if screen.height < 10 {
						screen.height = 10
					}
					setStatus(fmt.Sprintf("Terminal resized: %dx%d", screen.width, screen.height))
				}
			}
		}

		dt := now.Sub(lastFrame).Seconds()
		if dt > 0.05 {
			dt = 0.05
		}
		lastFrame = now
		if menu.mode == menuOff && currentFullscreenMedia() == nil {
			updatePlayer(dt)
		}

		if menu.mode != menuOff || ui.active || ui.closing || time.Since(lastDraw) >= settings.drawInterval {
			render()
			lastDraw = time.Now()
		}

		if sleep := settings.frameTime - time.Since(now); sleep > 0 {
			time.Sleep(sleep)
		}
	}
}

func newFrameWriter() []byte {
	return make([]byte, 0, 64<<10)
}

func ensureBuffers(w, h int) (resized bool) {
	if len(rows) != h || (h > 0 && len(rows[0]) != w) || len(colStart) != w {
		rows = make([][]rune, h)
		for y := 0; y < h; y++ {
			rows[y] = make([]rune, w)
		}
		prevRows = make([][]rune, h)
		for y := 0; y < h; y++ {
			prevRows[y] = make([]rune, w)
		}
		rowDirty = make([]bool, h)
		colorRows = make([][]uint32, h)
		for y := 0; y < h; y++ {
			colorRows[y] = make([]uint32, w)
		}
		prevColorRows = make([][]uint32, h)
		for y := 0; y < h; y++ {
			prevColorRows[y] = make([]uint32, w)
		}
		colStart = make([]int, w)
		colEnd = make([]int, w)
		colWallX = make([]float64, w)
		colRayX = make([]float64, w)
		colRayY = make([]float64, w)
		colEgg = make([]int, w)
		colDist = make([]float64, w)
		colSide = make([]int, w)
		colImg = make([]*WallImage, w)
		colStair = make([]bool, w)
		colStairDown = make([]bool, w)
		colDoorHit = make([]bool, w)
		colCoreHit = make([]bool, w)
		return true
	}
	return false
}

func render() {
	w, h := screen.width, screen.height
	resized := ensureBuffers(w, h)

	if im := currentFullscreenMedia(); im != nil {
		drawFullscreenMedia(w, h, im)
		flushFrame(w, h, resized)
		return
	}
	if sdfWorld.active {
		renderInfiniteSDF(w, h)
		if !ui.active && time.Now().UnixNano() < statusUntil {
			drawStatus(w, h)
		}
		drawMenu(w, h)
		flushFrame(w, h, resized)
		return
	}

	dirX := math.Sin(player.angle)
	dirY := math.Cos(player.angle)
	planeX := math.Cos(player.angle) * planeScale
	planeY := -math.Sin(player.angle) * planeScale

	pitchOffset := int(float64(h) * player.pitch * 0.4)
	heightShift := int((player.camHeight + player.jumpY*0.6) * 6)
	horizon := h/2 + pitchOffset + heightShift

	px, py := player.x, player.y

	const maxRaySteps = 512

	for x := 0; x < w; x++ {
		cameraX := (2.0*float64(x)/float64(w) - 1.0) * settings.FOV
		rayDirX := dirX + planeX*cameraX
		rayDirY := dirY + planeY*cameraX
		colRayX[x] = rayDirX
		colRayY[x] = rayDirY

		mapX, mapY := int(px), int(py)

		var deltaDistX, deltaDistY, sideDistX, sideDistY float64
		var stepX, stepY int
		side := 0

		if rayDirX == 0 {
			deltaDistX = 1e30
		} else {
			deltaDistX = math.Abs(1.0 / rayDirX)
		}
		if rayDirY == 0 {
			deltaDistY = 1e30
		} else {
			deltaDistY = math.Abs(1.0 / rayDirY)
		}

		if rayDirX < 0 {
			stepX, sideDistX = -1, (px-float64(mapX))*deltaDistX
		} else {
			stepX, sideDistX = 1, (float64(mapX)+1.0-px)*deltaDistX
		}
		if rayDirY < 0 {
			stepY, sideDistY = -1, (py-float64(mapY))*deltaDistY
		} else {
			stepY, sideDistY = 1, (float64(mapY)+1.0-py)*deltaDistY
		}

		for steps := 0; steps < maxRaySteps; steps++ {
			if sideDistX < sideDistY {
				sideDistX += deltaDistX
				mapX += stepX
				side = 0
			} else {
				sideDistY += deltaDistY
				mapY += stepY
				side = 1
			}
			if !gameMap.InBounds(mapX, mapY) {
				break
			}
			cell := gameMap.Cell(mapX, mapY)
			if cell == '#' || cell == 'S' || cell == 's' || cell == 'C' || closedDoorAt(mapX, mapY) {
				break
			}
		}

		perpWallDist := sideDistX - deltaDistX
		if side == 1 {
			perpWallDist = sideDistY - deltaDistY
		}
		if perpWallDist <= 0 {
			perpWallDist = 0.001
		}

		var wallX float64
		if side == 0 {
			wallX = py + perpWallDist*rayDirY
		} else {
			wallX = px + perpWallDist*rayDirX
		}
		wallX -= math.Floor(wallX)

		lineHeight := int(float64(h) / perpWallDist)
		drawStart := -lineHeight/2 + h/2 + pitchOffset + heightShift
		if drawStart < 0 {
			drawStart = 0
		}
		drawEnd := lineHeight/2 + h/2 + pitchOffset + heightShift
		if drawEnd >= h {
			drawEnd = h - 1
		}

		colStart[x] = drawStart
		colEnd[x] = drawEnd
		colWallX[x] = wallX
		colDist[x] = perpWallDist
		colSide[x] = side
		colEgg[x] = 0
		colImg[x] = nil
		colStair[x] = false
		colStairDown[x] = false
		colDoorHit[x] = false
		colCoreHit[x] = false
		if gameMap.InBounds(mapX, mapY) {
			colEgg[x] = gameMap.EggAt(mapX, mapY)
			if _, _, im := imgLinkAt(mapX, mapY); im != nil {
				colImg[x] = im
			}
			c := gameMap.Cell(mapX, mapY)
			colStair[x] = c == 'S'
			colStairDown[x] = c == 's'
			colCoreHit[x] = c == 'C'
			colDoorHit[x] = closedDoorAt(mapX, mapY)
		}
	}

	th := activeTheme()
	pal := wallGlyphs()
	wallRamp := " .:-=+*#%@"
	fxTick := int(time.Now().UnixNano() / 700000000)
	for y := 0; y < h; y++ {
		r := rows[y]
		cr := colorRows[y]
		for x := 0; x < w; x++ {
			ds, de := colStart[x], colEnd[x]
			ch := ' '
			col := uint32(0)
			if y >= ds && y <= de {
				wx := colWallX[x]
				edge := wx
				if edge > 0.5 {
					edge = 1.0 - edge
				}
				isVertical := edge < 0.08
				isHorizontal := y == ds || y == de
				dist := colDist[x]
				shade := clampF(1.0/(1.0+dist*0.08), 0.12, 1.0)
				if colSide[x] == 1 {
					shade *= 0.78
				}
				if im, c, ok := mediaCell(colImg[x], colEgg[x], wx, y, ds, de); ok {
					ch = im
					col = c
				} else if colDoorHit[x] {
					ch = doorTexture(edge, y, ds, de, wx)
					col = themeColor(th.AccentRGB, shade)
				} else if colCoreHit[x] {
					ch = coreTexture(wx, y, ds, de)
					col = themeColor(th.SpecialRGB, 0.65+0.35*shade)
				} else if colStair[x] || colStairDown[x] {
					up := colStair[x]
					top := ds + int(float64(de-ds+1)*wx*0.55)
					switch {
					case y < top:
						ch = ' '
					case y == top:
						if up {
							ch = th.StairUp
						} else {
							ch = th.StairDown
						}
					default:
						ch = pal[1]
					}
					col = themeColor(th.AccentRGB, shade)
				} else if len(modWallChars) > 0 && !isVertical && !isHorizontal {
					ch = modWallChars[(int(wx*float64(len(modWallChars)))+y)%len(modWallChars)]
					col = themeColor(th.WallRGB, shade)
				} else {
					switch {
					case isVertical && isHorizontal:
						ch = pal[4]
						col = themeColor(th.EdgeRGB, shade)
					case isVertical:
						ch = pal[0]
						col = themeColor(th.EdgeRGB, shade)
					case isHorizontal:
						switch {
						case player.pitch > 0.05:
							ch = pal[2]
						case player.pitch < -0.05:
							ch = pal[3]
						default:
							ch = pal[1]
						}
						col = themeColor(th.EdgeRGB, shade)
					default:
						// Solid depth shading makes the 3D volume readable.
						if !th.Mono {
							idx := int(clampF(shade*float64(len(wallRamp)-1), 1, float64(len(wallRamp)-1)))
							ch = rune(wallRamp[idx])
						}
						col = themeColor(th.WallRGB, shade)
					}
				}
			} else if y < horizon {
				wx := px + rowDistance(horizon-y, h)*colRayX[x]
				wy := py + rowDistance(horizon-y, h)*colRayY[x]
				if ceilingLightAt(wx, wy, gameMap.seed) {
					ch = ceilingLightRune(wx, wy, gameMap.seed)
					col = themeColor(th.AccentRGB, 0.9)
				} else if modCeilingChar != 0 {
					ch = modCeilingChar
					col = themeColor(th.CeilRGB, 0.5)
				} else if th.Effect == "snow" {
					sex := int(math.Floor(wx*2)) + fxTick
					sey := int(math.Floor(wy*2)) + fxTick/2
					if ceilingLightHash(gameMap.seed, sex, sey, 13)%97 == 0 {
						ch = '*'
						col = themeColor(th.SpecialRGB, 0.95)
					}
				} else if th.Effect == "fireworks" && y < horizon/2 {
					bx := int(math.Floor(wx/4)) + fxTick/3
					by := int(math.Floor(wy/4))
					if ceilingLightHash(gameMap.seed, bx, by, 29)%31 == 0 {
						ch = map[uint64]rune{0: '*', 1: '+', 2: '.'}[ceilingLightHash(gameMap.seed, x, y, 31)%3]
						col = themeColor(map[uint64]uint32{0: th.SpecialRGB, 1: th.AccentRGB, 2: th.WallRGB}[ceilingLightHash(gameMap.seed, bx, by, 37)%3], 0.95)
					}
				}
			} else if y > horizon {
				t := float64(y-horizon) / float64(max(1, h-horizon))
				if len(modFloorChars) > 0 {
					ch = modFloorChars[int(t*float64(len(modFloorChars)))%len(modFloorChars)]
					col = themeColor(th.FloorRGB, 0.3+0.6*(1-t))
					goto nextCell
				}
				if len(th.Floor) > 0 {
					idx := int(t * float64(len(th.Floor)))
					if idx >= len(th.Floor) {
						idx = len(th.Floor) - 1
					}
					ch = th.Floor[idx]
				}
				col = themeColor(th.FloorRGB, 0.25+0.65*(1-t))
			}
		nextCell:
			r[x] = ch
			cr[x] = col
		}
	}

	if settings.showMinimap {
		drawMinimap(w, h)
	}
	if editMode {
		drawEditWindow(w, h)
	}
	if !ui.active && time.Now().UnixNano() < statusUntil {
		drawStatus(w, h)
	}
	drawCmdPanel(w, h)
	drawMenu(w, h)

	flushFrame(w, h, resized)
}

func flushFrame(w, h int, resized bool) {
	if frameCapture {
		return
	}
	th := activeTheme()
	fgMode := th.FGMode
	colorSeq := "\x1b[48;2;"
	if fgMode {
		colorSeq = "\x1b[38;2;"
	}
	if th.Mono {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				colorRows[y][x] = 0
			}
		}
	}
	frameBuf = frameBuf[:0]
	if resized {
		frameBuf = append(frameBuf, '\x1b', '[', '2', 'J')
	}
	anyChange := resized
	for y := 0; y < h; y++ {
		r, p := rows[y], prevRows[y]
		rc, pc := colorRows[y], prevColorRows[y]
		d := false
		for x := 0; x < w; x++ {
			if r[x] != p[x] || rc[x] != pc[x] {
				d = true
				break
			}
		}
		rowDirty[y] = d
		if d {
			anyChange = true
		}
	}
	if !anyChange {
		return
	}

	for y := 0; y < h; y++ {
		if !rowDirty[y] {
			continue
		}
		frameBuf = append(frameBuf, '\x1b', '[')
		frameBuf = append(frameBuf, strconv.Itoa(y+1)...)
		frameBuf = append(frameBuf, ';', '1', 'H')
		r := rows[y]
		rc := colorRows[y]
		cur := uint32(0)
		for x := 0; x < w; x++ {
			c := rc[x]
			switch {
			case c != 0 && c != cur:
				frameBuf = append(frameBuf, colorSeq...)
				frameBuf = append(frameBuf, strconv.Itoa(int(c>>16))...)
				frameBuf = append(frameBuf, ';')
				frameBuf = append(frameBuf, strconv.Itoa(int(c>>8&0xff))...)
				frameBuf = append(frameBuf, ';')
				frameBuf = append(frameBuf, strconv.Itoa(int(c&0xff))...)
				frameBuf = append(frameBuf, 'm')
				cur = c
			case c == 0 && cur != 0:
				frameBuf = append(frameBuf, "\x1b[0m"...)
				cur = 0
			}
			frameBuf = appendRune(frameBuf, r[x])
		}
		if cur != 0 {
			frameBuf = append(frameBuf, "\x1b[0m"...)
		}
		copy(prevRows[y], r)
		copy(prevColorRows[y], rc)
	}
	os.Stdout.Write(frameBuf)
}

func appendRune(buf []byte, r rune) []byte {
	if r < 0x80 {
		return append(buf, byte(r))
	}
	return append(buf, string(r)...)
}

func drawMinimap(w, h int) {
	rw, rh := w/2, h/2
	if rw < 8 || rh < 8 {
		return
	}
	fogged := gameMap.infinite || (!gameMap.infinite && len(gameMap.explored) == len(gameMap.grid))
	for y := 0; y < rh; y++ {
		for x := 0; x < rw; x++ {
			colorRows[y][x] = 0
			if y == 0 || y == rh-1 || x == 0 || x == rw-1 {
				rows[y][x] = '|'
				continue
			}
			mapx := int(player.x) + (x - rw/2)
			mapy := int(player.y) + (y - rh/2)
			if !gameMap.InBounds(mapx, mapy) || (fogged && gameMap.ExploredAt(mapx, mapy) == 0) {
				rows[y][x] = ' '
				continue
			}
			if doorIdxAt(mapx, mapy) >= 0 {
				rows[y][x] = 'D'
				continue
			}
			c := gameMap.Cell(mapx, mapy)
			if c == 'S' || c == 's' {
				rows[y][x] = map[bool]rune{true: '>', false: '<'}[c == 'S']
				continue
			}
			if c == 'C' {
				rows[y][x] = '@'
				continue
			}
			npcHere := false
			for _, npc := range allNPCs() {
				if npc.X == mapx && npc.Y == mapy {
					npcHere = true
					break
				}
			}
			if npcHere {
				rows[y][x] = 'N'
				continue
			}
			if _, _, im := imgLinkAt(mapx, mapy); im != nil {
				rows[y][x] = 'I'
				continue
			}
			if c == '#' {
				rows[y][x] = '#'
				if gameMap.EggAt(mapx, mapy) != 0 {
					rows[y][x] = '%'
				}
			} else {
				rows[y][x] = ' '
			}
		}
	}
	rows[rh/2][rw/2] = 'P'
	colorRows[rh/2][rw/2] = 0
}

func drawStatus(w, h int) {
	if len(statusMsg) == 0 {
		return
	}
	r := rows[h-1]
	rc := colorRows[h-1]
	for i := range r {
		r[i] = ' '
		rc[i] = 0
	}
	pos := 0
	for _, c := range statusMsg {
		if pos >= w {
			break
		}
		r[pos] = c
		pos++
	}
}

const (
	ceilingLightSpacing = 6.0
	ceilingLightInset   = 2.0
	ceilingLightSize    = 2.0
)

var ceilingLightRunes = []rune{'o', 'O', '0', '8', '&', '?'}

func rowDistance(p, h int) float64 {
	if p <= 0 {
		return 0
	}
	return 0.5 * float64(h) / float64(p)
}

func ceilingLightHash(seed int64, tx, ty int, kind ...uint64) uint64 {
	mix := uint64(0xD6E8FEB86659FD93)
	if len(kind) > 0 {
		mix ^= kind[0] * 0xBF58476D1CE4E5B9
	}
	h := uint64(seed) ^ uint64(tx)*0x9E3779B97F4A7C15 ^ uint64(ty)*0xC2B2AE3D27D4EB4F ^ mix
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return h
}

func ceilingLightEnabled(seed int64, tx, ty int) bool {
	return ceilingLightHash(seed, tx, ty)%100 < 34
}

func ceilingLightAt(wx, wy float64, seed int64) bool {
	tx := int(math.Floor(wx / ceilingLightSpacing))
	ty := int(math.Floor(wy / ceilingLightSpacing))
	if !ceilingLightEnabled(seed, tx, ty) {
		return false
	}
	lx := wx - float64(tx)*ceilingLightSpacing
	ly := wy - float64(ty)*ceilingLightSpacing
	return lx >= ceilingLightInset && lx <= ceilingLightInset+ceilingLightSize && ly >= ceilingLightInset && ly <= ceilingLightInset+ceilingLightSize
}

func ceilingLightRune(wx, wy float64, seed int64) rune {
	tx := int(math.Floor(wx / ceilingLightSpacing))
	ty := int(math.Floor(wy / ceilingLightSpacing))
	lx := wx - float64(tx)*ceilingLightSpacing - ceilingLightInset
	ly := wy - float64(ty)*ceilingLightSpacing - ceilingLightInset
	px := int(math.Floor(lx / ceilingLightSize * 3))
	py := int(math.Floor(ly / ceilingLightSize * 3))
	h := ceilingLightHash(seed^0x85ebca6b, tx*3+px, ty*5+py)
	return ceilingLightRunes[h%uint64(len(ceilingLightRunes))]
}

func parseArgs(args []string) (size int, saveFile string) {
	size = 200
	requestedFloors = 0
	positional := 0
	for i := 0; i < len(args); i++ {
		a := args[i]
		if parseExportArgs(a) {
			continue
		}
		switch {
		case a == "-s" || a == "--save":
			if i+1 < len(args) {
				saveFile = args[i+1]
				i++
			}
		case strings.HasPrefix(a, "--save="):
			saveFile = strings.TrimPrefix(a, "--save=")
		case strings.HasPrefix(a, "-s="):
			saveFile = strings.TrimPrefix(a, "-s=")
		case strings.HasPrefix(a, "-s") && len(a) > 2:
			saveFile = a[2:]
		case a == "-f" || a == "--floors":
			if i+1 < len(args) {
				if n, err := strconv.Atoi(args[i+1]); err == nil && n > 0 {
					requestedFloors = n
				}
				i++
			}
		case strings.HasPrefix(a, "--floors="):
			if n, err := strconv.Atoi(strings.TrimPrefix(a, "--floors=")); err == nil && n > 0 {
				requestedFloors = n
			}
		default:
			if n, err := strconv.Atoi(a); err == nil && n > 0 {
				if positional == 0 {
					size = n
				} else if positional == 1 {
					requestedFloors = n
				}
				positional++
			}
		}
	}
	return size, saveFile
}
