package main

import (
	"fmt"
	"math"
	"time"
)

// Endless mode: a real 3D signed-distance-field scene raymarched into ASCII.
// Geometry is procedural and infinite; presentation is identical in style to
// the DDA maze (theme glyphs, distance shading, monochrome-first).

const (
	sdfCellSize = 6.0
	sdfEyeHeight = 1.62
	sdfBodyRadius = 0.3
	sdfMoveStep = 0.36
	sdfGlideMove = 3.2
	sdfTurnStep = 0.15
	sdfGlideTurn = 2.2
	sdfLookStep = 0.07
	sdfGlideLook = 1.1
	sdfGlideWindow = 250 * time.Millisecond
	sdfMaxMarch = 72
	sdfMaxDist = 42.0
	sdfEps = 0.015
	sdfLevelSalt = 0x4f1bbcdcbfa54001
)

const (
	sdfMatFloor = iota + 1
	sdfMatCeiling
	sdfMatWall
	sdfMatEdge
	sdfMatPortal
	sdfMatAccent
)

var sdfVisualNames = []string{"ASCII Clean", "ASCII Shaded", "ASCII Dense"}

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
}

var sdfWorld sdfWorldState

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
	setStatus(fmt.Sprintf("Endless SDF: sector %d, %s / theme %s", sdfWorld.level+1, sdfVisualName(visual), activeTheme().ID))
}

func resetSDFLevel() {
	sdfWorld.levelSeed = sdfWorld.seed ^ (int64(sdfWorld.level)+1)*sdfLevelSalt
	// Pick the clearest point near the starting cell so a landmark never spawns
	// directly in the player's face.
	bestClear, sx, sz := -1.0, sdfCellSize*0.5, sdfCellSize*0.5
	for dz := -2.0; dz <= 2.0; dz += 0.5 {
		for dx := -2.0; dx <= 2.0; dx += 0.5 {
			x, z := sdfCellSize*0.5+dx, sdfCellSize*0.5+dz
			d, _ := sdfMap(x, sdfEyeHeight*0.5, z, sdfWorld.levelSeed)
			if d > bestClear {
				bestClear, sx, sz = d, x, z
			}
		}
	}
	sdfWorld.x, sdfWorld.z = sx, sz
	sdfWorld.yaw, sdfWorld.pitch, sdfWorld.phase, sdfWorld.walkAmp = 0, 0, 0, 0
	// Portal sits a few cells away in a deterministic direction.
	px := 3 + int(sdfHash(sdfWorld.levelSeed, 1, 1, 33)%4)
	pz := 2 + int(sdfHash(sdfWorld.levelSeed, 2, 1, 33)%4)
	sdfWorld.portalX = float64(px)*sdfCellSize + sdfCellSize*0.5
	sdfWorld.portalZ = float64(pz)*sdfCellSize + sdfCellSize*0.5
	heldMu.Lock()
	for k := range pressCount {
		seenPress[k] = pressCount[k]
	}
	heldMu.Unlock()
}

func advanceSDFLevel() {
	sdfWorld.level++
	resetSDFLevel()
	setStatus(fmt.Sprintf("SDF Sector %d", sdfWorld.level+1))
}

func exitInfiniteSDF() {
	sdfWorld.active = false
	closeMenu()
	setStatus("DDA maze world")
}

func cycleSDFVisual() {
	sdfWorld.visual = (sdfWorld.visual + 1) % len(sdfVisualNames)
	setStatus("Endless view: " + sdfVisualName(sdfWorld.visual))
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

func sdfSphere(px, py, pz, cx, cy, cz, r float64) float64 {
	return math.Hypot(math.Hypot(px-cx, py-cy), pz-cz) - r
}

func sdfBox(px, py, pz, cx, cy, cz, hx, hy, hz float64) float64 {
	dx := math.Abs(px-cx) - hx
	dy := math.Abs(py-cy) - hy
	dz := math.Abs(pz-cz) - hz
	ox, oy, oz := math.Max(dx, 0), math.Max(dy, 0), math.Max(dz, 0)
	return math.Hypot(ox, math.Hypot(oy, oz)) + math.Min(math.Max(dx, math.Max(dy, dz)), 0)
}

func sdfTorus(px, py, pz, cx, cy, cz, major, minor float64) float64 {
	q := math.Hypot(px-cx, pz-cz) - major
	return math.Hypot(q, py-cy) - minor
}

// sdfMap returns the signed distance to the infinite 3D structure and a material id.
func sdfMap(x, y, z float64, seed int64) (float64, int) {
	cx := math.Floor(x / sdfCellSize)
	cz := math.Floor(z / sdfCellSize)
	h := sdfHash(seed, int(cx), int(cz), 91)
	ceilH := 3.4 + 0.5*sdfUnit(h)
	variant := sdfUnit(h >> 8)

	// Floor and ceiling planes.
	df, dc := y, ceilH-y
	dist, mat := df, sdfMatFloor
	if dc < df {
		dist, mat = dc, sdfMatCeiling
	}

	// Landmarks sit off the central aisle so corridors stay traversable and
	// the player can read depth instead of spawning inside a solid shape.
	ox := cx*sdfCellSize + sdfCellSize*(0.24+0.52*sdfUnit(h>>16))
	oz := cz*sdfCellSize + sdfCellSize*(0.24+0.52*sdfUnit(h>>24))

	// Boundary ribs with wide openings so every cell connects to its neighbors.
	openY := 2.35
	ribX := sdfBox(x, y-openY*0.5, z, (cx+1.0)*sdfCellSize, openY*0.5, cz*sdfCellSize, 0.22, openY*0.5, 1.05)
	ribZ := sdfBox(x, y-openY*0.5, z, cx*sdfCellSize, openY*0.5, (cz+1.0)*sdfCellSize, 1.05, openY*0.5, 0.22)
	// Lintel above the doorway.
	lintel := sdfBox(x, y-(openY+0.35), z, (cx+1.0)*sdfCellSize, openY+0.35, cz*sdfCellSize, 0.22, 0.35, 1.05)
	lintel2 := sdfBox(x, y-(openY+0.35), z, cx*sdfCellSize, openY+0.35, (cz+1.0)*sdfCellSize, 1.05, 0.35, 0.22)
	for _, d := range []float64{ribX, ribZ, lintel, lintel2} {
		if d < dist {
			dist, mat = d, sdfMatEdge
		}
	}

	// Per-cell 3D landmark (true volume, not a 2D grid cell).
	var landmark float64
	switch {
	case variant < 0.20: // twin fluted columns + floating orb
		pillarD := math.Min(
			sdfSphere(x, y, z, ox, 1.5, oz, 0.34),
			sdfSphere(x, y, z, ox+0.8, 1.5, oz-0.4, 0.30),
		)
		orb := sdfSphere(x, y, z, ox, ceilH*0.66, oz, 0.5)
		landmark = math.Min(pillarD, orb)
	case variant < 0.40: // upright ring arch
		landmark = sdfTorus(x, y, z, ox, 1.35, oz, 0.95, 0.16)
	case variant < 0.60: // stepped pyramid hanging from the ceiling
		py := ceilH - 1.0
		step1 := sdfBox(x, y, z, ox, py, oz, 1.1, 0.16, 1.1)
		step2 := sdfBox(x, y, z, ox, py-0.32, oz, 0.75, 0.16, 0.75)
		step3 := sdfBox(x, y, z, ox, py-0.64, oz, 0.4, 0.16, 0.4)
		landmark = math.Min(step1, math.Min(step2, step3))
	case variant < 0.80: // twin monoliths with a gap
		m1 := sdfBox(x, y, z, ox, 1.1, oz, 0.24, 1.1, 0.55)
		m2 := sdfBox(x, y, z, ox+0.85, 1.1, oz-0.35, 0.24, 1.1, 0.55)
		landmark = math.Min(m1, m2)
	default: // suspended hollow cube frame
		outer := sdfBox(x, y, z, ox, ceilH*0.58, oz, 0.68, 0.68, 0.68)
		inner := sdfBox(x, y, z, ox, ceilH*0.58, oz, 0.52, 0.52, 0.52)
		landmark = math.Max(outer, -inner)
	}
	if landmark < dist {
		dist, mat = landmark, sdfMatAccent
	}

	// Portal ring: vertical luminous torus leading to the next sector.
	portal := sdfTorus(x, y, z, sdfWorld.portalX, 1.45, sdfWorld.portalZ, 0.85, 0.14)
	if portal < dist {
		dist, mat = portal, sdfMatPortal
	}
	return dist, mat
}

func sdfNormal(x, y, z float64, seed int64) (float64, float64, float64) {
	e := 0.02
	d1, _ := sdfMap(x+e, y, z, seed)
	d2, _ := sdfMap(x-e, y, z, seed)
	d3, _ := sdfMap(x, y+e, z, seed)
	d4, _ := sdfMap(x, y-e, z, seed)
	d5, _ := sdfMap(x, y, z+e, seed)
	d6, _ := sdfMap(x, y, z-e, seed)
	nx, ny, nz := d1-d2, d3-d4, d5-d6
	l := math.Hypot(nx, math.Hypot(ny, nz))
	if l < 1e-6 {
		return 0, 1, 0
	}
	return nx / l, ny / l, nz / l
}

func sdfCanStand(x, z float64) bool {
	d, _ := sdfMap(x, sdfEyeHeight*0.5, z, sdfWorld.levelSeed)
	return d > sdfBodyRadius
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
	if math.Hypot(sdfWorld.x-sdfWorld.portalX, sdfWorld.z-sdfWorld.portalZ) < 1.1 {
		advanceSDFLevel()
	}
}

func sdfRamp(k float64, dense bool) rune {
	ramp := " .:-=+*#%@"
	if dense {
		ramp = " .'`^\",:;Il!i><~+_-?][}{1)(|\\/tfjrxnuvczXYUJCLQ0OZmwqpdbkhao*#MW&8%B@$"
	}
	idx := int(clampF(k*float64(len(ramp)-1), 0, float64(len(ramp)-1)))
	return rune(ramp[idx])
}

func sdfHUD(w, h int) {
	for x := 0; x < w; x++ {
		rows[h-1][x] = ' '
		colorRows[h-1][x] = 0
	}
	text := fmt.Sprintf(" SDF SECTOR %d  %s  THEME:%s  V:view  ESC:pause ",
		sdfWorld.level+1, sdfVisualName(sdfWorld.visual), activeTheme().ID)
	for i, r := range text {
		if i >= w {
			break
		}
		rows[h-1][i] = r
	}
}

func renderInfiniteSDF(w, h int) {
	th := activeTheme()
	fgMode := th.FGMode && !th.Mono
	step := 1
	if w > 120 || h > 42 {
		step = 2
	}
	bob := math.Sin(sdfWorld.phase) * 0.035 * sdfWorld.walkAmp
	posY := sdfEyeHeight + bob
	dirX, dirZ := math.Sin(sdfWorld.yaw), math.Cos(sdfWorld.yaw)
	seed := sdfWorld.levelSeed
	dense := sdfWorld.visual == 2
	shaded := sdfWorld.visual >= 1

	for x := 0; x < w; x += step {
		cameraX := (2.0*float64(x)/float64(w) - 1.0) * settings.FOV
		planeX, planeZ := math.Cos(sdfWorld.yaw)*planeScale, -math.Sin(sdfWorld.yaw)*planeScale
		rdx := dirX + planeX*cameraX
		rdz := dirZ + planeZ*cameraX
		baseY := math.Tan(sdfWorld.pitch * 0.55)

		for sx := 0; sx < step && x+sx < w; sx++ {
			col := x + sx
			for y := 0; y < h-1; y++ {
				ch := ' '
				var colr uint32
				// Vertical offset per scanline keeps the scene centered on horizon.
				v := (1.0 - 2.0*float64(y)/float64(h)) * 0.42
				ldy := baseY + v
				ll := math.Hypot(rdx, math.Hypot(ldy, rdz))
				lx, ly, lz := rdx/ll, ldy/ll, rdz/ll
				dt, mt, ok := sdfMarch(sdfWorld.x, posY, sdfWorld.z, lx, ly, lz, seed)
				if ok {
					px, py, pz := sdfWorld.x+lx*dt, posY+ly*dt, sdfWorld.z+lz*dt
					nx, ny, nz := sdfNormal(px, py, pz, seed)
					light := clampF(0.28+0.72*math.Max(0, -0.45*nx+0.86*ny-0.25*nz), 0.12, 1.0)
					shade := light / (1 + dt*0.045)
					switch mt {
					case sdfMatFloor:
						if shaded {
							k := clampF(shade*0.75, 0, 1)
							ch = sdfRamp(k, dense)
							ch = floorGlyphFromRamp(th, k, ch)
						} else if len(th.Floor) > 0 {
							k := clampF((1-dt/sdfMaxDist)*2.2, 0, 1)
							ch = th.Floor[int(k*float64(len(th.Floor)-1))]
						}
						if fgMode {
							colr = themeColor(sdfBase(th.FloorRGB), clampF(shade*0.8, 0, 1))
						}
					case sdfMatCeiling:
						if th.Ceiling != ' ' && dt < 18 && sdfUnit(sdfHash(seed, int(math.Floor(px)), int(math.Floor(pz)), 71)) > 0.94 {
							ch = th.Ceiling
						} else if shaded {
							ch = sdfRamp(clampF(shade*0.5, 0, 1), dense)
						}
						if fgMode {
							colr = themeColor(sdfBase(th.CeilRGB), clampF(shade*0.7, 0, 1))
						}
					case sdfMatPortal:
						ch = th.Core
						if fgMode {
							colr = themeColor(sdfBase(th.SpecialRGB), 1.0)
						}
					case sdfMatEdge:
						ch = sdfGlyph(th, mt, shade, dt, ny, shaded, dense)
						if fgMode {
							colr = themeColor(sdfBase(th.EdgeRGB), shade)
						}
					case sdfMatAccent:
						ch = sdfGlyph(th, mt, shade, dt, ny, shaded, dense)
						if fgMode {
							colr = themeColor(sdfBase(th.AccentRGB), shade)
						}
					default:
						ch = sdfRamp(clampF(shade, 0, 1), dense)
						if fgMode {
							colr = themeColor(sdfBase(th.WallRGB), shade)
						}
					}
				}
				rows[y][col] = ch
				colorRows[y][col] = colr
			}
		}
	}
	sdfHUD(w, h)
}

func sdfMarch(ox, oy, oz, dx, dy, dz float64, seed int64) (float64, int, bool) {
	var t float64
	for t < sdfMaxDist {
		d, m := sdfMap(ox+dx*t, oy+dy*t, oz+dz*t, seed)
		if d < sdfEps {
			return t, m, true
		}
		t += math.Max(d*0.85, 0.02)
	}
	return 0, 0, false
}

func sdfGlyph(th theme, mt int, shade, dt, ny float64, shaded, dense bool) rune {
	if shaded {
		return sdfRamp(clampF(shade, 0, 1), dense)
	}
	// Clean mode: depth-banded ASCII with structural cues on nearby surfaces.
	if dt < 5.5 {
		switch mt {
		case sdfMatEdge:
			if math.Abs(ny) > 0.6 {
				return th.Wall[1]
			}
			return th.Wall[0]
		case sdfMatAccent:
			if dt < 2.5 {
				return th.Wall[4]
			}
		}
	}
	return sdfRamp(clampF(shade, 0, 1), false)
}

func floorGlyphFromRamp(th theme, k float64, fallback rune) rune {
	if len(th.Floor) == 0 {
		return fallback
	}
	return th.Floor[int(clampF(k, 0, 0.999)*float64(len(th.Floor)))]
}
