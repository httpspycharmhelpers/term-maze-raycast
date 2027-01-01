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
	sdfMaxMarch = 38
	sdfMaxDist = 30.0
	sdfEps = 0.02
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
	dx, dy, dz := px-cx, py-cy, pz-cz
	return math.Sqrt(dx*dx+dy*dy+dz*dz) - r
}

func sdfBox(px, py, pz, cx, cy, cz, hx, hy, hz float64) float64 {
	dx := math.Abs(px-cx) - hx
	dy := math.Abs(py-cy) - hy
	dz := math.Abs(pz-cz) - hz
	ox, oy, oz := math.Max(dx, 0), math.Max(dy, 0), math.Max(dz, 0)
	return math.Sqrt(ox*ox+oy*oy+oz*oz) + math.Min(math.Max(dx, math.Max(dy, dz)), 0)
}

func sdfTorus(px, py, pz, cx, cy, cz, major, minor float64) float64 {
	dx, dz := px-cx, pz-cz
	q := math.Sqrt(dx*dx+dz*dz) - major
	dy := py-cy
	return math.Sqrt(q*q+dy*dy) - minor
}

// Per-cell hash cache: sdfMap is called thousands of times per frame from
// march steps and normals, so hashing the same cell repeatedly is wasteful.
type sdfCellKey struct {
	cx, cz int
	seed   int64
}

type sdfCellInfo struct {
	ceilH   float64
	ox, oz  float64
	variant float64
	hash    uint64
}

const sdfCacheMask = 1023

var sdfCellCache [sdfCacheMask + 1]sdfCellKey
var sdfCellData [sdfCacheMask + 1]sdfCellInfo
var sdfCacheFilled [sdfCacheMask + 1]bool

func sdfCell(cx, cz int, seed int64) sdfCellInfo {
	key := sdfCellKey{cx, cz, seed}
	idx := uint64(cx*73856093^cz*19349663^int(seed)*83492791) & sdfCacheMask
	if sdfCacheFilled[idx] && sdfCellCache[idx] == key {
		return sdfCellData[idx]
	}
	h := sdfHash(seed, cx, cz, 91)
	info := sdfCellInfo{
		ceilH:   3.4 + 0.5*sdfUnit(h),
		ox:      float64(cx)*sdfCellSize + sdfCellSize*(0.24+0.52*sdfUnit(h>>16)),
		oz:      float64(cz)*sdfCellSize + sdfCellSize*(0.24+0.52*sdfUnit(h>>24)),
		variant: sdfUnit(h >> 8),
		hash:    h,
	}
	sdfCellCache[idx] = key
	sdfCellData[idx] = info
	sdfCacheFilled[idx] = true
	return info
}

// sdfMap returns the signed distance to the infinite 3D structure and a material id.
func sdfMap(x, y, z float64, seed int64) (float64, int) {
	cx := int(math.Floor(x / sdfCellSize))
	cz := int(math.Floor(z / sdfCellSize))
	cell := sdfCell(cx, cz, seed)
	ceilH, variant, ox, oz := cell.ceilH, cell.variant, cell.ox, cell.oz

	// Floor and ceiling planes.
	df, dc := y, ceilH-y
	dist, mat := df, sdfMatFloor
	if dc < df {
		dist, mat = dc, sdfMatCeiling
	}

	// Boundary ribs with wide openings so every cell connects to its neighbors.
	openY := 2.35
	ribX := sdfBox(x, y-openY*0.5, z, float64(cx+1)*sdfCellSize, openY*0.5, float64(cz)*sdfCellSize, 0.22, openY*0.5, 1.05)
	ribZ := sdfBox(x, y-openY*0.5, z, float64(cx)*sdfCellSize, openY*0.5, float64(cz+1)*sdfCellSize, 1.05, openY*0.5, 0.22)
	if ribX < dist {
		dist, mat = ribX, sdfMatEdge
	}
	if ribZ < dist {
		dist, mat = ribZ, sdfMatEdge
	}
	// Lintel above the doorway.
	lintel := sdfBox(x, y-(openY+0.35), z, float64(cx+1)*sdfCellSize, openY+0.35, float64(cz)*sdfCellSize, 0.22, 0.35, 1.05)
	lintel2 := sdfBox(x, y-(openY+0.35), z, float64(cx)*sdfCellSize, openY+0.35, float64(cz+1)*sdfCellSize, 1.05, 0.35, 0.22)
	if lintel < dist {
		dist, mat = lintel, sdfMatEdge
	}
	if lintel2 < dist {
		dist, mat = lintel2, sdfMatEdge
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
	// Skip the torus computation entirely far from the portal.
	if math.Abs(x-sdfWorld.portalX) < 2.0 && math.Abs(z-sdfWorld.portalZ) < 2.0 {
		portal := sdfTorus(x, y, z, sdfWorld.portalX, 1.45, sdfWorld.portalZ, 0.85, 0.14)
		if portal < dist {
			dist, mat = portal, sdfMatPortal
		}
	}
	return dist, mat
}

// Tetrahedral 4-tap normal: 4 sdfMap calls instead of 6.
func sdfNormal(x, y, z float64, seed int64) (float64, float64, float64) {
	e := 0.025
	d1, _ := sdfMap(x+e, y-e, z-e, seed)
	d2, _ := sdfMap(x-e, y-e, z+e, seed)
	d3, _ := sdfMap(x-e, y+e, z-e, seed)
	d4, _ := sdfMap(x+e, y+e, z+e, seed)
	nx := d1 - d2 - d3 + d4
	ny := -d1 - d2 + d3 + d4
	nz := -d1 + d2 - d3 + d4
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-6 {
		return 0, 1, 0
	}
	return nx / l, ny / l, nz / l
}

// sdfLampDistance reports the distance to the nearest ceiling lamp fixture
// and the cell height there. Lamps sit at every cell center so corridors are
// lit by discrete, readable sources rather than uniform dimness.
func sdfLampDistance(px, py, pz float64, seed int64) (float64, float64) {
	cx := int(math.Round(px/sdfCellSize - 0.5))
	cz := int(math.Round(pz/sdfCellSize - 0.5))
	cell := sdfCell(cx, cz, seed)
	dx := px - (float64(cx) + 0.5)*sdfCellSize
	dy := py - (cell.ceilH - 0.12)
	dz := pz - (float64(cz) + 0.5)*sdfCellSize
	return math.Sqrt(dx*dx + dy*dy + dz*dz), cell.ceilH
}

func sdfLighting(px, py, pz, dt, nx, ny, nz float64, seed int64) float64 {
	diffuse := math.Max(0, -0.35*nx+0.85*ny-0.2*nz)
	lampD, _ := sdfLampDistance(px, py, pz, seed)
	lamp := 1.0 / (1.0 + lampD*lampD*0.22)
	pdx, pdz := px-sdfWorld.portalX, pz-sdfWorld.portalZ
	portal := 1.0 / (1.0 + (pdx*pdx+pdz*pdz)*0.12)
	raw := 0.52 + 0.32*diffuse + 0.48*lamp + 0.30*portal
	return clampF(raw/(1.0+dt*0.016), 0.32, 1.0)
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
	ystep := 1
	if w*h > 900 || w > 120 || h > 42 {
		step = 2
		ystep = 2
	}
	bob := math.Sin(sdfWorld.phase) * 0.035 * sdfWorld.walkAmp
	posY := sdfEyeHeight + bob
	dirX, dirZ := math.Sin(sdfWorld.yaw), math.Cos(sdfWorld.yaw)
	planeX, planeZ := math.Cos(sdfWorld.yaw)*planeScale, -math.Sin(sdfWorld.yaw)*planeScale
	baseY := math.Tan(sdfWorld.pitch * 0.55)
	seed := sdfWorld.levelSeed
	dense := sdfWorld.visual == 2
	shaded := sdfWorld.visual >= 1

	for x := 0; x < w; x += step {
		cameraX := (2.0*float64(x)/float64(w) - 1.0) * settings.FOV
		rdx := dirX + planeX*cameraX
		rdz := dirZ + planeZ*cameraX

		for sx := 0; sx < step && x+sx < w; sx++ {
			col := x + sx
			for y := 0; y < h-1; y += ystep {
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
					// Floor/ceiling have exact plane normals; skip 4tap normals there.
					var nx, ny, nz float64
					switch mt {
					case sdfMatFloor:
						nx, ny, nz = 0, 1, 0
					case sdfMatCeiling:
						nx, ny, nz = 0, -1, 0
					default:
						nx, ny, nz = sdfNormal(px, py, pz, seed)
					}
					shade := sdfLighting(px, py, pz, dt, nx, ny, nz, seed)
					switch mt {
					case sdfMatFloor:
						if shaded {
							k := clampF(shade*0.75, 0.18, 1)
							ch = floorGlyphFromRamp(th, k, sdfRamp(k, dense))
						} else if len(th.Floor) > 0 {
							k := clampF(shade*0.9, 0, 1)
							ch = th.Floor[int(k*float64(len(th.Floor)-1))]
						} else {
							ch = sdfRamp(clampF(shade, 0.2, 1), false)
						}
						if fgMode {
							colr = themeColor(sdfBase(th.FloorRGB), clampF(shade*0.9, 0, 1))
						}
					case sdfMatCeiling:
						lampD, _ := sdfLampDistance(px, py, pz, seed)
						if lampD < 0.42 && dt < 28 {
							ch = th.Ceiling
							if ch == ' ' {
								ch = '@'
							}
							if fgMode {
								colr = themeColor(sdfBase(th.SpecialRGB), 1.0)
							}
						} else {
							if shaded {
								ch = sdfRamp(clampF(shade*0.6, 0.2, 1), dense)
							} else if dt < 20 {
								ch = sdfRamp(clampF(shade*0.6, 0.2, 0.7), false)
							}
							if fgMode {
								colr = themeColor(sdfBase(th.CeilRGB), clampF(shade*0.75, 0, 1))
							}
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
						ch = sdfRamp(clampF(shade, 0.22, 1), dense)
						if fgMode {
							colr = themeColor(sdfBase(th.WallRGB), shade)
						}
					}
				}
				for sy := 0; sy < ystep && y+sy < h-1; sy++ {
					rows[y+sy][col] = ch
					colorRows[y+sy][col] = colr
				}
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
		t += math.Max(d*0.95, 0.03)
	}
	return 0, 0, false
}

func sdfGlyph(th theme, mt int, shade, dt, ny float64, shaded, dense bool) rune {
	if shaded {
		return sdfRamp(clampF(shade, 0.22, 1), dense)
	}
	// Clean mode: depth-banded ASCII with structural cues on nearby surfaces.
	if dt < 8.0 {
		switch mt {
		case sdfMatEdge:
			if math.Abs(ny) > 0.6 {
				return th.Wall[1]
			}
			return th.Wall[0]
		case sdfMatAccent:
			if dt < 4.0 {
				return th.Wall[4]
			}
		}
	}
	return sdfRamp(clampF(shade, 0.24, 1), false)
}

func floorGlyphFromRamp(th theme, k float64, fallback rune) rune {
	if len(th.Floor) == 0 {
		return fallback
	}
	return th.Floor[int(clampF(k, 0, 0.999)*float64(len(th.Floor)))]
}
