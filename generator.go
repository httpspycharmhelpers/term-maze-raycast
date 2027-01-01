package main

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/httpspycharmhelpers/term-maze-raycast/level0gen"
)

type mapGenerator uint8

const (
	genMaze mapGenerator = iota
	genLevel0
	genRooms
	genWonders
)

var activeGenerator = genWonders

func generatorName(g mapGenerator) string {
	switch g {
	case genLevel0:
		return "level0"
	case genRooms:
		return "rooms"
	case genWonders:
		return "wonders"
	default:
		return "maze"
	}
}

func generatorFromString(s string) (mapGenerator, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "level0", "l0", "level":
		return genLevel0, true
	case "rooms", "halls", "open":
		return genRooms, true
	case "wonders", "wonder", "curious", "structures":
		return genWonders, true
	case "maze", "original", "classic":
		return genMaze, true
	}
	return genMaze, false
}

func cmdGen(args []string) (string, int) {
	if len(args) == 0 {
		return fmt.Sprintf("Generator: %s (available: level0, maze, rooms, wonders; %d mod structures)", generatorName(activeGenerator), len(modStructures)), 0
	}
	if len(args) != 1 {
		return "Usage: gen [level0|maze|rooms|wonders]", 1
	}
	g, ok := generatorFromString(args[0])
	if !ok {
		return "Usage: gen [level0|maze|rooms|wonders]", 1
	}
	activeGenerator = g
	if !gameMap.infinite {
		regenerateFiniteFloors()
	}
	return fmt.Sprintf("Generator: %s (finite floors regenerated)", generatorName(activeGenerator)), 0
}

func regenerateFiniteFloors() {
	if gameMap.infinite {
		return
	}
	if len(worldFloors) > 0 {
		for f, old := range worldFloors {
			if old.infinite {
				continue
			}
			m := createFloorWithGenerator(f, old.width, old.seed, activeGenerator)
			worldFloors[f] = m
			floorDoors[f] = append([]Door{}, m.doors...)
		}
	}
	if m, ok := worldFloors[currentFloor]; ok {
		gameMap = m
	} else {
		size := defaultFloorSize
		if size < 7 {
			size = gameMap.width
		}
		gameMap = createFloorWithGenerator(currentFloor, size, time.Now().UnixNano(), activeGenerator)
		worldFloors[currentFloor] = gameMap
		floorDoors[currentFloor] = append([]Door{}, gameMap.doors...)
	}
	doors = append([]Door{}, gameMap.doors...)
	if len(doors) == 0 {
		doors = append([]Door{}, floorDoors[currentFloor]...)
		gameMap.doors = append([]Door{}, doors...)
	}
	if gameMap.width > 0 && isBlocked(int(player.x), int(player.y)) {
		player.x = float64(gameMap.startX) + 0.5
		player.y = float64(gameMap.startY) + 0.5
	}
}

func (m *Map) regenWithGenerator(size int, seed int64, cb func(GenProgress), g mapGenerator) {
	switch g {
	case genLevel0:
		m.regenLevel0SeedWithProgress(size, seed, cb)
	case genRooms:
		m.regenRoomsSeedWithProgress(size, seed, cb)
	case genWonders:
		m.regenWondersSeedWithProgress(size, seed, cb)
	default:
		m.regenSeedWithProgress(size, seed, cb)
	}
}

func (m *Map) regenLevel0SeedWithProgress(size int, seed int64, cb func(GenProgress)) {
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
	reportGen(cb, "Allocating", 10)
	cfg := level0gen.DefaultGenConfig(seed)
	cfg.Width, cfg.Height = w, h
	world := level0gen.GenerateWorld(cfg)
	reportGen(cb, "Carving", 60)

	grid := make([]byte, w*h)
	for i, c := range world.Grid {
		if c == level0gen.CellFloor {
			grid[i] = ' '
		} else {
			grid[i] = '#'
		}
	}
	m.width, m.height, m.seed, m.grid = w, h, seed, grid
	m.startX, m.startY = level0Spawn(world)
	grid[m.startY*w+m.startX] = ' '
	reportGen(cb, "Egg walls", 90)
	rng := rand.New(rand.NewSource(seed))
	m.fillEggs(rng)
	m.explored = make([]byte, len(grid))
	m.eggClaimed = make([]byte, len(grid))
	m.placeStair(rng)
	m.generator = genLevel0
	reportGen(cb, "Ready", 100)
}

func level0Spawn(world level0gen.World) (int, int) {
	fallbackX, fallbackY := world.FindSpawn()
	cx, cy := world.Width/2, world.Height/2
	want := world.Width
	if world.Height > want {
		want = world.Height
	}
	want /= 4
	bestX, bestY, bestDist := fallbackX, fallbackY, -1
	for y := 1; y < world.Height-1; y++ {
		for x := 1; x < world.Width-1; x++ {
			if world.At(x, y) != level0gen.CellFloor || world.At(x+1, y) != level0gen.CellFloor || world.At(x, y+1) != level0gen.CellFloor {
				continue
			}
			d := absInt(x-cx) + absInt(y-cy)
			if d >= want {
				return x, y
			}
			if d > bestDist {
				bestX, bestY, bestDist = x, y, d
			}
		}
	}
	return bestX, bestY
}
