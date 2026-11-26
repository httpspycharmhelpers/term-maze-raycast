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
