package main

import (
	"fmt"
	"log"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/eiannone/keyboard"
)

type Player struct {
	x         float64
	y         float64
	angle     float64
	pitch     float64
	camHeight float64
	jumpY     float64
	jumpV     float64
}

func (player *Player) init(sx, sy float64) {
	player.x = sx
	player.y = sy
	player.angle = 0.0
	player.pitch = 0.0
	player.camHeight = 0.0
	player.jumpY = 0
	player.jumpV = 0
}

const (
	moveStep   = 0.5
	rotStep    = 0.15
	glideTime  = 250 * time.Millisecond
	glideSpeed = 2.5
	glideRot   = 0.6
	heightStep = 0.15
	pitchSpeed = 0.05
	planeScale = 0.66
	jumpVel    = 5.5
	jumpG      = 20 // gravityacceleration
)

var heldMu sync.Mutex
var pressCount = make(map[rune]uint32)
var seenPress = make(map[rune]uint32)
var glideStart = make(map[rune]time.Time)

var jumpNext bool

func updatePlayer(dt float64) {
	if sdfWorld.active {
		updateSDFPlayer(dt)
		return
	}
	dirX := math.Sin(player.angle)
	dirY := math.Cos(player.angle)
	planeX := math.Cos(player.angle) * planeScale
	planeY := -math.Sin(player.angle) * planeScale

	heldMu.Lock()
	var dx, dy, dAngle float64
	move := func(r rune, sx, sy float64, vel float64) {
		if n := pressCount[r] - seenPress[r]; n > 0 {
			seenPress[r] = pressCount[r]
			dx += sx * float64(n) * moveStep
			dy += sy * float64(n) * moveStep
			glideStart[r] = time.Now()
		} else if t, ok := glideStart[r]; ok && time.Since(t) < glideTime {
			dx += sx * vel * dt
			dy += sy * vel * dt
		}
	}
	turn := func(r rune, sign float64) {
		if n := pressCount[r] - seenPress[r]; n > 0 {
			seenPress[r] = pressCount[r]
			dAngle += sign * float64(n) * rotStep
			glideStart[r] = time.Now()
		} else if t, ok := glideStart[r]; ok && time.Since(t) < glideTime {
			dAngle += sign * glideRot * dt
		}
	}
	move('2', dirX, dirY, glideSpeed)
	move('8', -dirX, -dirY, glideSpeed)
	move('4', -planeX, -planeY, glideSpeed)
	move('6', planeX, planeY, glideSpeed)
	turn('1', -1)
	turn('3', +1)
	if jumpNext {
		jumpNext = false
		if player.jumpY <= 0 && player.jumpV <= 0 {
			player.jumpV = jumpVel
		}
	}
	if player.jumpV != 0 || player.jumpY > 0 {
		player.jumpV -= jumpG * dt
		player.jumpY += player.jumpV * dt
		if player.jumpY < 0 {
			player.jumpY = 0
			player.jumpV = 0
		}
	}
	heldMu.Unlock()

	player.angle += dAngle

	if spinOn {
		player.angle += 0.25 * dt
	}

	nx := player.x + dx
	ny := player.y + dy
	if !isBlocked(int(nx), int(player.y)) {
		player.x = nx
	}
	if !isBlocked(int(player.x), int(ny)) {
		player.y = ny
	}

	cx, cy := int(player.x), int(player.y)
	if gameMap.InBounds(cx, cy) {
		const radius = 5
		for dy := -radius; dy <= radius; dy++ {
			ey := cy + dy
			for dx := -radius; dx <= radius; dx++ {
				ex := cx + dx
				if gameMap.InBounds(ex, ey) {
					gameMap.SetExplored(ex, ey, 1)
				}
			}
		}
		c := gameMap.Cell(cx, cy)
		if c == 'S' || c == 's' {
			onStair()
		} else {
			stairLock = false
		}
	}
}

func (player *Player) move() {
	if err := keyboard.Open(); err != nil {
		log.Fatal(err)
	}
	defer keyboard.Close()

	for {
		char, keyCode, err := keyboard.GetKey()
		if err != nil {
			log.Fatal(err)
		}

		if ui.active {
			handleCmdKey(char, keyCode)
			continue
		}

		if editMode {
			if handleEditKey(char, keyCode) {
				continue
			}
		}

		if spinOn && char != 0 {
			spinOn = false
		}

		if char == 0 {
			switch keyCode {
			case keyboard.KeySpace:
				char = ' '
			case keyboard.KeyEsc:
				char = '\x1b'
			case keyboard.KeyBackspace, keyboard.KeyBackspace2:
				char = 8
			}
		}

		if menu.mode != menuOff {
			handleMenuKey(char, keyCode)
			continue
		}

		if sdfWorld.active {
			switch {
			case char == 'q' || char == 'Q':
				openMenu(menuConfirm)
			case char == '\x1b':
				openMenu(menuPause)
			case char == '/':
				ui.buf = ui.buf[:0]
				ui.active = true
				ui.closing = false
				ui.openT = time.Now()
				ui.histIdx = len(ui.hist)
			case char == '5':
				sdfInteractKey5()
			case char == 'v' || char == 'V':
				cycleSDFVisual()
			case char == '%':
				sdfWorld.minimap = !sdfWorld.minimap
				setStatus(map[bool]string{true: "Minimap: ON", false: "Minimap: OFF"}[sdfWorld.minimap])
			case char == '+' || char == '=':
				settings.FOV = clampF(settings.FOV+0.1, 0.3, 2.0)
				setStatus(fmt.Sprintf("FOV %.1f", settings.FOV))
			case char == '-' || char == '_':
				settings.FOV = clampF(settings.FOV-0.1, 0.3, 2.0)
				setStatus(fmt.Sprintf("FOV %.1f", settings.FOV))
			default:
				// Numpad 1-9, WASD, arrow keys and PgUp/PgDn all map to the
				// same glide/press counters so the endless mode feels like the
				// main game and works on phones without a numpad.
				mapped := rune(0)
				switch {
				case char == 'w' || char == 'W' || keyCode == keyboard.KeyArrowUp:
					mapped = '2'
				case char == 's' || char == 'S' || keyCode == keyboard.KeyArrowDown:
					mapped = '8'
				case char == 'a' || char == 'A':
					mapped = '4'
				case char == 'd' || char == 'D':
					mapped = '6'
				case keyCode == keyboard.KeyArrowLeft:
					mapped = '1'
				case keyCode == keyboard.KeyArrowRight:
					mapped = '3'
				case keyCode == keyboard.KeyPgup:
					mapped = '7'
				case keyCode == keyboard.KeyPgdn:
					mapped = '9'
				case strings.ContainsRune("12346789", char):
					mapped = char
				}
				if mapped != 0 {
					sdfKeyPress(mapped)
				}
			}
			continue
		}

		if fullscreenMediaOn && char != '\x1b' {
			if p := projectionAt(fullscreenMediaX, fullscreenMediaY); p != nil && p.input != nil {
				sendProjectionKey(p, projectionKeyBytes(char, keyCode))
				continue
			}
		}

		switch char {
		case 'q':
			openMenu(menuConfirm)

		case '\x1b':
			if !exitFullscreenMedia() {
				openMenu(menuPause)
			}

		case '/':
			ui.buf = ui.buf[:0]
			ui.active = true
			ui.closing = false
			ui.openT = time.Now()
			ui.histIdx = len(ui.hist)

		case '1', '3', '2', '8', '4', '6':
			heldMu.Lock()
			pressCount[char]++
			glideStart[char] = time.Now()
			heldMu.Unlock()

		case ' ':
			jumpNext = true

		case '5':
			interactKey5()

		case '0':
			player.camHeight = clampF(player.camHeight-heightStep, -2.0, 2.0)

		case '7':
			player.pitch = clampF(player.pitch+pitchSpeed, -0.8, 0.8)

		case '9':
			player.pitch = clampF(player.pitch-pitchSpeed, -0.8, 0.8)

		case '+':
			settings.FOV = clampF(settings.FOV+0.1, 0.3, 2.0)
			setStatus(fmt.Sprintf("FOV %.1f", settings.FOV))

		case '-':
			settings.FOV = clampF(settings.FOV-0.1, 0.3, 2.0)
			setStatus(fmt.Sprintf("FOV %.1f", settings.FOV))

		case 'e', 'E':
			if !interactNPC() && !interactCore() {
				interactEggWall()
			}

		case '%':
			settings.showMinimap = !settings.showMinimap
			if settings.showMinimap {
				setStatus("Minimap: ON")
			} else {
				setStatus("Minimap: OFF")
			}
		}
	}
}

func interactKey5() {
	if fullscreenMediaOn {
		return
	}
	for _, rule := range allInteractRules() {
		if rule.Run() {
			return
		}
	}
}

func projectionKeyBytes(char rune, key keyboard.Key) []byte {
	switch key {
	case keyboard.KeyArrowUp:
		return []byte("\x1b[A")
	case keyboard.KeyArrowDown:
		return []byte("\x1b[B")
	case keyboard.KeyArrowRight:
		return []byte("\x1b[C")
	case keyboard.KeyArrowLeft:
		return []byte("\x1b[D")
	case keyboard.KeyEnter:
		return []byte("\r")
	case keyboard.KeyTab:
		return []byte("\t")
	case keyboard.KeyBackspace, keyboard.KeyBackspace2:
		return []byte("\x7f")
	case keyboard.KeyPgup:
		return []byte("\x1b[5~")
	case keyboard.KeyPgdn:
		return []byte("\x1b[6~")
	}
	if char == 0 {
		return nil
	}
	return []byte(string(char))
}
