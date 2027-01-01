package main

import (
	"fmt"
	"math"
	"time"
)

// Endless mode ("true 3D" test bed for the future global engine).
// Scene model follows the proven level0 / sdf-cpp approach: a 2D signed
// distance field of walkable rooms/corridors + pillars, extruded vertically
// into solid walls between floor and ceiling. This avoids the overlapping
// periodic ribs/landmarks that produced shadow artifacts in the earlier cell
// SDF prototype. Presentation stays strictly inside the active ASCII theme.

const (
	sdfBodyRadius = 0.3
	sdfEyeHeight  = 1.62
	sdfMoveStep   = 0.36
	sdfGlideMove  = 3.2
	sdfTurnStep   = 0.15
	sdfGlideTurn  = 2.2
	sdfLookStep   = 0.07
	sdfGlideLook  = 1.1
	sdfGlideWindow = 250 * time.Millisecond
	sdfWallWidth  = 0.14
	sdfMaxMarch   = 56
	sdfMaxDist    = 48.0
	sdfEps        = 0.02
	sdfLevelSalt  = 0x4f1bbcdcbfa54001
	sdfPI         = math.Pi
)

const (
	sdfMatFloor = iota + 1
	sdfMatCeiling
	sdfMatWall
)

var sdfVisualNames = []string{"ASCII Clean", "ASCII Shaded", "ASCII Dense"}

type sdfRect struct {
	x, z, w, h float64
}

type sdfLight struct {
	x, z, r float64
}

type sdfAccel struct {
	ok            bool
	minX, minZ    float64
	step          float64
	w, h          int
	vals          []float32
}

type sdfSector struct {
	seed           int64
	ceil           float64
	areas          []sdfRect
	pillars        []sdfRect
	lights         []sdfLight
	accel          sdfAccel
	spawnX, spawnZ float64
	spawnYaw       float64
	portalX, portalZ float64
}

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
	minimap   bool
	portalX   float64
	portalZ   float64
	sector    sdfSector
}

var sdfWorld sdfWorldState

var sdfLightRunes = []rune{'o', 'O', '0', '8', '&', '?'}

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
	setStatus(fmt.Sprintf("Endless 3D: sector %d, %s / theme %s", sdfWorld.level+1, sdfVisualName(visual), activeTheme().ID))
}

func resetSDFLevel() {
	sdfWorld.levelSeed = sdfWorld.seed ^ (int64(sdfWorld.level)+1)*sdfLevelSalt
	sdfWorld.sector = sdfGenerateSector(sdfWorld.levelSeed)
	sdfWorld.x, sdfWorld.z = sdfWorld.sector.spawnX, sdfWorld.sector.spawnZ
	sdfWorld.yaw, sdfWorld.pitch, sdfWorld.phase, sdfWorld.walkAmp = sdfWorld.sector.spawnYaw, 0, 0, 0
	sdfWorld.portalSet()
	heldMu.Lock()
	for k := range pressCount {
		seenPress[k] = pressCount[k]
	}
	heldMu.Unlock()
}

func (w *sdfWorldState) portalSet() {
	s := &w.sector
	// Pick the farthest room center from spawn as the sector portal.
	best := -1.0
	px, pz := s.areas[0].x, s.areas[0].z
	for _, a := range s.areas {
		if a.w < 1.5 {
			continue
		}
		d := math.Hypot(a.x-s.spawnX, a.z-s.spawnZ)
		if d > best {
			best, px, pz = d, a.x, a.z
		}
	}
	w.portalX, w.portalZ = px, pz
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

// ---- deterministic sector generator ----

type sdfRng struct{ s uint64 }

func (r *sdfRng) next() uint64 {
	x := r.s
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.s = x
	return x
}
func (r *sdfRng) f() float64 { return float64(r.next()&0xffffff) / float64(1<<24) }
func (r *sdfRng) i(n int) int {
	if n <= 0 {
		return 0
	}
	return int(r.next() % uint64(n))
}

func sdfBox2D(x, z float64, r sdfRect) float64 {
	return math.Max(math.Abs(x-r.x)-r.w, math.Abs(z-r.z)-r.h)
}

func sdfGenerateSector(seed int64) sdfSector {
	rng := &sdfRng{s: uint64(seed) ^ 0x9E3779B97F4A7C15}
	s := sdfSector{seed: seed, ceil: 3.15 + rng.f()*0.5}
	lightKeys := map[[2]int]bool{}
	nodes := []sdfRect{}

	addArea := func(r sdfRect) {
		if r.w <= 0 || r.h <= 0 || len(s.areas)+len(s.pillars) >= 96 {
			return
		}
		s.areas = append(s.areas, r)
	}
	addPillar := func(r sdfRect) {
		if r.w <= 0 || r.h <= 0 {
			return
		}
		s.pillars = append(s.pillars, r)
	}
	addLight := func(x, z, rad float64) {
		key := [2]int{int(math.Round(x * 2)), int(math.Round(z * 2))}
		if lightKeys[key] || len(s.lights) >= 72 {
			return
		}
		lightKeys[key] = true
		s.lights = append(s.lights, sdfLight{x, z, rad})
	}
	addCorridor := func(x1, z1, x2, z2 float64) {
		if math.Abs(x2-x1) > 0.15 {
			addArea(sdfRect{(x1 + x2) / 2, z1, math.Abs(x2-x1)/2 + 0.75, 0.75})
			addLight((x1+x2)/2, z1, 0.55)
		}
		if math.Abs(z2-z1) > 0.15 {
			addArea(sdfRect{x2, (z1 + z2) / 2, 0.75, math.Abs(z2-z1)/2 + 0.75})
			addLight(x2, (z1+z2)/2, 0.55)
		}
	}
	addRoom := func(x, z, rw, rh float64) {
		addArea(sdfRect{x, z, rw, rh})
		addLight(x, z, 0.65)
		nodes = append(nodes, sdfRect{x: x, z: z})
	}
	baseNode := func() sdfRect {
		if len(nodes) == 0 {
			return sdfRect{x: 0, z: 0}
		}
		return nodes[rng.i(len(nodes))]
	}

	addRoom(0, 0, 3.6, 3.6)
	// Organic walkers
	dirs := [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	for i := 0; i < 4; i++ {
		cur := baseNode()
		if i > 0 {
			cur = baseNode()
		}
		x, z := cur.x, cur.z
		dir := rng.i(4)
		runX, runZ := x, z
		for step := 0; step < 26; step++ {
			if rng.f() < 0.28 {
				dir = rng.i(4)
				addCorridor(runX, runZ, x, z)
				runX, runZ = x, z
			}
			x += float64(dirs[dir][0]) * 1.35
			z += float64(dirs[dir][1]) * 1.35
			if math.Abs(x) > 90 || math.Abs(z) > 90 {
				break
			}
		}
		addCorridor(runX, runZ, x, z)
		addRoom(x, z, 1.6+rng.f()*1.4, 1.6+rng.f()*1.4)
	}
	// Rooms
	for i := 0; i < 6; i++ {
		base := baseNode()
		a := rng.f() * 2 * sdfPI
		d := 9 + rng.f()*24
		x, z := base.x+math.Cos(a)*d, base.z+math.Sin(a)*d
		rw, rh := 2.2+rng.f()*3.2, 2.2+rng.f()*3.2
		addCorridor(base.x, base.z, x, z)
		addRoom(x, z, rw, rh)
	}
	// Pillar halls
	for i := 0; i < 2; i++ {
		base := baseNode()
		a := rng.f() * 2 * sdfPI
		d := 12 + rng.f()*22
		x, z := base.x+math.Cos(a)*d, base.z+math.Sin(a)*d
		rw, rh := 4.5+rng.f()*3.5, 4.5+rng.f()*3.5
		addCorridor(base.x, base.z, x, z)
		addRoom(x, z, rw, rh)
		spacing := 2.6 + rng.f()*1.6
		for zz := z - rh + spacing; zz < z+rh-0.5; zz += spacing {
			for xx := x - rw + spacing; xx < x+rw-0.5; xx += spacing {
				if math.Hypot(xx-x, zz-z) < 1.2 || math.Hypot(xx, zz) < 4.5 {
					continue
				}
				side := 0.24 + rng.f()*0.12
				addPillar(sdfRect{xx, zz, side, side})
			}
		}
	}
	// Branches
	for i := 0; i < 5; i++ {
		base := baseNode()
		a := rng.f() * 2 * sdfPI
		d := 5 + rng.f()*9
		x, z := base.x+math.Cos(a)*d, base.z+math.Sin(a)*d
		addCorridor(base.x, base.z, x, z)
		addRoom(x, z, 1.7+rng.f()*1.5, 1.7+rng.f()*1.5)
	}

	s.buildAccel()
	s.spawnX, s.spawnZ = 0, 0
	best, yaw := -1.0, 0.0
	for i := 0; i < 96; i++ {
		a := 2 * sdfPI * float64(i) / 96.0
		dx, dz := math.Sin(a), math.Cos(a)
		reach := 0.0
		for t := 0.25; t <= 24; t += 0.25 {
			if s.walkDist(dx*t, dz*t) > -sdfBodyRadius-0.02 {
				break
			}
			reach = t
		}
		if reach > best {
			best, yaw = reach, a
		}
	}
	s.spawnYaw = yaw
	return s
}

func (s *sdfSector) walkDistExact(x, z float64) float64 {
	best := 1e9
	for _, a := range s.areas {
		if d := sdfBox2D(x, z, a); d < best {
			best = d
		}
	}
	return best
}

func (s *sdfSector) buildAccel() {
	if len(s.areas) == 0 {
		return
	}
	minX, minZ, maxX, maxZ := 1e9, 1e9, -1e9, -1e9
	for _, a := range s.areas {
		minX = math.Min(minX, a.x-a.w)
		minZ = math.Min(minZ, a.z-a.h)
		maxX = math.Max(maxX, a.x+a.w)
		maxZ = math.Max(maxZ, a.z+a.h)
	}
	minX -= 6
	minZ -= 6
	maxX += 6
	maxZ += 6
	step := 0.25
	gw := int(math.Ceil((maxX-minX)/step)) + 1
	gh := int(math.Ceil((maxZ-minZ)/step)) + 1
	for int64(gw)*int64(gh) > 1500000 {
		step *= 1.5
		gw = int(math.Ceil((maxX-minX)/step)) + 1
		gh = int(math.Ceil((maxZ-minZ)/step)) + 1
	}
	vals := make([]float32, gw*gh)
	for iz := 0; iz < gh; iz++ {
		z := minZ + float64(iz)*step
		for ix := 0; ix < gw; ix++ {
			vals[iz*gw+ix] = float32(s.walkDistExact(minX+float64(ix)*step, z))
		}
	}
	s.accel = sdfAccel{ok: true, minX: minX, minZ: minZ, step: step, w: gw, h: gh, vals: vals}
}

func (s *sdfSector) walkDist(x, z float64) float64 {
	a := s.accel
	if !a.ok {
		return s.walkDistExact(x, z)
	}
	fx := (x - a.minX) / a.step
	fz := (z - a.minZ) / a.step
	if fx < 0 || fz < 0 || fx >= float64(a.w-1) || fz >= float64(a.h-1) {
		return s.walkDistExact(x, z)
	}
	ix, iz := int(fx), int(fz)
	tx, tz := fx-float64(ix), fz-float64(iz)
	i0 := iz*a.w + ix
	i1 := i0 + a.w
	v00, v10 := float64(a.vals[i0]), float64(a.vals[i0+1])
	v01, v11 := float64(a.vals[i1]), float64(a.vals[i1+1])
	return (v00*(1-tx)+v10*tx)*(1-tz) + (v01*(1-tx)+v11*tx)*tz
}

func (s *sdfSector) pillarDist(x, z float64) float64 {
	best := 1e9
	for _, p := range s.pillars {
		if d := sdfBox2D(x, z, p); d < best {
			best = d
		}
	}
	return best
}

func (s *sdfSector) lightAt(x, z float64) rune {
	for _, l := range s.lights {
		dx, dz := x-l.x, z-l.z
		if dx*dx+dz*dz > l.r*l.r {
			continue
		}
		h := uint64(s.seed) ^ 0x9E3779B97F4A7C15
		h ^= uint64(int64(math.Floor(x*7))) * 0xC2B2AE3D27D4EB4F
		h ^= uint64(int64(math.Floor(z*7))) * 0xD6E8FEB86659FD93
		h ^= h >> 30
		h *= 0xBF58476D1CE4E5B9
		return sdfLightRunes[(h>>27)%uint64(len(sdfLightRunes))]
	}
	return 0
}

// lampBoost adds localized illumination around each ceiling light so walls
// show明暗层次 rather than a flat uniform gray.
func (s *sdfSector) lampBoost(x, z float64) float64 {
	boost := 0.0
	for _, l := range s.lights {
		dx, dz := x-l.x, z-l.z
		d2 := dx*dx + dz*dz
		if d2 < 16 {
			if b := 1.0 / (1.0 + d2*0.35); b > boost {
				boost = b
			}
		}
	}
	return boost
}

// ---- SDF scene / raymarch ----

func sdfSceneDist(px, py, pz, wallWidth float64) (float64, int) {
	s := &sdfWorld.sector
	walk := s.walkDist(px, pz)
	best, mat := 1e9, sdfMatFloor
	if walk <= 0 {
		best, mat = py, sdfMatFloor
		if d := s.ceil - py; d < best {
			best, mat = d, sdfMatCeiling
		}
	}
	wall := math.Abs(walk) - wallWidth*0.5
	if pd := s.pillarDist(px, pz); pd < wall {
		wall = pd
	}
	wall = math.Max(wall, math.Max(-py, py-s.ceil))
	if wall < best {
		best, mat = wall, sdfMatWall
	}
	return best, mat
}

func sdfMarch(ox, oy, oz, dx, dy, dz float64) (float64, int, bool) {
	t := 0.02
	for i := 0; i < sdfMaxMarch; i++ {
		d, m := sdfSceneDist(ox+dx*t, oy+dy*t, oz+dz*t, sdfWallWidth)
		if d < sdfEps {
			return t, m, true
		}
		t += math.Max(d*0.6, 0.012)
		if t > sdfMaxDist {
			break
		}
	}
	return 0, 0, false
}

// Tetrahedral 4-tap normal; floor/ceiling use exact plane normals at render time.
func sdfNormal(x, y, z float64) (float64, float64, float64) {
	e := 0.025
	d1, _ := sdfSceneDist(x+e, y-e, z-e, sdfWallWidth)
	d2, _ := sdfSceneDist(x-e, y-e, z+e, sdfWallWidth)
	d3, _ := sdfSceneDist(x-e, y+e, z-e, sdfWallWidth)
	d4, _ := sdfSceneDist(x+e, y+e, z+e, sdfWallWidth)
	nx := d1 - d2 - d3 + d4
	ny := -d1 - d2 + d3 + d4
	nz := -d1 + d2 - d3 + d4
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-6 {
		return 0, 1, 0
	}
	return nx / l, ny / l, nz / l
}

func sdfCanStand(x, z float64) bool {
	s := &sdfWorld.sector
	if s.walkDist(x, z) > -sdfBodyRadius {
		return false
	}
	return s.pillarDist(x, z) >= sdfBodyRadius
}

// sdfKeyPress registers a movement/turn/look key press from either numpad or
// mapped arrow/WASD keys, so the endless mode shares the same glide model.
func sdfKeyPress(r rune) {
	heldMu.Lock()
	pressCount[r]++
	glideStart[r] = time.Now()
	heldMu.Unlock()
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
	fwd := func(r1, r2 rune, sx, sz, vel float64) {
		move(r1, sx, sz, vel)
		if r2 != 0 {
			move(r2, sx, sz, vel)
		}
	}
	dirX, dirZ := math.Sin(sdfWorld.yaw), math.Cos(sdfWorld.yaw)
	sideX, sideZ := math.Cos(sdfWorld.yaw), -math.Sin(sdfWorld.yaw)
	fwd('2', 'w', dirX, dirZ, sdfGlideMove)
	fwd('8', 's', -dirX, -dirZ, sdfGlideMove)
	fwd('6', 'd', sideX, sideZ, sdfGlideMove)
	fwd('4', 'a', -sideX, -sideZ, sdfGlideMove)
	turnKey('1', -1)
	turnKey('3', +1)
	lookKey('7', +1)
	lookKey('9', -1)
	heldMu.Unlock()

	sdfWorld.yaw += turn
	sdfWorld.pitch = clampF(sdfWorld.pitch+look, -0.8, 0.8)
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

func sdfInteractKey5() {
	if sdfWorld.active {
		if math.Hypot(sdfWorld.x-sdfWorld.portalX, sdfWorld.z-sdfWorld.portalZ) < 2.5 {
			advanceSDFLevel()
			return
		}
		setStatus("Move near the portal ring to enter the next sector (V: view, /: commands)")
		return
	}
	interactKey5()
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
	th := activeTheme()
	text := fmt.Sprintf(" SDF SECTOR %d (%.1f,%.1f) %s THEME:%s  2468/WASD/ARROWS 1/3 7/9 5portal V / ESC ",
		sdfWorld.level+1, sdfWorld.x, sdfWorld.z, sdfVisualName(sdfWorld.visual), th.ID)
	for i, r := range []rune(text) {
		if i >= w {
			break
		}
		rows[h-1][i] = r
	}
}

func sdfMiniMap(w, h int) {
	if !sdfWorld.minimap {
		return
	}
	const mw, mh = 25, 11
	x0, y0 := 1, 1
	s := &sdfWorld.sector
	scale := 2.2
	for my := 0; my < mh; my++ {
		for mx := 0; mx < mw; mx++ {
			wx := sdfWorld.x + float64(mx-mw/2)*scale
			wz := sdfWorld.z + float64(my-mh/2)*scale
			ch := ' '
			if s.walkDist(wx, wz) <= 0 {
				ch = '.'
				if s.pillarDist(wx, wz) < 0.3 {
					ch = '#'
				}
			}
			if math.Hypot(wx-sdfWorld.portalX, wz-sdfWorld.portalZ) < 1.2 {
				ch = 'P'
			}
			if mx == mw/2 && my == mh/2 {
				ch = '@'
			}
			if x0+mx < w && y0+my < h-1 {
				rows[y0+my][x0+mx] = ch
				colorRows[y0+my][x0+mx] = 0
			}
		}
	}
}

func renderInfiniteSDF(w, h int) {
	th := activeTheme()
	fgMode := th.FGMode && !th.Mono
	stepX, stepY := 1, 1
	if w*h > 1500 {
		stepX, stepY = 2, 2
	}
	if w*h > 6000 {
		stepX, stepY = 3, 3
	}
	s := &sdfWorld.sector
	bob := math.Sin(sdfWorld.phase) * 0.035 * sdfWorld.walkAmp
	cp := math.Cos(sdfWorld.pitch)
	forwardX, forwardY, forwardZ := math.Sin(sdfWorld.yaw)*cp, math.Sin(sdfWorld.pitch), math.Cos(sdfWorld.yaw)*cp
	fl := math.Sqrt(forwardX*forwardX + forwardY*forwardY + forwardZ*forwardZ)
	forwardX, forwardY, forwardZ = forwardX/fl, forwardY/fl, forwardZ/fl
	rightX, rightZ := math.Cos(sdfWorld.yaw), -math.Sin(sdfWorld.yaw)
	upX := forwardY*rightZ
	upY := forwardZ*rightX - forwardX*rightZ
	upZ := -forwardY*rightX
	ul := math.Sqrt(upX*upX + upY*upY + upZ*upZ)
	upX, upY, upZ = upX/ul, upY/ul, upZ/ul

	fovScale := math.Max(0.5, settings.FOV)
	focalY := float64(h) * 0.75 / fovScale
	focalX := float64(w) / (1.32 * fovScale)
	lightDirX, lightDirY, lightDirZ := -0.45, 0.86, 0.28
	ll := math.Sqrt(lightDirX*lightDirX + lightDirY*lightDirY + lightDirZ*lightDirZ)
	lightDirX, lightDirY, lightDirZ = lightDirX/ll, lightDirY/ll, lightDirZ/ll
	dense := sdfWorld.visual == 2
	shaded := sdfWorld.visual >= 1

	for y := 0; y < h-1; y += stepY {
		sy := (float64(h)/2 - float64(y) - 0.5) / focalY
		for x := 0; x < w; x += stepX {
			sx := (float64(x) + 0.5 - float64(w)/2) / focalX
			rdx := forwardX + rightX*sx + upX*sy
			rdy := forwardY + upY*sy
			rdz := forwardZ + rightZ*sx + upZ*sy
			rl := math.Sqrt(rdx*rdx + rdy*rdy + rdz*rdz)
			rdx, rdy, rdz = rdx/rl, rdy/rl, rdz/rl

			ch := ' '
			var colr uint32
			t, mat, ok := sdfMarch(sdfWorld.x, sdfEyeHeight+bob, sdfWorld.z, rdx, rdy, rdz)
			if ok {
				px, py, pz := sdfWorld.x+rdx*t, sdfEyeHeight+bob+rdy*t, sdfWorld.z+rdz*t
				boost := s.lampBoost(px, pz)
				switch mat {
				case sdfMatCeiling:
					if lr := s.lightAt(px, pz); lr != 0 && t < 34 {
						if th.Ceiling != ' ' {
							ch = th.Ceiling
						} else {
							ch = lr
						}
						if fgMode {
							colr = themeColor(sdfBase(0xd9c98f), 1.0)
						}
					} else {
						k := clampF((0.55+0.25*boost)/(1+t*0.03), 0.22, 0.85)
						if shaded {
							ch = sdfRamp(k, dense)
						} else if t < 22 {
							ch = sdfRamp(k*0.5, false)
						}
						if fgMode {
							colr = themeColor(sdfBase(0x4b4a43), k)
						}
					}
				case sdfMatFloor:
					k := clampF((0.45+0.40*boost)/(1+t*0.025), 0.22, 1.0)
					if shaded {
						ch = floorGlyphFromRamp(th, k, sdfRamp(k, dense))
					} else if len(th.Floor) > 0 {
						ch = th.Floor[int(clampF(k, 0, 0.999)*float64(len(th.Floor)))]
					} else {
						ch = '.'
					}
					if fgMode {
						colr = themeColor(sdfBase(0x7d735f), k)
					}
				case sdfMatWall:
					nx, ny, nz := sdfNormal(px, py, pz)
					diff := math.Max(0, nx*lightDirX+ny*lightDirY+nz*lightDirZ)
					face := 1
					if math.Abs(nz) > math.Abs(nx) {
						face = 2
					}
					level := (0.55+0.45*diff)/(1+t*0.025) * (1 + 0.45*boost)
					if face == 2 {
						level *= 0.78
					}
					level = clampF(level, 0.24, 1.0)
					if shaded || dense {
						ch = sdfRamp(level, dense)
					} else if face == 1 {
						ch = th.Wall[0]
					} else {
						ch = th.Wall[1]
					}
					if fgMode {
						colr = themeColor(sdfBase(0xb8ad8c), level)
					}
				}
			}
			for dy := 0; dy < stepY && y+dy < h-1; dy++ {
				for dx := 0; dx < stepX && x+dx < w; dx++ {
					rows[y+dy][x+dx] = ch
					colorRows[y+dy][x+dx] = colr
				}
			}
		}
	}
	sdfHUD(w, h)
	sdfMiniMap(w, h)
}

func floorGlyphFromRamp(th theme, k float64, fallback rune) rune {
	if len(th.Floor) == 0 {
		return fallback
	}
	return th.Floor[int(clampF(k, 0, 0.999)*float64(len(th.Floor)))]
}
