package level0gen

import (
	"math"
	"math/rand"
)

const (
	CellWall  uint8 = 0
	CellFloor uint8 = 1

	KindNone     uint8 = 0
	KindCorridor uint8 = 1
	KindRoom     uint8 = 2
	KindPoly     uint8 = 3
	KindHall     uint8 = 4
)

type GenConfig struct {
	Seed         int64
	Width        int
	Height       int
	Fill         float64
	MaxLayers    int
	LayerMin     int
	LayerMax     int
	MergeStop    float64
	Rooms        int
	RoomMin      int
	RoomMax      int
	PillarRooms  int
	PillarMin    int
	PillarMax    int
	PillarSpace  int
	PolyRooms    int
	PolyMin      int
	PolyMax      int
	Walkers      int
	WalkerSteps  int
	WalkerTurn   float64
	WalkerBranch float64
	WalkerRadius int
}

type World struct {
	Seed   int64
	Width  int
	Height int
	Grid   []uint8
	Kind   []uint8
	floors int
}

func DefaultGenConfig(seed int64) GenConfig {
	return GenConfig{
		Seed:         seed,
		Width:        96,
		Height:       96,
		Fill:         0.55,
		MaxLayers:    1400,
		LayerMin:     24,
		LayerMax:     180,
		MergeStop:    0.5,
		Rooms:        4,
		RoomMin:      4,
		RoomMax:      18,
		PillarRooms:  3,
		PillarMin:    10,
		PillarMax:    24,
		PillarSpace:  4,
		PolyRooms:    3,
		PolyMin:      4,
		PolyMax:      11,
		Walkers:      8,
		WalkerSteps:  650,
		WalkerTurn:   0.62,
		WalkerBranch: 0.018,
		WalkerRadius: 1,
	}
}

func GenerateWorld(cfg GenConfig) World {
	rng := rand.New(rand.NewSource(cfg.Seed))
	w := World{Seed: cfg.Seed, Width: cfg.Width, Height: cfg.Height, Grid: make([]uint8, cfg.Width*cfg.Height), Kind: make([]uint8, cfg.Width*cfg.Height)}
	carveWalkers(&w, cfg, rng)
	carveCorridors(&w, cfg, rng)
	carveRooms(&w, cfg, rng, cfg.Rooms, cfg.RoomMin, cfg.RoomMax, false)
	carvePolyRooms(&w, cfg, rng)
	carveRooms(&w, cfg, rng, cfg.PillarRooms, cfg.PillarMin, cfg.PillarMax, true)
	cleanup(&w)
	return w
}

func carveWalkers(w *World, cfg GenConfig, rng *rand.Rand) {
	if cfg.Walkers <= 0 {
		return
	}
	directions := [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	walkers := make([][4]int, 0, cfg.Walkers)
	for i := 0; i < cfg.Walkers; i++ {
		walkers = append(walkers, [4]int{rng.Intn(cfg.Width-2) + 1, rng.Intn(cfg.Height-2) + 1, directions[rng.Intn(4)][0], directions[rng.Intn(4)][1]})
	}
	steps := cfg.WalkerSteps
	if steps <= 0 {
		steps = cfg.Width * cfg.Height / 4
	}
	for step := 0; step < steps; step++ {
		idx := rng.Intn(len(walkers))
		wx := &walkers[idx][0]
		wy := &walkers[idx][1]
		if rng.Float64() > cfg.WalkerTurn {
			d := directions[rng.Intn(4)]
			walkers[idx][2], walkers[idx][3] = d[0], d[1]
		}
		nx := *wx + walkers[idx][2]
		ny := *wy + walkers[idx][3]
		if nx < 1 || ny < 1 || nx >= cfg.Width-1 || ny >= cfg.Height-1 {
			d := directions[rng.Intn(4)]
			walkers[idx][2], walkers[idx][3] = d[0], d[1]
			continue
		}
		*wx, *wy = nx, ny
		r := cfg.WalkerRadius
		if r < 0 {
			r = 0
		}
		for oy := -r; oy <= r; oy++ {
			for ox := -r; ox <= r; ox++ {
				w.setKind(nx+ox, ny+oy, CellFloor, KindCorridor)
			}
		}
		if rng.Float64() < cfg.WalkerBranch && len(walkers) < 32 {
			d := directions[rng.Intn(4)]
			walkers = append(walkers, [4]int{nx, ny, d[0], d[1]})
		}
	}
}

func (w World) At(x, y int) uint8 {
	if x < 0 || y < 0 || x >= w.Width || y >= w.Height {
		return CellWall
	}
	return w.Grid[y*w.Width+x]
}

func (w World) KindAt(x, y int) uint8 {
	if x < 0 || y < 0 || x >= w.Width || y >= w.Height {
		return KindNone
	}
	return w.Kind[y*w.Width+x]
}

func (w *World) set(x, y int, v uint8) {
	w.setKind(x, y, v, KindNone)
}

func (w *World) setKind(x, y int, v, kind uint8) {
	if x < 0 || y < 0 || x >= w.Width || y >= w.Height {
		return
	}
	i := y*w.Width + x
	if w.Grid[i] == v {
		if v == CellFloor && kind != 0 {
			w.Kind[i] = kind
		}
		return
	}
	if w.Grid[i] == CellFloor {
		w.floors--
	}
	if v == CellFloor {
		w.floors++
	}
	w.Grid[i] = v
	if v == CellFloor {
		w.Kind[i] = kind
	} else {
		w.Kind[i] = 0
	}
}

func (w World) floorFraction() float64 {
	if len(w.Grid) == 0 {
		return 0
	}
	return float64(w.floors) / float64(len(w.Grid))
}

func carveCorridors(w *World, cfg GenConfig, rng *rand.Rand) {
	for i := 0; i < cfg.MaxLayers && w.floorFraction() < cfg.Fill; i++ {
		carveMazeLayer(w, cfg, rng)
	}
}

func carveMazeLayer(w *World, cfg GenConfig, rng *rand.Rand) {
	sx := 1 + 2*rng.Intn((cfg.Width-2)/2)
	sy := 1 + 2*rng.Intn((cfg.Height-2)/2)
	start := sy*w.Width + sx
	active := []int{start}
	visited := map[int]bool{start: true}
	budget := cfg.LayerMin + rng.Intn(cfg.LayerMax-cfg.LayerMin+1)

	for len(active) > 0 && budget > 0 {
		idx := rng.Intn(len(active))
		p := active[idx]
		x, y := p%w.Width, p/w.Width
		w.setKind(x, y, CellFloor, KindCorridor)
		neighbors := make([]int, 0, 4)
		for _, q := range []int{p - 2, p + 2, p - 2*w.Width, p + 2*w.Width} {
			nx, ny := q%w.Width, q/w.Width
			if nx < 0 || ny < 0 || nx >= w.Width || ny >= w.Height || visited[q] {
				continue
			}
			if (q == p-2 && nx >= x) || (q == p+2 && nx <= x) || (q == p-2*w.Width && ny >= y) || (q == p+2*w.Width && ny <= y) {
				continue
			}
			neighbors = append(neighbors, q)
		}
		if len(neighbors) == 0 {
			active = append(active[:idx], active[idx+1:]...)
			continue
		}
		q := neighbors[rng.Intn(len(neighbors))]
		visited[q] = true
		if w.At(q%w.Width, q/w.Width) == CellFloor && rng.Float64() < cfg.MergeStop {
			continue
		}
		w.setKind((x+q%w.Width)/2, (y+q/w.Width)/2, CellFloor, KindCorridor)
		w.setKind(q%w.Width, q/w.Width, CellFloor, KindCorridor)
		active = append(active, q)
		budget--
	}
}

func randomRect(cfg GenConfig, rng *rand.Rand, minSize, maxSize int) (int, int, int, int) {
	w := minSize + rng.Intn(maxSize-minSize+1)
	h := minSize + rng.Intn(maxSize-minSize+1)
	if w > cfg.Width-2 {
		w = cfg.Width - 2
	}
	if h > cfg.Height-2 {
		h = cfg.Height - 2
	}
	if w < 2 {
		w = 2
	}
	if h < 2 {
		h = 2
	}
	x := 1 + rng.Intn(cfg.Width-w-1)
	y := 1 + rng.Intn(cfg.Height-h-1)
	return x, y, w, h
}

func carveRooms(w *World, cfg GenConfig, rng *rand.Rand, count, minSize, maxSize int, pillars bool) {
	for i := 0; i < count; i++ {
		x, y, rw, rh := randomRect(cfg, rng, minSize, maxSize)
		kind := KindRoom
		if pillars {
			kind = KindHall
		}
		for yy := y; yy < y+rh; yy++ {
			for xx := x; xx < x+rw; xx++ {
				w.setKind(xx, yy, CellFloor, kind)
			}
		}
		if !pillars {
			continue
		}
		spacing := cfg.PillarSpace
		if spacing < 2 {
			spacing = 2
		}
		for yy := y + spacing; yy < y+rh-1; yy += spacing {
			for xx := x + spacing; xx < x+rw-1; xx += spacing {
				w.set(xx, yy, CellWall)
			}
		}
	}
}

func pointInPolygon(x, y float64, vertices [][2]float64) bool {
	inside := false
	j := len(vertices) - 1
	for i := range vertices {
		xi, yi := vertices[i][0], vertices[i][1]
		xj, yj := vertices[j][0], vertices[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			inside = !inside
		}
		j = i
	}
	return inside
}

func carvePolyRooms(w *World, cfg GenConfig, rng *rand.Rand) {
	for i := 0; i < cfg.PolyRooms; i++ {
		sides := cfg.PolyMin + rng.Intn(cfg.PolyMax-cfg.PolyMin+1)
		limit := (minInt(cfg.Width, cfg.Height) - 4) / 2
		radius := cfg.PolyMin + rng.Intn(cfg.PolyMax-cfg.PolyMin+1)
		if radius > limit {
			radius = limit
		}
		if radius < 2 {
			continue
		}
		cx := radius + 1 + rng.Intn(cfg.Width-2*radius-2)
		cy := radius + 1 + rng.Intn(cfg.Height-2*radius-2)
		verts := make([][2]float64, sides)
		step := 2 * math.Pi / float64(sides)
		for k := 0; k < sides; k++ {
			a := float64(k)*step + (rng.Float64()-0.5)*step/2
			r := float64(radius) * (0.55 + 0.45*rng.Float64())
			verts[k] = [2]float64{float64(cx) + math.Cos(a)*r, float64(cy) + math.Sin(a)*r}
		}
		for yy := cy - radius; yy <= cy+radius; yy++ {
			for xx := cx - radius; xx <= cx+radius; xx++ {
				if pointInPolygon(float64(xx)+0.5, float64(yy)+0.5, verts) {
					w.setKind(xx, yy, CellFloor, KindPoly)
				}
			}
		}
	}
}

func cleanup(w *World) {
	changes := make([]int, 0)
	for y := 0; y < w.Height; y++ {
		for x := 0; x < w.Width; x++ {
			if w.At(x, y) != CellFloor {
				continue
			}
			n := 0
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if dx == 0 && dy == 0 {
						continue
					}
					if w.At(x+dx, y+dy) == CellFloor {
						n++
					}
				}
			}
			if n == 0 {
				changes = append(changes, y*w.Width+x)
			}
		}
	}
	for _, p := range changes {
		w.Grid[p] = CellWall
		w.Kind[p] = KindNone
		w.floors--
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (w World) FindSpawn() (int, int) {
	cx, cy := w.Width/2, w.Height/2
	for r := 0; r < maxInt(w.Width, w.Height); r++ {
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				x, y := cx+dx, cy+dy
				if w.At(x, y) == CellFloor && w.At(x+1, y) == CellFloor && w.At(x, y+1) == CellFloor {
					return x, y
				}
			}
		}
	}
	for y := 0; y < w.Height; y++ {
		for x := 0; x < w.Width; x++ {
			if w.At(x, y) == CellFloor {
				return x, y
			}
		}
	}
	return 1, 1
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
