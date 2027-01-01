package main

import (
	"math"
	"math/rand"

	"github.com/httpspycharmhelpers/term-maze-raycast/level0gen"
)

// Wonder structures break the rectangular-room feel: circular halls, colonnades,
// spirals, stepped pyramids, caverns, vaults and shrines. Mods can add their own
// patterns through res/structures.txt or the WASM structure() host call.

type wonderStamp struct {
	name string
	draw func(grid []byte, w, h, cx, cy, rad int, rng *rand.Rand)
}

func wonderStampOpen(grid []byte, w, h, x, y int) {
	if x > 0 && y > 0 && x < w-1 && y < h-1 {
		grid[y*w+x] = ' '
	}
}

func wonderStampWall(grid []byte, w, h, x, y int) {
	if x > 0 && y > 0 && x < w-1 && y < h-1 {
		grid[y*w+x] = '#'
	}
}

func wonderStampCell(grid []byte, w, h, x, y int, c byte) {
	if x > 0 && y > 0 && x < w-1 && y < h-1 {
		grid[y*w+x] = c
	}
}

func wonderDisc(grid []byte, w, h, cx, cy, rad int, c byte) {
	for dy := -rad; dy <= rad; dy++ {
		for dx := -rad; dx <= rad; dx++ {
			if dx*dx+dy*dy <= rad*rad {
				wonderStampCell(grid, w, h, cx+dx, cy+dy, c)
			}
		}
	}
}

func wonderRing(grid []byte, w, h, cx, cy, rad int, rng *rand.Rand) {
	wonderDisc(grid, w, h, cx, cy, rad+1, '#')
	wonderDisc(grid, w, h, cx, cy, rad-1, ' ')
	// Central pillar with four symmetric gateways.
	wonderStampWall(grid, w, h, cx, cy)
	for _, d := range [][2]int{{rad, 0}, {-rad, 0}, {0, rad}, {0, -rad}} {
		for t := 0; t <= 2; t++ {
			wonderStampOpen(grid, w, h, cx+d[0]*t/rad, cy+d[1]*t/rad)
		}
		wonderStampOpen(grid, w, h, cx+d[0], cy+d[1])
	}
	// Egg carvings on the ring wall (ruins).
	if rad >= 4 && rng.Intn(2) == 0 {
		for a := 0; a < 8; a++ {
			ang := float64(a) * math.Pi / 4
			x := cx + int(math.Round(float64(rad)*math.Cos(ang)))
			y := cy + int(math.Round(float64(rad)*math.Sin(ang)))
			if x > 0 && y > 0 && x < w-1 && y < h-1 && grid[y*w+x] == '#' {
				// marked later via egg wall pool
				grid[y*w+x] = '#'
			}
		}
	}
}

func wonderColonnade(grid []byte, w, h, cx, cy, rad int, rng *rand.Rand) {
	wonderDisc(grid, w, h, cx, cy, rad+1, '#')
	wonderDisc(grid, w, h, cx, cy, rad, ' ')
	step := 2 + rng.Intn(2)
	for dy := -rad + 2; dy <= rad-2; dy += step {
		for dx := -rad + 2; dx <= rad-2; dx += step {
			if dx*dx+dy*dy < (rad-2)*(rad-2) {
				wonderStampWall(grid, w, h, cx+dx, cy+dy)
			}
		}
	}
	for _, d := range [][2]int{{rad, 0}, {-rad, 0}, {0, rad}, {0, -rad}} {
		wonderStampOpen(grid, w, h, cx+d[0], cy+d[1])
	}
}

func wonderSpiral(grid []byte, w, h, cx, cy, rad int, rng *rand.Rand) {
	wonderDisc(grid, w, h, cx, cy, rad+1, '#')
	wonderDisc(grid, w, h, cx, cy, rad, ' ')
	// A spiral wall path from the rim toward the middle plus a stair at the core.
	for t := 0.0; t < 28; t += 0.12 {
		a := t + float64(rng.Intn(3))*0.01
		r := float64(rad-1) * (1 - t/28)
		x := cx + int(math.Round(r*math.Cos(a)))
		y := cy + int(math.Round(r*math.Sin(a)))
		if r > 1.5 {
			wonderStampWall(grid, w, h, x, y)
		}
	}
	wonderStampCell(grid, w, h, cx, cy, 'S')
	wonderStampOpen(grid, w, h, cx+rad, cy)
	wonderStampOpen(grid, w, h, cx-rad, cy)
}

func wonderPyramid(grid []byte, w, h, cx, cy, rad int, rng *rand.Rand) {
	wonderDisc(grid, w, h, cx, cy, rad+1, '#')
	wonderDisc(grid, w, h, cx, cy, rad, ' ')
	// Concentric stepped walls with gaps rotating by 90 degrees per tier.
	for tier := rad - 2; tier >= 2; tier -= 2 {
		for d := -tier; d <= tier; d++ {
			gap := (rad - tier) % (tier*2 + 1)
			if d == gap-tier || d == gap-tier+1 {
				continue
			}
			wonderStampWall(grid, w, h, cx+d, cy-tier)
			wonderStampWall(grid, w, h, cx+d, cy+tier)
			wonderStampWall(grid, w, h, cx-tier, cy+d)
			wonderStampWall(grid, w, h, cx+tier, cy+d)
		}
	}
	wonderStampCell(grid, w, h, cx, cy, 'C')
	for _, d := range [][2]int{{rad, 0}, {-rad, 0}, {0, rad}, {0, -rad}} {
		wonderStampOpen(grid, w, h, cx+d[0], cy+d[1])
	}
}

func wonderCavern(grid []byte, w, h, cx, cy, rad int, rng *rand.Rand) {
	wonderDisc(grid, w, h, cx, cy, rad+2, '#')
	for dy := -rad - 1; dy <= rad+1; dy++ {
		for dx := -rad - 1; dx <= rad+1; dx++ {
			ang := math.Atan2(float64(dy), float64(dx))
			edge := float64(rad) * (0.78 + 0.18*math.Sin(ang*3+float64(rad)) + 0.12*math.Cos(ang*5))
			d := math.Hypot(float64(dx), float64(dy))
			if d <= edge || rng.Float64() < 0.02 {
				wonderStampOpen(grid, w, h, cx+dx, cy+dy)
			} else if d <= edge+1.5 {
				wonderStampWall(grid, w, h, cx+dx, cy+dy)
			}
		}
	}
	// Stalactite columns.
	for i := 0; i < rad/2; i++ {
		x := cx + rng.Intn(2*rad-2) - rad + 1
		y := cy + rng.Intn(2*rad-2) - rad + 1
		if grid[y*w+x] == ' ' && math.Hypot(float64(x-cx), float64(y-cy)) > 2 {
			wonderStampWall(grid, w, h, x, y)
		}
	}
}

func wonderVault(grid []byte, w, h, cx, cy, rad int, rng *rand.Rand) {
	wonderDisc(grid, w, h, cx, cy, rad+1, '#')
	wonderDisc(grid, w, h, cx, cy, rad, ' ')
	// Inner chamber behind a guarded doorway.
	inner := rad - 2
	if inner < 2 {
		return
	}
	for d := -inner; d <= inner; d++ {
		wonderStampWall(grid, w, h, cx+d, cy-inner)
		wonderStampWall(grid, w, h, cx+d, cy+inner)
		wonderStampWall(grid, w, h, cx-inner, cy+d)
		wonderStampWall(grid, w, h, cx+inner, cy+d)
	}
	wonderStampOpen(grid, w, h, cx-inner, cy)
	for _, d := range [][2]int{{rad, 0}, {-rad, 0}, {0, rad}, {0, -rad}} {
		wonderStampOpen(grid, w, h, cx+d[0], cy+d[1])
	}
	wonderStampCell(grid, w, h, cx, cy, 'S')
	_ = rng
}

func wonderShrine(grid []byte, w, h, cx, cy, rad int, rng *rand.Rand) {
	wonderDisc(grid, w, h, cx, cy, rad+1, '#')
	wonderDisc(grid, w, h, cx, cy, rad, ' ')
	// Four rune pillars around a central core / stair.
	for _, d := range [][2]int{{-2, -2}, {2, -2}, {-2, 2}, {2, 2}} {
		wonderStampWall(grid, w, h, cx+d[0], cy+d[1])
	}
	if rng.Intn(2) == 0 {
		wonderStampCell(grid, w, h, cx, cy, 'C')
	} else {
		wonderStampCell(grid, w, h, cx, cy, 's')
	}
	for _, d := range [][2]int{{rad, 0}, {-rad, 0}, {0, rad}, {0, -rad}} {
		wonderStampOpen(grid, w, h, cx+d[0], cy+d[1])
	}
}

func wonderGate(grid []byte, w, h, cx, cy, rad int, rng *rand.Rand) {
	wonderDisc(grid, w, h, cx, cy, rad+1, '#')
	wonderDisc(grid, w, h, cx, cy, rad, ' ')
	// Twin arch pillars and a bridge aisle.
	for dy := -rad + 1; dy <= rad-1; dy++ {
		if dy == 0 {
			continue
		}
		wonderStampWall(grid, w, h, cx-2, cy+dy)
		wonderStampWall(grid, w, h, cx+2, cy+dy)
	}
	wonderStampWall(grid, w, h, cx-2, cy-rad+1)
	wonderStampWall(grid, w, h, cx+2, cy-rad+1)
	wonderStampOpen(grid, w, h, cx-rad, cy)
	wonderStampOpen(grid, w, h, cx+rad, cy)
	_ = rng
}

func wonderStamps() []wonderStamp {
	return []wonderStamp{
		{"ring", wonderRing},
		{"colonnade", wonderColonnade},
		{"spiral", wonderSpiral},
		{"pyramid", wonderPyramid},
		{"cavern", wonderCavern},
		{"vault", wonderVault},
		{"shrine", wonderShrine},
		{"gate", wonderGate},
	}
}

// stampModStructure applies a mod-declared ASCII pattern centered on (cx,cy).
// Pattern characters: '#' wall, '.'/' ' floor, 'S'/'s' stairs, 'C' core, 'E' egg wall.
func stampModStructure(grid []byte, w, h int, eggMarks *[][2]int, tpl modStructureTemplate, cx, cy int, rng *rand.Rand) bool {
	ph := len(tpl.Pattern)
	if ph == 0 {
		return false
	}
	pw := len([]rune(tpl.Pattern[0]))
	if pw < 3 || ph < 3 {
		return false
	}
	x0, y0 := cx-pw/2, cy-ph/2
	if x0 < 2 || y0 < 2 || x0+pw >= w-2 || y0+ph >= h-2 {
		return false
	}
	// Clear a margin and stamp entrances on all four sides.
	for dy := -1; dy <= ph; dy++ {
		for dx := -1; dx <= pw; dx++ {
			wonderStampOpen(grid, w, h, x0+dx, y0+dy)
		}
	}
	for y, line := range tpl.Pattern {
		r := []rune(line)
		for x := 0; x < len(r) && x < pw; x++ {
			switch r[x] {
			case '#':
				wonderStampWall(grid, w, h, x0+x, y0+y)
			case 'E':
				wonderStampWall(grid, w, h, x0+x, y0+y)
				if eggMarks != nil {
					*eggMarks = append(*eggMarks, [2]int{x0 + x, y0 + y})
				}
			case 'S', 's', 'C':
				wonderStampCell(grid, w, h, x0+x, y0+y, byte(r[x]))
			default:
				wonderStampOpen(grid, w, h, x0+x, y0+y)
			}
		}
	}
	for dx := 0; dx < pw; dx++ {
		if dx == pw/2 {
			wonderStampOpen(grid, w, h, x0+dx, y0-1)
			wonderStampOpen(grid, w, h, x0+dx, y0+ph)
		}
	}
	for dy := 0; dy < ph; dy++ {
		if dy == ph/2 {
			wonderStampOpen(grid, w, h, x0-1, y0+dy)
			wonderStampOpen(grid, w, h, x0+pw, y0+dy)
		}
	}
	return true
}

func (m *Map) regenWondersSeedWithProgress(size int, seed int64, cb func(GenProgress)) {
	w, h := size, size
	if w < 21 {
		w = 21
	}
	if h < 21 {
		h = 21
	}
	if w%2 == 0 {
		w++
	}
	if h%2 == 0 {
		h++
	}
	reportGen(cb, "Organic base", 10)
	cfg := level0gen.DefaultGenConfig(seed)
	cfg.Width, cfg.Height = w, h
	cfg.Rooms, cfg.RoomMin, cfg.RoomMax = 8, 5, 16
	cfg.PillarRooms, cfg.PillarMin, cfg.PillarMax, cfg.PillarSpace = 6, 8, 20, 3
	cfg.PolyRooms, cfg.PolyMin, cfg.PolyMax = 8, 4, 12
	cfg.Walkers, cfg.WalkerSteps, cfg.WalkerRadius = 16, 900, 2
	base := level0gen.GenerateWorld(cfg)
	grid := make([]byte, w*h)
	for i, c := range base.Grid {
		if c == level0gen.CellFloor {
			grid[i] = ' '
		} else {
			grid[i] = '#'
		}
	}
	// Always keep an outer border of solid wall.
	for x := 0; x < w; x++ {
		grid[x], grid[(h-1)*w+x] = '#', '#'
	}
	for y := 0; y < h; y++ {
		grid[y*w], grid[y*w+w-1] = '#', '#'
	}
	rng := rand.New(rand.NewSource(seed ^ 0x574f4e44))
	setOpen := wonderStampOpen
	stampToFloor := func(cx, cy, rad int) {
		for dy := -rad - 1; dy <= rad+1; dy++ {
			for dx := -rad - 1; dx <= rad+1; dx++ {
				setOpen(grid, w, h, cx+dx, cy+dy)
			}
		}
	}
	connect := func(cx, cy, rad int) {
		for dir := 0; dir < 4; dir++ {
			var dx, dy int
			switch dir {
			case 0:
				dx, dy = 1, 0
			case 1:
				dx, dy = -1, 0
			case 2:
				dx, dy = 0, 1
			default:
				dx, dy = 0, -1
			}
			for step := rad + 1; step < w && step < h; step++ {
				x, y := cx+dx*step, cy+dy*step
				if x <= 0 || y <= 0 || x >= w-1 || y >= h-1 {
					break
				}
				setOpen(grid, w, h, x, y)
				if grid[y*w+x] == ' ' && step > rad+2 {
					// Likely reached existing floor; stop early to avoid cutting everything.
					nearby := 0
					for oy := -1; oy <= 1; oy++ {
						for ox := -1; ox <= 1; ox++ {
							if grid[(y+oy)*w+x+ox] == ' ' {
								nearby++
							}
						}
					}
					if nearby >= 6 {
						break
					}
				}
			}
		}
	}

	reportGen(cb, "Wonder structures", 45)
	stamps := wonderStamps()
	count := w * h / 900
	if count < 4 {
		count = 4
	}
	if count > 14 {
		count = 14
	}
	placed := 0
	for attempt := 0; attempt < count*25 && placed < count; attempt++ {
		rad := 4 + rng.Intn(5)
		if w < 35 || h < 35 {
			rad = 3 + rng.Intn(3)
		}
		cx := rad + 2 + rng.Intn(w-2*rad-4)
		cy := rad + 2 + rng.Intn(h-2*rad-4)
		stampToFloor(cx, cy, rad)
		st := stamps[rng.Intn(len(stamps))]
		st.draw(grid, w, h, cx, cy, rad, rng)
		connect(cx, cy, rad)
		placed++
	}
	reportGen(cb, "Mod structures", 65)
	var eggMarks [][2]int
	for _, tpl := range modStructures {
		if tpl.Pattern == nil {
			continue
		}
		cx := 5 + rng.Intn(w-10)
		cy := 5 + rng.Intn(h-10)
		if stampModStructure(grid, w, h, &eggMarks, tpl, cx, cy, rng) {
			connect(cx, cy, 3)
		}
	}
	reportGen(cb, "Facilities", 78)
	// Gameplay facilities: guarded doors on vault entrances, extra stairs.
	doorCount := 0
	for y := 2; y < h-2 && doorCount < 6; y++ {
		for x := 2; x < w-2 && doorCount < 6; x++ {
			if grid[y*w+x] != ' ' || rng.Float64() > 0.004 {
				continue
			}
			walls := 0
			if grid[y*w+x-1] == '#' {
				walls++
			}
			if grid[y*w+x+1] == '#' {
				walls++
			}
			if walls == 2 && grid[(y-1)*w+x] == ' ' && grid[(y+1)*w+x] == ' ' {
				m.doors = append(m.doors, Door{X: x, Y: y})
				doorCount++
			}
		}
	}
	sx, sy := base.FindSpawn()
	if sx < 1 || sy < 1 || sx >= w-1 || sy >= h-1 || grid[sy*w+sx] != ' ' {
		sx, sy = 1, 1
		setOpen(grid, w, h, sx, sy)
	}
	m.width, m.height, m.seed, m.grid = w, h, seed, grid
	m.startX, m.startY = sx, sy
	reportGen(cb, "Egg walls", 90)
	m.fillEggs(rng)
	for _, p := range eggMarks {
		idx := p[1]*w + p[0]
		if idx >= 0 && idx < len(m.egg) {
			m.egg[idx] = 1 + rng.Intn(eggPoolSize)
		}
	}
	m.explored = make([]byte, len(grid))
	m.eggClaimed = make([]byte, len(grid))
	m.placeStair(rng)
	m.generator = genWonders
	reportGen(cb, "Ready", 100)
}

func wonderName(g mapGenerator) string {
	if g == genWonders {
		return "wonders"
	}
	return generatorName(g)
}
