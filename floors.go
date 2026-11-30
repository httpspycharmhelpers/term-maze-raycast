package main

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"
)

type Stair struct {
	X, Y int
	Up   bool
}

var worldFloors = map[int]Map{}
var floorDoors = map[int][]Door{}
var floorCount = 10
var defaultFloorSize = 200
var coreTaken bool
var requestedFloors = 0
var worldMode bool
var floorProgress func(GenProgress)

func floorVisited(f int) bool {
	_, ok := worldFloors[f]
	return ok
}

func floorLabel(f int) string {
	if m, ok := worldFloors[f]; ok {
		return fmt.Sprintf("floor%d %dx%d visited", f, m.width, m.height)
	}
	return fmt.Sprintf("floor%d unvisited", f)
}

func initWorld(size, floors int, seed int64) {
	if floors < 1 {
		floors = 1
	}
	if size < 7 {
		size = 7
	}
	worldFloors = map[int]Map{}
	floorDoors = map[int][]Door{}
	worldMode = true
	floorCount = floors
	defaultFloorSize = size
	coreTaken = false
	shards = [shardCount]bool{}
	doors = nil
	currentFloor = 1
	if size >= 1000000 {
		gameMap.regenInfinite(seed)
		floorCount = 1
		floorDoors[1] = nil
		return
	}
	gameMap = createFloor(1, size, seed)
	worldFloors[1] = gameMap
	doors = append([]Door{}, gameMap.doors...)
	floorDoors[1] = append([]Door{}, doors...)
}

func createFloor(f, size int, seed int64) Map {
	return createFloorWithGenerator(f, size, seed, activeGenerator)
}

func createFloorWithGenerator(f, size int, seed int64, g mapGenerator) Map {
	var m Map
	if size < 7 {
		size = defaultFloorSize
	}
	if size < 7 {
		size = 200
	}
	floorSeedValue := seed
	if floorSeedValue == 0 {
		floorSeedValue = floorSeed(f)
	}
	m.regenWithGenerator(size, floorSeedValue, floorProgress, g)
	m.addStairs(f)
	if f == floorCount {
		m.placeCore()
	}
	m.addRandomDoors(f)
	return m
}

func (m *Map) placeCore() {
	if m.infinite || m.width < 7 || m.height < 7 {
		return
	}
	cx, cy := m.width/2, m.height/2
	m.coreX, m.coreY = cx, cy
	m.hasCore = true
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			x, y := cx+dx, cy+dy
			if x > 0 && y > 0 && x < m.width-1 && y < m.height-1 {
				m.SetCell(x, y, ' ')
			}
		}
	}
	m.SetCell(cx, cy, 'C')
}

func (m *Map) addStairs(f int) {
	if m.infinite || m.width < 7 {
		return
	}
	rng := rand.New(rand.NewSource(m.seed ^ int64(f)*0x9E3779B9))
	m.stairs = nil
	if m.stairX >= 0 && m.stairY >= 0 && m.Cell(m.stairX, m.stairY) == 'S' {
		m.stairs = append(m.stairs, Stair{X: m.stairX, Y: m.stairY, Up: true})
	}
	used := map[int]bool{}
	for _, s := range m.stairs {
		used[s.Y*m.width+s.X] = true
	}
	if m.coreX >= 0 {
		used[m.coreY*m.width+m.coreX] = true
	}
	var free []int
	for y := 1; y < m.height-1; y++ {
		for x := 1; x < m.width-1; x++ {
			idx := y*m.width + x
			if used[idx] || m.grid[idx] != ' ' {
				continue
			}
			if absInt(x-m.startX)+absInt(y-m.startY) < 12 {
				continue
			}
			free = append(free, idx)
		}
	}
	rng.Shuffle(len(free), func(i, j int) { free[i], free[j] = free[j], free[i] })
	add := func(up bool, want int) {
		for want > 0 && len(free) > 0 {
			idx := free[len(free)-1]
			free = free[:len(free)-1]
			x, y := idx%m.width, idx/m.width
			m.stairs = append(m.stairs, Stair{X: x, Y: y, Up: up})
			m.grid[idx] = map[bool]byte{true: 'S', false: 's'}[up]
			want--
		}
	}
	if f < floorCount {
		add(true, 2+rng.Intn(2))
	}
	if f > 1 {
		add(false, 1+rng.Intn(2))
	}
	for _, s := range m.stairs {
		if s.Up {
			m.stairX, m.stairY = s.X, s.Y
			break
		}
	}
}

func switchFloor(f int) bool {
	if f < 1 {
		return false
	}
	if gameMap.width > 0 || len(worldFloors) > 0 {
		gameMap.doors = append([]Door{}, doors...)
		worldFloors[currentFloor] = gameMap
		floorDoors[currentFloor] = append([]Door{}, doors...)
	}
	if m, ok := worldFloors[f]; ok {
		gameMap = m
	} else {
		size := defaultFloorSize
		if size < 7 {
			size = 200
		}
		gameMap = createFloor(f, size, 0)
		worldFloors[f] = gameMap
	}
	doors = append([]Door{}, gameMap.doors...)
	if len(doors) == 0 {
		doors = append([]Door{}, floorDoors[f]...)
		gameMap.doors = append([]Door{}, doors...)
	}
	currentFloor = f
	if gameMap.width > 0 && isBlocked(int(player.x), int(player.y)) {
		player.x = float64(gameMap.startX) + 0.5
		player.y = float64(gameMap.startY) + 0.5
	}
	return true
}

func enterFloor(f int) {
	switchFloor(f)
}

func stairAt(x, y int) (bool, bool) {
	if gameMap.InBounds(x, y) {
		switch gameMap.Cell(x, y) {
		case 'S':
			return true, true
		case 's':
			return true, false
		}
	}
	for _, s := range gameMap.stairs {
		if s.X == x && s.Y == y {
			return true, s.Up
		}
	}
	return false, false
}

func cmdLevel(args []string) (string, int) {
	if len(args) == 0 {
		var out []string
		out = append(out, fmt.Sprintf("Floors %d, default %dx%d, generator %s, core %s", floorCount, defaultFloorSize, defaultFloorSize, generatorName(activeGenerator), map[bool]string{true: "taken", false: "at top floor"}[coreTaken]))
		for f := 1; f <= floorCount; f++ {
			out = append(out, floorLabel(f))
		}
		return strings.Join(out, "\n"), 0
	}
	switch strings.ToLower(args[0]) {
	case "new", "size":
		if len(args) < 3 {
			return "Usage: level new <floor> <size>", 1
		}
		f, err1 := strconv.Atoi(args[1])
		size, err2 := strconv.Atoi(args[2])
		if err1 != nil || err2 != nil || f < 1 || size < 7 {
			return "Floor and size must be integers >= 1 and >= 7", 1
		}
		worldFloors[f] = createFloor(f, size, 0)
		floorDoors[f] = nil
		if f > floorCount {
			floorCount = f
		}
		if f == currentFloor {
			gameMap = worldFloors[f]
			doors = append([]Door{}, gameMap.doors...)
		}
		return fmt.Sprintf("Floor %d generated at %dx%d", f, size, size), 0
	case "save":
		if len(args) < 2 {
			return "Usage: level save <floor> [name]", 1
		}
		f, err := strconv.Atoi(args[1])
		if err != nil || f < 1 {
			return "Floor must be a positive integer", 1
		}
		name := joinArgs(args[2:])
		if name == "" {
			name = fmt.Sprintf("floor%d", f)
		}
		out, code := saveSingleFloor(f, name)
		return out, code
	case "load":
		if len(args) < 2 {
			return "Usage: level load <name> [floor]", 1
		}
		name := args[1]
		f := currentFloor
		if len(args) > 2 {
			if n, err := strconv.Atoi(args[2]); err == nil && n >= 1 {
				f = n
			}
		}
		out, code := loadSingleFloor(name, f)
		return out, code
	default:
		f, err := strconv.Atoi(args[0])
		if err != nil || f < 1 {
			return "Usage: level [n|new <floor> <size>|save <floor> [name]|load <name> [floor]]", 1
		}
		if !switchFloor(f) {
			return "Invalid floor", 1
		}
		return fmt.Sprintf("Elevator arrived at floor %d", currentFloor), 0
	}
}

func placeStairAt(x, y int, up bool) (string, int) {
	if !gameMap.InBounds(x, y) {
		return fmt.Sprintf("(%d,%d) is outside the map", x, y), 1
	}
	if gameMap.isWall(x, y) || gameMap.EggAt(x, y) != 0 || doorIdxAt(x, y) >= 0 {
		return fmt.Sprintf("(%d,%d) cannot hold a stair", x, y), 1
	}
	if _, exists, ok := hasStairAt(x, y); ok {
		return fmt.Sprintf("(%d,%d) already has a %s stair", x, y, map[bool]string{true: "up", false: "down"}[exists]), 1
	}
	gameMap.SetCell(x, y, map[bool]byte{true: 'S', false: 's'}[up])
	gameMap.stairs = append(gameMap.stairs, Stair{X: x, Y: y, Up: up})
	if up {
		gameMap.stairX, gameMap.stairY = x, y
	}
	return fmt.Sprintf("%s stair placed at (%d,%d)", map[bool]string{true: "Up", false: "Down"}[up], x, y), 0
}

func hasStairAt(x, y int) (bool, bool, bool) {
	for i := range gameMap.stairs {
		if gameMap.stairs[i].X == x && gameMap.stairs[i].Y == y {
			return gameMap.stairs[i].Up, gameMap.stairs[i].Up, true
		}
	}
	if !gameMap.InBounds(x, y) {
		return false, false, false
	}
	switch gameMap.Cell(x, y) {
	case 'S':
		return true, true, true
	case 's':
		return false, false, true
	}
	return false, false, false
}

func cmdStairs(args []string) (string, int) {
	if len(args) == 0 || args[0] == "up" || args[0] == "down" {
		up := true
		if len(args) > 0 && args[0] == "down" {
			up = false
		}
		x, y, ok := frontCell()
		if !ok {
			return "No position ahead to place", 1
		}
		return placeStairAt(x, y, up)
	}
	switch strings.ToLower(args[0]) {
	case "list":
		if len(gameMap.stairs) == 0 {
			return "No stairs", 0
		}
		var out []string
		for i, st := range gameMap.stairs {
			out = append(out, fmt.Sprintf("#%d %s stair (%d,%d)", i, map[bool]string{true: "up", false: "down"}[st.Up], st.X, st.Y))
		}
		return strings.Join(out, "\n"), 0
	case "clear":
		if gameMap.infinite {
			return "Cannot clear stairs in an infinite world", 1
		}
		n := 0
		for _, st := range gameMap.stairs {
			if gameMap.InBounds(st.X, st.Y) && (gameMap.Cell(st.X, st.Y) == 'S' || gameMap.Cell(st.X, st.Y) == 's') {
				gameMap.SetCell(st.X, st.Y, ' ')
				n++
			}
		}
		gameMap.stairs = nil
		gameMap.stairX, gameMap.stairY = -1, -1
		return fmt.Sprintf("Cleared %d stairs", n), 0
	default:
		return "Usage: stairs [up|down|list|clear]", 1
	}
}

func (m *Map) addRandomDoors(f int) {
	if m.infinite || m.width < 9 || m.height < 9 {
		return
	}
	rng := rand.New(rand.NewSource(m.seed ^ int64(f)*0x85EBCA6B))
	m.doors = nil
	var candidates [][2]int
	for y := 1; y < m.height-1; y++ {
		for x := 1; x < m.width-1; x++ {
			if m.Cell(x, y) != ' ' || m.EggAt(x, y) != 0 {
				continue
			}
			if absInt(x-m.startX)+absInt(y-m.startY) < 8 {
				continue
			}
			open := 0
			for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				if m.InBounds(x+d[0], y+d[1]) && m.Cell(x+d[0], y+d[1]) == ' ' {
					open++
				}
			}
			if open != 2 {
				continue
			}
			candidates = append(candidates, [2]int{x, y})
			if rng.Float64() >= 0.04 {
				continue
			}
			tooClose := false
			for _, door := range m.doors {
				if absInt(door.X-x)+absInt(door.Y-y) < 3 {
					tooClose = true
					break
				}
			}
			if !tooClose {
				m.doors = append(m.doors, Door{X: x, Y: y})
			}
		}
	}
	if len(m.doors) == 0 && len(candidates) > 0 {
		c := candidates[rng.Intn(len(candidates))]
		m.doors = append(m.doors, Door{X: c[0], Y: c[1]})
	}
	var kept []Door
	for _, door := range m.doors {
		onStair := false
		for _, st := range m.stairs {
			if st.X == door.X && st.Y == door.Y {
				onStair = true
				break
			}
		}
		if !onStair {
			kept = append(kept, door)
		}
	}
	m.doors = kept
}
