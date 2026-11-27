package main

import (
	"math/rand"
	"sync"
)

const infiniteChunkSize = 64

type chunkKey struct {
	cx int
	cy int
}

type chunk struct {
	grid       []byte
	egg        []int
	eggClaimed []byte
	explored   []byte
}

func (m *Map) regenInfinite(seed int64) {
	m.infinite = true
	m.chunks = make(map[chunkKey]*chunk)
	m.chunkSize = infiniteChunkSize
	m.width = 0
	m.height = 0
	m.grid = nil
	m.egg = nil
	m.eggClaimed = nil
	m.explored = nil
	m.seed = seed
	m.startX, m.startY = 1, 1
	m.stairX, m.stairY = -1, -1
	m.chunkAt(0, 0)
	m.ensureChunk(1, 1)
	m.ensureChunk(2, 1)
	m.ensureChunk(1, 2)
}

func (m *Map) ensureChunk(cx, cy int) {
	m.chunkAt(cx, cy)
}

func (m *Map) chunkAt(x, y int) *chunk {
	if m.chunks == nil {
		m.chunks = make(map[chunkKey]*chunk)
	}
	cs := m.chunkSize
	if cs < 8 {
		cs = infiniteChunkSize
		m.chunkSize = cs
	}
	cx, cy := floorDiv(x, cs), floorDiv(y, cs)
	key := chunkKey{cx, cy}
	if c, ok := m.chunks[key]; ok {
		return c
	}
	c := m.generateChunk(cx, cy)
	m.chunks[key] = c
	return c
}

func (m *Map) generateChunk(cx, cy int) *chunk {
	cs := m.chunkSize
	c := &chunk{
		grid:       make([]byte, cs*cs),
		egg:        make([]int, cs*cs),
		eggClaimed: make([]byte, cs*cs),
		explored:   make([]byte, cs*cs),
	}
	for i := range c.grid {
		c.grid[i] = '#'
	}
	seed := int64(uint64(m.seed) ^ uint64(cx+1024)*0x9E3779B97F4A7C15 ^ uint64(cy+2048)*0x85EBCA6B)
	rng := rand.New(rand.NewSource(seed))
	var stack []int
	start := 1*cs + 1
	c.grid[start] = ' '
	stack = append(stack, start)
	dirs := [4][2]int{{2, 0}, {-2, 0}, {0, 2}, {0, -2}}
	for len(stack) > 0 {
		idx := stack[len(stack)-1]
		x, y := idx%cs, idx/cs
		var cand [4]int
		n := 0
		for _, d := range dirs {
			nx, ny := x+d[0], y+d[1]
			if nx > 0 && nx < cs-1 && ny > 0 && ny < cs-1 && c.grid[ny*cs+nx] == '#' {
				cand[n] = ny*cs + nx
				n++
			}
		}
		if n == 0 {
			stack = stack[:len(stack)-1]
			continue
		}
		ni := cand[rng.Intn(n)]
		ny, nx := ni/cs, ni%cs
		c.grid[(y+(ny-y)/2)*cs+(x+(nx-x)/2)] = ' '
		c.grid[ni] = ' '
		stack = append(stack, ni)
	}
	mid := cs / 2
	c.grid[mid*cs+0] = ' '
	c.grid[mid*cs+cs-1] = ' '
	c.grid[0*cs+mid] = ' '
	c.grid[(cs-1)*cs+mid] = ' '
	for i := 0; i < cs*cs/12; i++ {
		x := rng.Intn(cs-4) + 2
		y := rng.Intn(cs-4) + 2
		idx := y*cs + x
		if c.grid[idx] != '#' {
			continue
		}
		if c.grid[(y-1)*cs+x] != ' ' && c.grid[(y+1)*cs+x] != ' ' &&
			c.grid[y*cs+x-1] != ' ' && c.grid[y*cs+x+1] != ' ' {
			continue
		}
		c.grid[idx] = ' '
	}
	if cx == 0 && cy == 0 {
		c.grid[1*cs+2] = ' '
		c.grid[2*cs+1] = ' '
	}
	ensureEggPool(m.seed)
	for i, b := range c.grid {
		if b == '#' && rng.Float64() < 0.03 {
			c.egg[i] = 1 + rng.Intn(eggPoolSize)
		}
	}
	return c
}

var eggPoolOnce sync.Once

func ensureEggPool(seed int64) {
	eggPoolOnce.Do(func() {
		pool := make([][8][8]rune, eggPoolSize+1)
		var wg sync.WaitGroup
		workers := maxWorkers()
		if workers > eggPoolSize {
			workers = eggPoolSize
		}
		if workers < 1 {
			workers = 1
		}
		step := (eggPoolSize + workers - 1) / workers
		for w := 0; w < workers; w++ {
			lo := 1 + w*step
			hi := lo + step
			if hi > eggPoolSize+1 {
				hi = eggPoolSize + 1
			}
			if lo >= hi {
				continue
			}
			wg.Add(1)
			go func(lo, hi int) {
				defer wg.Done()
				prng := rand.New(rand.NewSource(int64(uint64(seed) ^ uint64(lo)*0x9E3779B97F4A7C15)))
				for i := lo; i < hi; i++ {
					pool[i] = genEggPattern(prng)
				}
			}(lo, hi)
		}
		wg.Wait()
		eggPatterns = pool
	})
}

func (m *Map) InBounds(x, y int) bool {
	if m.infinite {
		return true
	}
	return x >= 0 && x < m.width && y >= 0 && y < m.height
}

func (m *Map) Cell(x, y int) byte {
	if !m.InBounds(x, y) {
		return '#'
	}
	if !m.infinite {
		return m.grid[y*m.width+x]
	}
	cs := m.chunkSize
	c := m.chunkAt(x, y)
	return c.grid[localCoord(y, cs)*cs+localCoord(x, cs)]
}

func (m *Map) SetCell(x, y int, b byte) {
	if !m.InBounds(x, y) {
		return
	}
	if !m.infinite {
		m.grid[y*m.width+x] = b
		return
	}
	cs := m.chunkSize
	c := m.chunkAt(x, y)
	c.grid[localCoord(y, cs)*cs+localCoord(x, cs)] = b
}

func (m *Map) EggAt(x, y int) int {
	if !m.InBounds(x, y) {
		return 0
	}
	if !m.infinite {
		if len(m.egg) != len(m.grid) {
			return 0
		}
		return m.egg[y*m.width+x]
	}
	cs := m.chunkSize
	c := m.chunkAt(x, y)
	return c.egg[localCoord(y, cs)*cs+localCoord(x, cs)]
}

func (m *Map) SetEgg(x, y int, v int) {
	if !m.InBounds(x, y) {
		return
	}
	if !m.infinite {
		if len(m.egg) == len(m.grid) {
			m.egg[y*m.width+x] = v
		}
		return
	}
	cs := m.chunkSize
	c := m.chunkAt(x, y)
	c.egg[localCoord(y, cs)*cs+localCoord(x, cs)] = v
}

func (m *Map) ClaimedAt(x, y int) byte {
	if !m.InBounds(x, y) {
		return 0
	}
	if !m.infinite {
		if len(m.eggClaimed) != len(m.grid) {
			return 0
		}
		return m.eggClaimed[y*m.width+x]
	}
	cs := m.chunkSize
	c := m.chunkAt(x, y)
	return c.eggClaimed[localCoord(y, cs)*cs+localCoord(x, cs)]
}

func (m *Map) SetClaimed(x, y int, v byte) {
	if !m.InBounds(x, y) {
		return
	}
	if !m.infinite {
		if len(m.eggClaimed) == len(m.grid) {
			m.eggClaimed[y*m.width+x] = v
		}
		return
	}
	cs := m.chunkSize
	c := m.chunkAt(x, y)
	c.eggClaimed[localCoord(y, cs)*cs+localCoord(x, cs)] = v
}

func (m *Map) ExploredAt(x, y int) byte {
	if !m.InBounds(x, y) {
		return 0
	}
	if !m.infinite {
		if len(m.explored) != len(m.grid) {
			return 0
		}
		return m.explored[y*m.width+x]
	}
	cs := m.chunkSize
	c := m.chunkAt(x, y)
	return c.explored[localCoord(y, cs)*cs+localCoord(x, cs)]
}

func (m *Map) SetExplored(x, y int, v byte) {
	if !m.InBounds(x, y) {
		return
	}
	if !m.infinite {
		if len(m.explored) == len(m.grid) {
			m.explored[y*m.width+x] = v
		}
		return
	}
	cs := m.chunkSize
	c := m.chunkAt(x, y)
	c.explored[localCoord(y, cs)*cs+localCoord(x, cs)] = v
}

func (m *Map) finiteSnapshot() *Map {
	if !m.infinite {
		return m
	}
	keys := make([]chunkKey, 0, len(m.chunks))
	for k := range m.chunks {
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		keys = append(keys, chunkKey{})
	}
	minCX, maxCX := keys[0].cx, keys[0].cx
	minCY, maxCY := keys[0].cy, keys[0].cy
	for _, k := range keys[1:] {
		if k.cx < minCX {
			minCX = k.cx
		}
		if k.cx > maxCX {
			maxCX = k.cx
		}
		if k.cy < minCY {
			minCY = k.cy
		}
		if k.cy > maxCY {
			maxCY = k.cy
		}
	}
	cs := m.chunkSize
	x0, y0 := minCX*cs, minCY*cs
	w, h := (maxCX-minCX+1)*cs, (maxCY-minCY+1)*cs
	if w < 7 {
		w = 7
	}
	if h < 7 {
		h = 7
	}
	n := &Map{
		width:      w,
		height:     h,
		grid:       make([]byte, w*h),
		seed:       m.seed,
		egg:        make([]int, w*h),
		eggClaimed: make([]byte, w*h),
		explored:   make([]byte, w*h),
		startX:     m.startX - x0,
		startY:     m.startY - y0,
		stairX:     -1,
		stairY:     -1,
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			n.grid[i] = m.Cell(x+x0, y+y0)
			n.egg[i] = m.EggAt(x+x0, y+y0)
			n.eggClaimed[i] = m.ClaimedAt(x+x0, y+y0)
			n.explored[i] = m.ExploredAt(x+x0, y+y0)
		}
	}
	if n.startX < 0 || n.startX >= w || n.startY < 0 || n.startY >= h {
		n.startX, n.startY = 1, 1
	}
	return n
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func localCoord(a, b int) int {
	r := a % b
	if r < 0 {
		r += b
	}
	return r
}
