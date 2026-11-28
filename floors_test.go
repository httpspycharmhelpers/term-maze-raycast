package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type worldTestSnapshot struct {
	gameMap         Map
	currentFloor    int
	worldFloors     map[int]Map
	floorDoors      map[int][]Door
	doors           []Door
	floorCount      int
	defaultSize     int
	coreTaken       bool
	gameWon         bool
	worldMode       bool
	shards          [shardCount]bool
	player          Player
	mazeSize        int
	wallStyle       int
	wallImages      []WallImage
	videos          []Video
	settings        Settings
	stairLock       bool
	requestedFloors int
}

func snapshotWorldTest() worldTestSnapshot {
	return worldTestSnapshot{
		gameMap: gameMap, currentFloor: currentFloor,
		worldFloors: worldFloors, floorDoors: floorDoors, doors: doors,
		floorCount: floorCount, defaultSize: defaultFloorSize,
		coreTaken: coreTaken, gameWon: gameWon, worldMode: worldMode,
		shards: shards, player: player, mazeSize: mazeSize,
		wallStyle: wallStyle, wallImages: wallImages, videos: videos,
		settings: settings, stairLock: stairLock, requestedFloors: requestedFloors,
	}
}

func restoreWorldTest(s worldTestSnapshot) {
	gameMap, currentFloor = s.gameMap, s.currentFloor
	worldFloors, floorDoors, doors = s.worldFloors, s.floorDoors, s.doors
	floorCount, defaultFloorSize = s.floorCount, s.defaultSize
	coreTaken, gameWon, worldMode = s.coreTaken, s.gameWon, s.worldMode
	shards, player, mazeSize = s.shards, s.player, s.mazeSize
	wallStyle, wallImages, videos = s.wallStyle, s.wallImages, s.videos
	settings, stairLock, requestedFloors = s.settings, s.stairLock, s.requestedFloors
}

func TestMultiFloorDefaults(t *testing.T) {
	snap := snapshotWorldTest()
	defer restoreWorldTest(snap)

	initWorld(31, 3, 1234)
	if floorCount != 3 || defaultFloorSize != 31 || currentFloor != 1 {
		t.Fatalf("bad defaults: floors=%d size=%d floor=%d", floorCount, defaultFloorSize, currentFloor)
	}
	if gameMap.width != 31 || gameMap.height != 31 {
		t.Fatalf("bad map size: %dx%d", gameMap.width, gameMap.height)
	}
	if len(gameMap.stairs) == 0 {
		t.Fatal("no stairs on floor 1")
	}
	if out, code := cmdLevel([]string{"3"}); code != 0 {
		t.Fatalf("travel failed: %s", out)
	}
	if !gameMap.hasCore || gameMap.Cell(gameMap.coreX, gameMap.coreY) != 'C' {
		t.Fatal("top floor has no world core")
	}
	if out, code := cmdLevel([]string{"new", "4", "21"}); code != 0 {
		t.Fatalf("new floor failed: %s", out)
	}
	if m, ok := worldFloors[4]; !ok || m.width != 21 {
		t.Fatalf("new floor not stored: %+v", worldFloors[4])
	}
}

func TestWorldSaveVisitedFloors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	snap := snapshotWorldTest()
	defer restoreWorldTest(snap)

	initWorld(31, 3, 4321)
	cmdLevel([]string{"2"})
	player.x, player.y = 7.5, 9.5
	if out, code := cmdSave([]string{"multi"}); code != 0 {
		t.Fatalf("save failed: %s", out)
	}
	raw, err := os.ReadFile(filepath.Join(home, "multi.rmap"))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 6 || raw[5] != worldVersion {
		t.Fatalf("expected world v%x, got %x", worldVersion, raw[5])
	}
	initWorld(21, 1, 99)
	if out, code := cmdLoad([]string{"multi"}); code != 0 {
		t.Fatalf("load failed: %s", out)
	}
	if floorCount != 3 || currentFloor != 2 {
		t.Fatalf("bad restore: floors=%d floor=%d", floorCount, currentFloor)
	}
	if len(worldFloors) != 2 {
		t.Fatalf("expected 2 visited floors, got %d", len(worldFloors))
	}
	if math.Abs(player.x-7.5) > 1e-9 || math.Abs(player.y-9.5) > 1e-9 {
		t.Fatalf("player not restored: %.2f %.2f", player.x, player.y)
	}
}

func TestCoreWin(t *testing.T) {
	snap := snapshotWorldTest()
	defer restoreWorldTest(snap)

	initWorld(31, 3, 777)
	cmdLevel([]string{"3"})
	player.x = float64(gameMap.coreX) + 0.5
	player.y = float64(gameMap.coreY) + 0.5
	if !interactCore() || !coreTaken || !gameWon {
		t.Fatal("core did not trigger win")
	}
}

func TestStairsCommand(t *testing.T) {
	snap := snapshotWorldTest()
	defer restoreWorldTest(snap)

	gameMap.regenSeed(51, 61)
	gameMap.stairs = nil
	gameMap.stairX, gameMap.stairY = -1, -1
	player.init(float64(gameMap.startX), float64(gameMap.startY))
	player.angle = math.Pi / 2
	x, y, ok := frontCell()
	if !ok {
		t.Fatal("no front cell")
	}
	gameMap.SetCell(x, y, ' ')
	if out, code := cmdStairs([]string{"down"}); code != 0 {
		t.Fatalf("stairs down failed: %s", out)
	}
	if out, code := cmdStairs([]string{"list"}); code != 0 || !strings.Contains(out, "down stair") {
		t.Fatalf("stairs list failed: %q code=%d", out, code)
	}
}

func TestDefaultWorldStairTravel(t *testing.T) {
	snap := snapshotWorldTest()
	defer restoreWorldTest(snap)

	initWorld(31, 2, 4242)
	stairLock = false
	var up *Stair
	for i := range gameMap.stairs {
		if gameMap.stairs[i].Up {
			up = &gameMap.stairs[i]
			break
		}
	}
	if up == nil {
		t.Fatal("floor 1 has no up stair")
	}
	player.init(float64(up.X)+0.5, float64(up.Y)+0.5)
	updatePlayer(0)
	if currentFloor != 2 {
		t.Fatalf("stair did not move to floor 2: %d", currentFloor)
	}
	if len(worldFloors) < 2 {
		t.Fatalf("visited floors not kept: %d", len(worldFloors))
	}
	if !gameMap.hasCore {
		t.Fatal("top floor has no core")
	}
	if out, _ := cmdWhere(nil); !strings.Contains(out, "Floor 2/2") {
		t.Fatalf("where does not show floors: %s", out)
	}
}

func TestToggleDoorAheadWithFive(t *testing.T) {
	snap := snapshotWorldTest()
	defer restoreWorldTest(snap)

	m := Map{width: 9, height: 9, grid: make([]byte, 81), egg: make([]int, 81), eggClaimed: make([]byte, 81), explored: make([]byte, 81), startX: 3, startY: 3}
	for i := range m.grid {
		m.grid[i] = ' '
	}
	gameMap = m
	doors = []Door{{X: 4, Y: 3}}
	gameMap.doors = append([]Door{}, doors...)
	player.init(3.5, 3.5)
	player.angle = math.Pi / 2
	if !toggleDoorAhead() || !doors[0].Open {
		t.Fatalf("5 did not open door: %+v", doors)
	}
	if !toggleDoorAhead() || doors[0].Open {
		t.Fatalf("5 did not close door: %+v", doors)
	}
	if gameMap.doors[0].Open {
		t.Fatalf("door state not synced to map: %+v", gameMap.doors)
	}
}

func TestLevelManagementNewSizeSwitchSaveLoad(t *testing.T) {
	snap := snapshotWorldTest()
	defer restoreWorldTest(snap)
	t.Setenv("HOME", t.TempDir())

	initWorld(31, 2, 4242)
	if out, code := cmdLevel([]string{"new", "4", "25"}); code != 0 || !strings.Contains(out, "4 generated at 25x25") {
		t.Fatalf("level new failed: %q code=%d", out, code)
	}
	if floorCount != 4 || worldFloors[4].width != 25 {
		t.Fatalf("new floor not recorded: floors=%d size=%d", floorCount, worldFloors[4].width)
	}
	if out, code := cmdLevel([]string{"4"}); code != 0 || !strings.Contains(out, "floor 4") {
		t.Fatalf("level switch failed: %q code=%d", out, code)
	}
	if currentFloor != 4 || gameMap.width != 25 {
		t.Fatalf("switch did not load new size: floor=%d size=%d", currentFloor, gameMap.width)
	}
	if out, code := cmdLevel([]string{"save", "4", "f4"}); code != 0 || !strings.Contains(out, "floor 4") {
		t.Fatalf("level save failed: %q code=%d", out, code)
	}
	worldFloors[4] = createFloor(4, 31, 4242)
	if out, code := cmdLevel([]string{"load", "f4", "4"}); code != 0 || !strings.Contains(out, "floor 4") {
		t.Fatalf("level load failed: %q code=%d", out, code)
	}
	if worldFloors[4].width != 25 {
		t.Fatalf("loaded floor size not restored: %d", worldFloors[4].width)
	}
	if out, code := cmdNewWorld([]string{"41", "6"}); code != 0 || !strings.Contains(out, "New world: 6 floors 41x41") {
		t.Fatalf("new with size and floors failed: %q code=%d", out, code)
	}
	if floorCount != 6 || gameMap.width != 41 {
		t.Fatalf("new args ignored: floors=%d size=%d", floorCount, gameMap.width)
	}
}
