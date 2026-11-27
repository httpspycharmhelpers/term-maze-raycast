package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteDoorTextureDemo(t *testing.T) {
	if os.Getenv("WRITE_DEMO") != "1" {
		t.Skip("set WRITE_DEMO=1 to write examples/demo_door.txt")
	}
	snap := snapshotWorldTest()
	oldMenu, oldStatus := menu, statusUntil
	defer func() {
		restoreWorldTest(snap)
		menu, statusUntil = oldMenu, oldStatus
	}()

	m := Map{width: 21, height: 21, grid: make([]byte, 21*21), egg: make([]int, 21*21), eggClaimed: make([]byte, 21*21), explored: make([]byte, 21*21), startX: 10, startY: 9}
	for y := 0; y < m.height; y++ {
		for x := 0; x < m.width; x++ {
			m.grid[y*m.width+x] = ' '
			if x == 0 || y == 0 || x == m.width-1 || y == m.height-1 {
				m.grid[y*m.width+x] = '#'
			}
		}
	}
	gameMap = m
	doors = []Door{{X: 10, Y: 11}}
	gameMap.doors = append([]Door{}, doors...)
	player.init(10.5, 9.5)
	player.angle = 0
	player.pitch = 0
	player.camHeight = 0
	settings.showMinimap = false
	ui.active = false
	ui.closing = false
	menu.mode = menuOff
	statusUntil = 0
	screen.width, screen.height = 60, 24
	ensureBuffers(screen.width, screen.height)
	render()

	var out []string
	out = append(out, "Closed door ahead (door open texture demo):")
	for y := 0; y < screen.height; y++ {
		out = append(out, "|"+string(rows[y])+"|")
	}
	dir := filepath.Join("examples")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "demo_door.txt"), []byte(strings.Join(out, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}
