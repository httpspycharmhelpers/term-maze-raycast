package main

import (
	"testing"
	"time"
)

// Verify a huge maze: (1) generation time is bounded, (2) all open cells are connected (no sealed-off paths or islands), (3) north/east spawn exits are open
func TestRegenConnectivityAndTiming(t *testing.T) {
	start := time.Now()
	var m Map
	m.regen(1501)
	gen := time.Since(start)
	t.Logf("generated %dx%d maze in %v", m.width, m.height, gen)
	if gen > 3*time.Second {
		t.Errorf("generation too slow: %v", gen)
	}

	if m.grid[m.startY*m.width+m.startX] != ' ' {
		t.Fatalf("spawn (%d,%d) is blocked by walls", m.startX, m.startY)
	}
	if m.grid[m.startY*m.width+m.startX+1] != ' ' || m.grid[(m.startY+1)*m.width+m.startX] != ' ' {
		t.Errorf("north/east spawn exits are not open; the player should be able to move immediately")
	}

	floor := 0
	for _, c := range m.grid {
		if c != '#' {
			floor++
		}
	}

	visited := make([]bool, len(m.grid))
	queue := make([]int, 0, 65536)
	si := m.startY*m.width + m.startX
	visited[si] = true
	queue = append(queue, si)

	reachable := 0
	dirs := [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	for len(queue) > 0 {
		head := queue[0]
		queue = queue[1:]
		reachable++
		x, y := head%m.width, head/m.width
		for _, d := range dirs {
			nx, ny := x+d[0], y+d[1]
			if nx < 0 || nx >= m.width || ny < 0 || ny >= m.height {
				continue
			}
			ni := ny*m.width + nx
			if !visited[ni] && m.grid[ni] != '#' {
				visited[ni] = true
				queue = append(queue, ni)
			}
		}
	}

	t.Logf("open cells %d, reachable from spawn %d", floor, reachable)
	if reachable != floor {
		t.Fatalf("sealed-off paths exist: reachable %d / total %d", reachable, floor)
	}
}

func TestCeilingLightPatternDeterministicAndSparse(t *testing.T) {
	seed := int64(1234)
	on, off := 0, 0
	for y := -12; y < 12; y++ {
		for x := -12; x < 12; x++ {
			if ceilingLightEnabled(seed, x, y) {
				on++
			} else {
				off++
			}
		}
	}
	if on == 0 || off == 0 {
		t.Fatalf("ceiling lights should include both generated and missing tiles: on=%d off=%d", on, off)
	}
	if ceilingLightHash(seed, 5, 7) != ceilingLightHash(seed, 5, 7) {
		t.Fatal("ceiling light hash is not deterministic")
	}
	if ceilingLightHash(seed, 5, 7) == ceilingLightHash(seed+1, 5, 7) {
		t.Fatal("ceiling light hash ignores seed")
	}
}

func isCeilingLightRune(ch rune) bool {
	for _, r := range ceilingLightRunes {
		if ch == r {
			return true
		}
	}
	return false
}

func TestCeilingLightRunesVary(t *testing.T) {
	seed := int64(1234)
	seen := make(map[rune]bool)
	for i := 0; i < 32; i++ {
		r := ceilingLightRune(float64(i*6)+3, 3, seed)
		seen[r] = true
		if !isCeilingLightRune(r) {
			t.Fatalf("unexpected ceiling light rune %q", r)
		}
	}
	if len(seen) < 2 {
		t.Fatalf("ceiling light runes should vary, got %d", len(seen))
	}
}

func TestCeilingLightPanelShape(t *testing.T) {
	seed := int64(1234)
	var tx, ty int
	found := false
	for y := 0; y < 20 && !found; y++ {
		for x := 0; x < 20; x++ {
			if ceilingLightEnabled(seed, x, y) {
				tx, ty, found = x, y, true
				break
			}
		}
	}
	if !found {
		t.Fatal("no ceiling light tiles generated")
	}
	centerX := float64(tx)*ceilingLightSpacing + ceilingLightSpacing/2
	centerY := float64(ty)*ceilingLightSpacing + ceilingLightSpacing/2
	for _, p := range [][2]float64{
		{centerX, centerY},
		{centerX - ceilingLightSize*0.4, centerY},
		{centerX + ceilingLightSize*0.4, centerY},
		{centerX, centerY - ceilingLightSize*0.4},
		{centerX, centerY + ceilingLightSize*0.4},
	} {
		if !ceilingLightAt(p[0], p[1], seed) {
			t.Fatalf("solid panel missing at %.2f,%.2f", p[0], p[1])
		}
	}
	gapX := float64(tx)*ceilingLightSpacing + 0.5
	if ceilingLightAt(gapX, centerY, seed) {
		t.Fatal("ceiling light generated outside panel")
	}
	missing := false
	for y := 0; y < 20 && !missing; y++ {
		for x := 0; x < 20; x++ {
			if !ceilingLightEnabled(seed, x, y) {
				tx, ty, missing = x, y, true
				break
			}
		}
	}
	if !missing {
		t.Fatal("no ceiling light gaps generated")
	}
	if ceilingLightAt(float64(tx)*ceilingLightSpacing+ceilingLightSpacing/2, float64(ty)*ceilingLightSpacing+ceilingLightSpacing/2, seed) {
		t.Fatal("missing ceiling tile still rendered")
	}
}

func TestCeilingLightsRender(t *testing.T) {
	snap := snapshotWorldTest()
	defer restoreWorldTest(snap)
	oldScreen, oldMenu, oldStatus := screen, menu, statusUntil
	oldFullscreen, oldCeilingChar, oldUI := fullscreenMediaOn, modCeilingChar, ui
	defer func() {
		screen, menu, statusUntil = oldScreen, oldMenu, oldStatus
		fullscreenMediaOn, modCeilingChar, ui = oldFullscreen, oldCeilingChar, oldUI
	}()

	seed := int64(1)
	for ; seed < 1000; seed++ {
		if ceilingLightEnabled(seed, 3, 4) {
			break
		}
	}
	const size = 31
	m := Map{
		width: size, height: size,
		grid: make([]byte, size*size), egg: make([]int, size*size),
		eggClaimed: make([]byte, size*size), explored: make([]byte, size*size),
		seed: seed, startX: 14, startY: 15,
	}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			c := byte(' ')
			if x == 0 || y == 0 || x == size-1 || y == size-1 {
				c = '#'
			}
			m.grid[y*size+x] = c
		}
	}
	gameMap = m
	doors = nil
	gameMap.doors = nil
	player.init(14.5, 15.5)
	settings.FOV = 1.0
	settings.showMinimap = false
	screen.width, screen.height = 80, 24
	fullscreenMediaOn = false
	modCeilingChar = 0
	menu.mode = menuOff
	ui.active = false
	ui.closing = false
	statusUntil = 0
	ensureBuffers(screen.width, screen.height)
	render()

	lit := 0
	colored := 0
	for y := 0; y < screen.height/2; y++ {
		for x := 0; x < screen.width; x++ {
			if isCeilingLightRune(rows[y][x]) {
				lit++
			}
			if colorRows[y][x] != 0 {
				colored++
			}
		}
	}
	if lit == 0 {
		t.Fatal("ceiling lights did not render")
	}
	if colored != 0 {
		t.Fatalf("ceiling lights must stay colorless: colored=%d", colored)
	}
}
