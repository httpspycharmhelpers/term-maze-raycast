package main

import (
	"fmt"
	"math"
	"time"

	"github.com/httpspycharmhelpers/term-maze-raycast/level0gen"
)

type sdfWorldState struct {
	active    bool
	seed      int64
	levelSeed int64
	level     int
	visual    int
	x, z      float64
	yaw       float64
	pitch     float64
	phase     float64
	walkAmp   float64
	portalX   float64
	portalZ   float64
	world     level0gen.World
	ceil      []float32
	wallTop   []float32
	wallThick []float32
	baseCeil  float64
}

var sdfWorld sdfWorldState

const (
	sdfViewMono = iota
	sdfViewColor
	sdfViewCharColor
)

var sdfVisualNames = []string{"Monochrome ASCII", "Color", "ASCII + color"}

const (
	sdfEyeHeight   = 1.62
	sdfBodyRadius  = 0.26
	sdfMoveStep    = 0.36
	sdfGlideMove   = 3.1
	sdfTurnStep    = 0.15
	sdfGlideTurn   = 2.2
	sdfLookStep    = 0.07
	sdfGlideLook   = 1.1
	sdfGlideWindow = 250 * time.Millisecond
	sdfLevelSalt   = 0x4f1bbcdcbfa54001
)

func sdfVisualName(v int) string {
	if v >= 0 && v < len(sdfVisualNames) {
		return sdfVisualNames[v]
	}
	return sdfVisualNames[0]
}

func startInfiniteSDF(visual int) {
	sdfWorld.active = true
	sdfWorld.seed = time.Now().UnixNano()
	sdfWorld.level = 0
	sdfWorld.visual = visual
	resetSDFLevel()
	closeMenu()
	setStatus(fmt.Sprintf("Infinite Backrooms: Level 0, %s", sdfVisualName(visual)))
}

func resetSDFLevel() {
	sdfWorld.levelSeed = sdfWorld.seed ^ (int64(sdfWorld.level)+1)*sdfLevelSalt
	buildSDFLevel()
	heldMu.Lock()
	for k := range pressCount {
		seenPress[k] = pressCount[k]
	}
	heldMu.Unlock()
}

func advanceSDFLevel() {
	sdfWorld.level++
	resetSDFLevel()
	setStatus(fmt.Sprintf("Level 0 sector %d", sdfWorld.level+1))
}

func exitInfiniteSDF() {
	sdfWorld.active = false
	sdfWorld.world = level0gen.World{}
	sdfWorld.ceil = nil
	sdfWorld.wallTop = nil
	sdfWorld.wallThick = nil
	closeMenu()
	setStatus("Classic world")
}

func cycleSDFVisual() {
	sdfWorld.visual = (sdfWorld.visual + 1) % len(sdfVisualNames)
	setStatus("Infinite view: " + sdfVisualName(sdfWorld.visual))
}

func sdfHash(seed int64, a, b int, kind uint64) uint64 {
	h := uint64(seed) ^ uint64(a)*0x9E3779B97F4A7C15 ^ uint64(b)*0xC2B2AE3D27D4EB4F ^ kind*0xD6E8FEB86659FD93
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return h
}

func sdfUnit(h uint64) float64 { return float64(h&0xffffff) / float64(1<<24) }

func buildSDFLevel() {
	cfg := level0gen.DefaultGenConfig(sdfWorld.levelSeed)
	cfg.Width, cfg.Height = 80, 80
	cfg.Fill = 0.56
	cfg.Rooms, cfg.RoomMin, cfg.RoomMax = 6, 6, 20
	cfg.PillarRooms, cfg.PillarMin, cfg.PillarMax, cfg.PillarSpace = 5, 12, 26, 4
	cfg.PolyRooms, cfg.PolyMin, cfg.PolyMax = 5, 4, 12
	cfg.Walkers, cfg.WalkerSteps, cfg.WalkerRadius = 12, 700, 2
	cfg.WalkerTurn, cfg.WalkerBranch = 0.72, 0.025
	world := level0gen.GenerateWorld(cfg)
	sdfWorld.world = world
	sdfWorld.baseCeil = 3.05 + 0.35*sdfUnit(sdfHash(sdfWorld.levelSeed, 1, 2, 71))
	sx, sy := world.FindSpawn()
	sdfWorld.x, sdfWorld.z = float64(sx)+0.5, float64(sy)+0.5
	sdfWorld.yaw, sdfWorld.pitch, sdfWorld.phase, sdfWorld.walkAmp = 0, 0, 0, 0
	n := world.Width * world.Height
	sdfWorld.ceil = make([]float32, n)
	sdfWorld.wallTop = make([]float32, n)
	sdfWorld.wallThick = make([]float32, n)
	for y := 0; y < world.Height; y++ {
		for x := 0; x < world.Width; x++ {
			i := y*world.Width + x
			h := sdfHash(sdfWorld.levelSeed, x, y, 91)
			kind := world.KindAt(x, y)
			ceil := sdfWorld.baseCeil
			switch kind {
			case level0gen.KindCorridor:
				ceil = sdfWorld.baseCeil - 0.18
			case level0gen.KindRoom:
				ceil = sdfWorld.baseCeil + 0.25
			case level0gen.KindPoly:
				ceil = sdfWorld.baseCeil + 0.42
			case level0gen.KindHall:
				ceil = sdfWorld.baseCeil + 0.72
			}
			ceil += (sdfUnit(h>>8) - 0.5) * 0.18
			sdfWorld.ceil[i] = float32(ceil)
			sdfWorld.wallThick[i] = float32(0.15 + 0.3*sdfUnit(h>>16))
		}
	}
	for y := 0; y < world.Height; y++ {
		for x := 0; x < world.Width; x++ {
			if world.At(x, y) != level0gen.CellWall {
				continue
			}
			i := y*world.Width + x
			top := sdfWorld.baseCeil
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if world.At(x+dx, y+dy) == level0gen.CellFloor {
						j := (y+dy)*world.Width + x + dx
						if j >= 0 && j < len(sdfWorld.ceil) && float64(sdfWorld.ceil[j]) > top {
							top = float64(sdfWorld.ceil[j])
						}
					}
				}
			}
			h := sdfHash(sdfWorld.levelSeed, x, y, 97)
			if sdfUnit(h) < 0.12 {
				top *= 0.62
			} else {
				top += 0.08 + 0.18*sdfUnit(h>>8)
			}
			sdfWorld.wallTop[i] = float32(top)
		}
	}
	sdfWorld.portalX, sdfWorld.portalZ = sdfFindPortal(world, sx, sy)
}

func sdfFindPortal(world level0gen.World, sx, sy int) (float64, float64) {
	bestX, bestY := sx, sy
	bestDist := -1.0
	for y := 2; y < world.Height-2; y++ {
		for x := 2; x < world.Width-2; x++ {
			if world.At(x, y) != level0gen.CellFloor {
				continue
			}
			if world.At(x+1, y) != level0gen.CellFloor || world.At(x-1, y) != level0gen.CellFloor ||
				world.At(x, y+1) != level0gen.CellFloor || world.At(x, y-1) != level0gen.CellFloor {
				continue
			}
			d := math.Abs(float64(x-sx)) + math.Abs(float64(y-sy))
			if d > 14 && d > bestDist {
				bestDist, bestX, bestY = d, x, y
			}
		}
	}
	return float64(bestX) + 0.5, float64(bestY) + 0.5
}

func sdfIndexAt(x, y int) int {
	if x < 0 || y < 0 || x >= sdfWorld.world.Width || y >= sdfWorld.world.Height {
		return -1
	}
	return y*sdfWorld.world.Width + x
}

func sdfCanStand(x, z float64) bool {
	w := sdfWorld.world
	for _, p := range [][2]float64{{0, 0}, {sdfBodyRadius, 0}, {-sdfBodyRadius, 0}, {0, sdfBodyRadius}, {0, -sdfBodyRadius}} {
		cx, cz := int(math.Floor(x+p[0])), int(math.Floor(z+p[1]))
		if w.At(cx, cz) == level0gen.CellWall {
			return false
		}
	}
	return true
}

func updateSDFPlayer(dt float64) {
	heldMu.Lock()
	var dx, dz, turn, look float64
	move := func(r rune, sx, sz, vel float64) {
		if n := pressCount[r] - seenPress[r]; n > 0 {
			seenPress[r] = pressCount[r]
			dx += sx * float64(n) * sdfMoveStep
			dz += sz * float64(n) * sdfMoveStep
			glideStart[r] = time.Now()
		} else if t, ok := glideStart[r]; ok && time.Since(t) < sdfGlideWindow {
			dx += sx * vel * dt
			dz += sz * vel * dt
		}
	}
	turnKey := func(r rune, sign float64) {
		if n := pressCount[r] - seenPress[r]; n > 0 {
			seenPress[r] = pressCount[r]
			turn += sign * float64(n) * sdfTurnStep
			glideStart[r] = time.Now()
		} else if t, ok := glideStart[r]; ok && time.Since(t) < sdfGlideWindow {
			turn += sign * sdfGlideTurn * dt
		}
	}
	lookKey := func(r rune, sign float64) {
		if n := pressCount[r] - seenPress[r]; n > 0 {
			seenPress[r] = pressCount[r]
			look += sign * float64(n) * sdfLookStep
			glideStart[r] = time.Now()
		} else if t, ok := glideStart[r]; ok && time.Since(t) < sdfGlideWindow {
			look += sign * sdfGlideLook * dt
		}
	}
	dirX, dirZ := math.Sin(sdfWorld.yaw), math.Cos(sdfWorld.yaw)
	sideX, sideZ := math.Cos(sdfWorld.yaw), -math.Sin(sdfWorld.yaw)
	move('2', dirX, dirZ, sdfGlideMove)
	move('8', -dirX, -dirZ, sdfGlideMove)
	move('6', sideX, sideZ, sdfGlideMove)
	move('4', -sideX, -sideZ, sdfGlideMove)
	turnKey('1', -1)
	turnKey('3', +1)
	lookKey('7', +1)
	lookKey('9', -1)
	heldMu.Unlock()

	sdfWorld.yaw += turn
	sdfWorld.pitch = clampF(sdfWorld.pitch+look, -0.45, 0.45)
	if l := math.Hypot(dx, dz); l > 1 {
		dx, dz = dx/l, dz/l
	}
	moved := false
	if sdfCanStand(sdfWorld.x+dx, sdfWorld.z) {
		sdfWorld.x += dx
		moved = moved || dx != 0
	}
	if sdfCanStand(sdfWorld.x, sdfWorld.z+dz) {
		sdfWorld.z += dz
		moved = moved || dz != 0
	}
	if moved {
		sdfWorld.phase += math.Hypot(dx, dz) * 2.5
		sdfWorld.walkAmp = math.Min(1, sdfWorld.walkAmp+dt*5)
	} else {
		sdfWorld.walkAmp = math.Max(0, sdfWorld.walkAmp-dt*3)
	}
	if math.Hypot(sdfWorld.x-sdfWorld.portalX, sdfWorld.z-sdfWorld.portalZ) < 0.85 {
		advanceSDFLevel()
	}
}

func sdfShade(c uint32, k float64) uint32 {
	k = clampF(k, 0, 1)
	r := uint32(float64(c>>16&0xff) * k)
	g := uint32(float64(c>>8&0xff) * k)
	b := uint32(float64(c&0xff) * k)
	return r<<16 | g<<8 | b
}

func sdfRune(k float64) rune {
	const ramp = " .:-=+*#%"
	idx := int(clampF(k*float64(len(ramp)-1), 0, float64(len(ramp)-1)))
	return rune(ramp[idx])
}

func sdfHUD(w, h int) {
	text := fmt.Sprintf(" LEVEL 0 / SECTOR %d  %s  V:view  ESC:pause ", sdfWorld.level+1, sdfVisualName(sdfWorld.visual))
	for i, r := range text {
		if i >= w {
			break
		}
		rows[h-1][i] = r
		colorRows[h-1][i] = 0
	}
}

func sdfFloorRune(kind uint8, t float64) rune {
	switch kind {
	case level0gen.KindHall:
		if t < 0.22 {
			return ','
		}
		if t < 0.58 {
			return ':'
		}
		return '-'
	case level0gen.KindRoom:
		if t < 0.18 {
			return ','
		}
		if t < 0.52 {
			return '.'
		}
		return ':'
	default:
		if t < 0.2 {
			return ','
		}
		if t < 0.56 {
			return '.'
		}
		return ':'
	}
}

func renderInfiniteSDF(w, h int) {
	world := sdfWorld.world
	if world.Width <= 0 || world.Height <= 0 {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				rows[y][x] = ' '
				colorRows[y][x] = 0
			}
		}
		sdfHUD(w, h)
		return
	}
	dirX, dirZ := math.Sin(sdfWorld.yaw), math.Cos(sdfWorld.yaw)
	planeX, planeZ := math.Cos(sdfWorld.yaw)*planeScale, -math.Sin(sdfWorld.yaw)*planeScale
	bob := math.Sin(sdfWorld.phase) * 0.035 * sdfWorld.walkAmp
	posY := sdfEyeHeight + bob
	horizon := h/2 + int(float64(h)*sdfWorld.pitch*0.35)
	focal := float64(h) / 3.1
	light := sdfVecLite{-0.45, 0.86, 0.28}
	ln := math.Sqrt(light.x*light.x + light.y*light.y + light.z*light.z)
	light.x, light.y, light.z = light.x/ln, light.y/ln, light.z/ln
	step := 1
	if w > 150 || h > 48 {
		step = 2
	}

	for x := 0; x < w; x += step {
		cameraX := (2.0*float64(x)/float64(w) - 1.0) * settings.FOV
		rdx, rdz := dirX+planeX*cameraX, dirZ+planeZ*cameraX
		mapX, mapZ := int(sdfWorld.x), int(sdfWorld.z)
		var deltaX, deltaZ float64 = 1e30, 1e30
		if rdx != 0 {
			deltaX = math.Abs(1 / rdx)
		}
		if rdz != 0 {
			deltaZ = math.Abs(1 / rdz)
		}
		var stepX, stepZ int
		var sideX, sideZ float64
		if rdx < 0 {
			stepX, sideX = -1, (sdfWorld.x-float64(mapX))*deltaX
		} else {
			stepX, sideX = 1, (float64(mapX)+1-sdfWorld.x)*deltaX
		}
		if rdz < 0 {
			stepZ, sideZ = -1, (sdfWorld.z-float64(mapZ))*deltaZ
		} else {
			stepZ, sideZ = 1, (float64(mapZ)+1-sdfWorld.z)*deltaZ
		}
		side := 0
		hit := false
		prevX, prevZ := mapX, mapZ
		for i := 0; i < 128; i++ {
			prevX, prevZ = mapX, mapZ
			if sideX < sideZ {
				sideX += deltaX
				mapX += stepX
				side = 0
			} else {
				sideZ += deltaZ
				mapZ += stepZ
				side = 1
			}
			if mapX < 0 || mapZ < 0 || mapX >= world.Width || mapZ >= world.Height {
				break
			}
			if world.At(mapX, mapZ) == level0gen.CellWall {
				hit = true
				break
			}
		}
		var perp float64
		var wallX float64
		var idx, prevIdx int
		if hit {
			perp = sideX - deltaX
			if side == 1 {
				perp = sideZ - deltaZ
			}
			if perp <= 0.001 {
				perp = 0.001
			}
			if side == 0 {
				wallX = sdfWorld.z + perp*rdz
			} else {
				wallX = sdfWorld.x + perp*rdx
			}
			wallX -= math.Floor(wallX)
			idx = sdfIndexAt(mapX, mapZ)
			prevIdx = sdfIndexAt(prevX, prevZ)
		}
		var wallTop, wallThick, ceilH float64 = sdfWorld.baseCeil + 0.4, 0.25, sdfWorld.baseCeil
		if idx >= 0 {
			wallTop = float64(sdfWorld.wallTop[idx])
			wallThick = float64(sdfWorld.wallThick[idx])
		}
		if prevIdx >= 0 {
			ceilH = float64(sdfWorld.ceil[prevIdx])
		}

		topY := horizon - int((wallTop-posY)*focal/math.Max(perp, 0.001))
		botY := horizon + int(posY*focal/math.Max(perp, 0.001))
		if hit {
			if topY < 0 {
				topY = 0
			}
			if botY >= h {
				botY = h - 1
			}
		} else {
			topY, botY = h, -1
		}
		edgeWidth := clampF(wallThick*0.55, 0.08, 0.26)

		for sx := 0; sx < step && x+sx < w; sx++ {
			col := x + sx
			for y := 0; y < h; y++ {
				ch := ' '
				colr := uint32(0)
				if hit && y >= topY && y <= botY {
					edge := wallX
					if edge > 0.5 {
						edge = 1 - edge
					}
					diff := math.Abs(-light.x*rdx - light.z*rdz)
					shade := 0.3 + 0.7*diff
					if side == 1 {
						shade *= 0.78
					}
					shade /= 1 + perp*0.035
					if edge < edgeWidth || y <= topY+1 || y >= botY-1 {
						shade *= 0.72
					}
					if sdfWorld.visual == sdfViewMono {
						if edge < edgeWidth {
							ch = '|'
						} else if y <= topY+1 || y >= botY-1 {
							ch = '='
						} else {
							ch = sdfRune(shade)
						}
					} else {
						base := uint32(0xb8ad8c)
						if edge < edgeWidth {
							base = 0x6f6859
						}
						if y <= topY+1 || y >= botY-1 {
							base = 0xd0c8a8
						}
						if sdfWorld.visual == sdfViewCharColor {
							ch = sdfRune(shade)
							shade *= 0.55
						}
						colr = sdfShade(base, shade)
					}
				} else if y < horizon {
					p := math.Max(1, float64(horizon-y))
					dist := (ceilH - posY) * focal / p
					wx, wz := sdfWorld.x+rdx*dist, sdfWorld.z+rdz*dist
					cx, cz := int(math.Floor(wx)), int(math.Floor(wz))
					idx = sdfIndexAt(cx, cz)
					lightOn := ceilingLightAt(wx, wz, sdfWorld.seed)
					if lightOn {
						ch = ceilingLightRune(wx, wz, sdfWorld.seed)
					}
					if sdfWorld.visual == sdfViewMono {
						if !lightOn {
							ch = ' '
						}
					} else {
						k := 0.2 + 0.35/(1+dist*0.05)
						if lightOn {
							k = 0.95
						}
						if sdfWorld.visual == sdfViewCharColor && lightOn {
							k *= 0.6
						}
						colr = sdfShade(0x9a927e, k)
					}
					_ = idx
				} else {
					p := math.Max(1, float64(y-horizon))
					dist := posY * focal / p
					wx, wz := sdfWorld.x+rdx*dist, sdfWorld.z+rdz*dist
					cx, cz := int(math.Floor(wx)), int(math.Floor(wz))
					idx = sdfIndexAt(cx, cz)
					kind := uint8(level0gen.KindCorridor)
					if idx >= 0 {
						kind = world.KindAt(cx, cz)
					}
					t := clampF(dist/24, 0, 1)
					if sdfWorld.visual == sdfViewMono {
						ch = sdfFloorRune(kind, t)
					} else {
						colr = sdfShade(0x7d735f, 0.22+0.4*(1-t))
						if sdfWorld.visual == sdfViewCharColor {
							ch = sdfFloorRune(kind, t)
							colr = sdfShade(0x7d735f, 0.16+0.25*(1-t))
						}
					}
				}
				rows[y][col] = ch
				colorRows[y][col] = colr
			}
		}
	}
	sdfDrawPortal(w, h)
	sdfHUD(w, h)
}

type sdfVecLite struct{ x, y, z float64 }

func sdfDrawPortal(w, h int) {
	dx := sdfWorld.portalX - sdfWorld.x
	dz := sdfWorld.portalZ - sdfWorld.z
	dist := math.Hypot(dx, dz)
	if dist < 0.4 || dist > 28 {
		return
	}
	angle := math.Atan2(dx, dz) - sdfWorld.yaw
	for angle > math.Pi {
		angle -= 2 * math.Pi
	}
	for angle < -math.Pi {
		angle += 2 * math.Pi
	}
	cameraX := math.Tan(angle) / planeScale
	screenX := int((cameraX/settings.FOV + 1) * 0.5 * float64(w))
	if screenX < 0 || screenX >= w || math.Abs(angle) > 0.9*settings.FOV {
		return
	}
	height := int((2.2 * float64(h)) / (3.1 * dist))
	width := int(float64(height) * 0.55)
	if height < 3 {
		height = 3
	}
	if width < 1 {
		width = 1
	}
	centerY := h/2 + int(float64(h)*sdfWorld.pitch*0.35) - int((0.25*float64(h))/(3.1*dist))
	top := centerY - height/2
	bottom := centerY + height/2
	if top < 0 {
		top = 0
	}
	if bottom >= h {
		bottom = h - 1
	}
	for y := top; y <= bottom; y++ {
		for x := screenX - width; x <= screenX+width; x++ {
			if x < 0 || x >= w {
				continue
			}
			border := y == top || y == bottom || x == screenX-width || x == screenX+width
			if sdfWorld.visual == sdfViewMono {
				if border {
					rows[y][x] = '@'
					colorRows[y][x] = 0
				}
				continue
			}
			rows[y][x] = ' '
			if sdfWorld.visual == sdfViewCharColor {
				rows[y][x] = '@'
				colorRows[y][x] = sdfShade(0xd8c35b, 0.35)
			} else {
				colorRows[y][x] = sdfShade(0xd8c35b, 0.85)
			}
		}
	}
}
