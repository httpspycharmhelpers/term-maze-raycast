package main

import (
	"math"
	"math/rand"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

type Map struct {
	width      int
	height     int
	grid       []byte
	seed       int64
	egg        []int
	eggClaimed []byte
	explored   []byte

	stairX int
	stairY int
	stairs []Stair
	doors  []Door

	coreX   int
	coreY   int
	hasCore bool

	startX int
	startY int

	infinite  bool
	chunks    map[chunkKey]*chunk
	chunkSize int
	generator mapGenerator
}

const eggPoolSize = 1024

type GenProgress struct {
	Phase   string
	Percent int
}

func reportGen(cb func(GenProgress), phase string, percent int) {
	if cb != nil {
		cb(GenProgress{Phase: phase, Percent: percent})
	}
}

func (m *Map) fillEggs(rng *rand.Rand) {
	m.egg = make([]int, len(m.grid))
	pool := make([][8][8]rune, eggPoolSize+1)
	workers := runtime.NumCPU()
	if workers > eggPoolSize {
		workers = eggPoolSize
	}
	if workers < 1 {
		workers = 1
	}
	var wg sync.WaitGroup
	chunk := (eggPoolSize + workers - 1) / workers
	for w := 0; w < workers; w++ {
		lo := 1 + w*chunk
		hi := lo + chunk
		if hi > eggPoolSize+1 {
			hi = eggPoolSize + 1
		}
		if lo >= hi {
			continue
		}
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			seed := int64(uint64(m.seed) ^ uint64(lo)*0x9E3779B97F4A7C15)
			prng := rand.New(rand.NewSource(seed))
			for i := lo; i < hi; i++ {
				pool[i] = genEggPattern(prng)
			}
		}(lo, hi)
	}
	wg.Wait()
	eggPatterns = pool
	for i, c := range m.grid {
		if c == '#' && rng.Float64() < 0.03 {
			m.egg[i] = 1 + rng.Intn(eggPoolSize)
		}
	}
}

func (m *Map) regen(size int) {
	m.regenSeed(size, time.Now().UnixNano())
}

func (m *Map) regenSeed(size int, seed int64) {
	m.regenSeedWithProgress(size, seed, nil)
}

func (m *Map) regenSeedWithProgress(size int, seed int64, cb func(GenProgress)) {
	m.generator = genMaze
	w, h := size, size
	if w < 7 {
		w = 7
	}
	if h < 7 {
		h = 7
	}
	if w%2 == 0 {
		w++
	}
	if h%2 == 0 {
		h++
	}
	m.width, m.height = w, h
	m.seed = seed

	grid := make([]byte, w*h)
	for i := range grid {
		grid[i] = '#'
	}
	reportGen(cb, "Allocating", 10)

	workers := maxWorkers()
	if w*h < 600*600 {
		workers = 1
	}
	roomsX := (w - 1) / 2
	if workers > roomsX {
		workers = roomsX
	}
	if workers < 1 {
		workers = 1
	}
	per := (roomsX + workers - 1) / workers
	var wg sync.WaitGroup
	var carved int64
	for k := 0; k < workers; k++ {
		rx0, rx1 := k*per, (k+1)*per
		if rx1 > roomsX {
			rx1 = roomsX
		}
		if rx0 >= rx1 {
			continue
		}
		wg.Add(1)
		go func(k, rx0, rx1 int) {
			defer wg.Done()
			srng := rand.New(rand.NewSource(int64(uint64(m.seed) ^ uint64(k+1)*0x9E3779B97F4A7C15)))
			carveRooms(grid, w, h, rx0, rx1, srng)
			n := atomic.AddInt64(&carved, 1)
			reportGen(cb, "Carving", 10+int(n*45/int64(workers)))
		}(k, rx0, rx1)
	}
	wg.Wait()
	reportGen(cb, "Carving", 55)

	rng := rand.New(rand.NewSource(m.seed))
	for k := 1; k < workers; k++ {
		rx := k * per
		if rx >= roomsX {
			break
		}
		bx := 2 * rx
		forced := 1 + 2*(k*37%((h-1)/2))
		for y := 1; y < h-1; y += 2 {
			if y == forced || rng.Float64() < 0.15 {
				grid[y*w+bx] = ' '
			}
		}
	}

	attempts := w * h / 16
	for i := 0; i < attempts; i++ {
		x := rng.Intn(w-4) + 2
		y := rng.Intn(h-4) + 2
		idx := y*w + x
		if grid[idx] != '#' {
			continue
		}
		if grid[(y-1)*w+x] != ' ' && grid[(y+1)*w+x] != ' ' &&
			grid[y*w+x-1] != ' ' && grid[y*w+x+1] != ' ' {
			continue
		}
		grid[idx] = ' '
	}
	reportGen(cb, "Opening", 75)

	m.grid = grid
	m.startX, m.startY = 1, 1
	grid[m.startY*m.width+(m.startX+1)] = ' '
	grid[(m.startY+1)*m.width+m.startX] = ' '
	m.fillEggs(rng)
	reportGen(cb, "Egg walls", 95)
	m.explored = make([]byte, len(grid))
	m.eggClaimed = make([]byte, len(grid))
	m.placeStair(rng)
	reportGen(cb, "Ready", 100)
}

func (m *Map) placeStair(rng *rand.Rand) {
	m.stairX, m.stairY = -1, -1
	best, bestDist := -1, -1
	for try := 0; try < 2000; try++ {
		x := 1 + rng.Intn(m.width-2)
		y := 1 + rng.Intn(m.height-2)
		idx := y*m.width + x
		if m.grid[idx] != ' ' {
			continue
		}
		d := int(math.Abs(float64(x-m.startX)) + math.Abs(float64(y-m.startY)))
		if d > bestDist {
			best, bestDist = idx, d
		}
		if d >= (m.width+m.height)/3 {
			break
		}
	}
	if best < 0 {
		for i, c := range m.grid {
			if c == ' ' {
				best = i
				break
			}
		}
	}
	if best < 0 {
		return
	}
	m.stairX, m.stairY = best%m.width, best/m.width
	m.grid[best] = 'S'
}

func carveRooms(grid []byte, w, h, rx0, rx1 int, rng *rand.Rand) {
	x0, x1 := 1+2*rx0, 1+2*(rx1-1)
	start := 1*w + x0
	grid[start] = ' '
	stack := make([]int, 1, (x1-x0+1)*(h/2))
	stack[0] = start
	dirs := [4][2]int{{2, 0}, {-2, 0}, {0, 2}, {0, -2}}
	for len(stack) > 0 {
		idx := stack[len(stack)-1]
		x, y := idx%w, idx/w
		var cand [4]int
		n := 0
		for _, d := range dirs {
			nx, ny := x+d[0], y+d[1]
			if nx >= x0 && nx <= x1 && ny > 0 && ny < h-1 && grid[ny*w+nx] == '#' {
				cand[n] = ny*w + nx
				n++
			}
		}
		if n == 0 {
			stack = stack[:len(stack)-1]
			continue
		}
		ni := cand[rng.Intn(n)]
		ny, nx := ni/w, ni%w
		grid[(y+(ny-y)/2)*w+(x+(nx-x)/2)] = ' '
		grid[ni] = ' '
		stack = append(stack, ni)
	}
}

func (m *Map) isWall(x, y int) bool {
	return m.Cell(x, y) == '#'
}

func (m *Map) makeFlat(n int) {
	w, h := n, n
	grid := make([]byte, w*h)
	for i := range grid {
		grid[i] = ' '
	}
	for x := 0; x < w; x++ {
		grid[x] = '#'
		grid[(h-1)*w+x] = '#'
	}
	for y := 0; y < h; y++ {
		grid[y*w] = '#'
		grid[y*w+w-1] = '#'
	}
	m.width, m.height = w, h
	m.grid = grid
	m.egg = make([]int, len(grid))
	m.eggClaimed = make([]byte, len(grid))
	m.explored = make([]byte, len(grid))
	m.startX, m.startY = 1, 1
	m.stairX, m.stairY = -1, -1
	m.seed = time.Now().UnixNano()
	m.generator = genMaze
}

func clampF(v, lo, hi float64) float64 {
	return math.Max(lo, math.Min(hi, v))
}
