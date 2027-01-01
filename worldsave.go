package main

import (
	"bytes"
	"encoding/binary"
	"encoding/gob"
	"fmt"
	"os"
	"path/filepath"
)

type savedPlayerState struct {
	X, Y, Angle, Pitch, CamHeight float64
}

type savedSettingsState struct {
	FOV         float64
	ShowMinimap bool
}

type floorSaveData struct {
	Width, Height int
	Seed          int64
	Grid          []byte
	Egg           []int
	EggClaimed    []byte
	Explored      []byte
	Stairs        []Stair
	Doors         []Door
	StairX        int
	StairY        int
	CoreX         int
	CoreY         int
	HasCore       bool
	StartX        int
	StartY        int
	Generator     uint8
}

type worldSaveData struct {
	FloorCount   int
	DefaultSize  int
	CurrentFloor int
	CoreTaken    bool
	Floors       map[int]floorSaveData
	Doors        map[int][]Door
	Shards       []bool
	Player       savedPlayerState
	Settings     savedSettingsState
	WallStyle    int
	Media        []byte
	Generator    uint8
}

func encodeFloor(m Map) floorSaveData {
	return floorSaveData{
		Width:      m.width,
		Height:     m.height,
		Seed:       m.seed,
		Grid:       append([]byte{}, m.grid...),
		Egg:        append([]int{}, m.egg...),
		EggClaimed: append([]byte{}, m.eggClaimed...),
		Explored:   append([]byte{}, m.explored...),
		Stairs:     append([]Stair{}, m.stairs...),
		Doors:      append([]Door{}, m.doors...),
		StairX:     m.stairX,
		StairY:     m.stairY,
		CoreX:      m.coreX,
		CoreY:      m.coreY,
		HasCore:    m.hasCore,
		StartX:     m.startX,
		StartY:     m.startY,
		Generator:  uint8(m.generator),
	}
}

func decodeFloor(d floorSaveData) Map {
	m := Map{
		width:      d.Width,
		height:     d.Height,
		grid:       append([]byte{}, d.Grid...),
		seed:       d.Seed,
		egg:        append([]int{}, d.Egg...),
		eggClaimed: append([]byte{}, d.EggClaimed...),
		explored:   append([]byte{}, d.Explored...),
		stairX:     d.StairX,
		stairY:     d.StairY,
		stairs:     append([]Stair{}, d.Stairs...),
		coreX:      d.CoreX,
		coreY:      d.CoreY,
		hasCore:    d.HasCore,
		startX:     d.StartX,
		startY:     d.StartY,
		generator:  mapGenerator(d.Generator),
	}
	if m.coreX == 0 && m.coreY == 0 && m.hasCore {
		m.coreX, m.coreY = -1, -1
	}
	return m
}

func writeWorldSave(p string) (string, int) {
	worldFloors[currentFloor] = gameMap
	floorDoors[currentFloor] = append([]Door{}, doors...)
	data := worldSaveData{
		FloorCount:   floorCount,
		DefaultSize:  defaultFloorSize,
		CurrentFloor: currentFloor,
		CoreTaken:    coreTaken,
		Floors:       make(map[int]floorSaveData),
		Doors:        make(map[int][]Door),
		Shards:       append([]bool{}, shards[:]...),
		Player:       savedPlayerState{X: player.x, Y: player.y, Angle: player.angle, Pitch: player.pitch, CamHeight: player.camHeight},
		Settings:     savedSettingsState{FOV: settings.FOV, ShowMinimap: settings.showMinimap},
		WallStyle:    wallStyle,
		Media:        snapshotMedia(),
		Generator:    uint8(activeGenerator),
	}
	for f, m := range worldFloors {
		if m.infinite {
			continue
		}
		data.Floors[f] = encodeFloor(m)
		data.Doors[f] = append([]Door{}, m.doors...)
	}
	var body bytes.Buffer
	if err := gob.NewEncoder(&body).Encode(data); err != nil {
		return "Save failed: " + err.Error(), 1
	}
	buf := make([]byte, 22)
	copy(buf, rmapMagic)
	buf[5] = worldVersion
	binary.LittleEndian.PutUint64(buf[6:], uint64(gameMap.seed))
	buf = append(buf, body.Bytes()...)
	if err := writeFileAtomic(p, buf); err != nil {
		return "Save failed: " + err.Error(), 1
	}
	return fmt.Sprintf("Saved %s (RAMAP world v5: %d visited floors, floor %d)", filepath.Base(p), len(data.Floors), currentFloor), 0
}

func loadWorldSave(data []byte) (string, int) {
	if len(data) < 23 {
		return "Incomplete RAMAP world save", 1
	}
	var ws worldSaveData
	if err := gob.NewDecoder(bytes.NewReader(data[22:])).Decode(&ws); err != nil {
		return "Cannot decode RAMAP world save: " + err.Error(), 1
	}
	switch mapGenerator(ws.Generator) {
	case genLevel0, genRooms, genWonders, genMaze:
		activeGenerator = mapGenerator(ws.Generator)
	default:
		activeGenerator = genMaze
	}
	worldFloors = floorSaveDataToMap(ws.Floors)
	worldMode = true
	floorDoors = make(map[int][]Door, len(ws.Doors))
	for f, ds := range ws.Doors {
		floorDoors[f] = append([]Door{}, ds...)
	}
	floorCount = ws.FloorCount
	if floorCount < 1 {
		floorCount = 1
	}
	defaultFloorSize = ws.DefaultSize
	if defaultFloorSize < 7 {
		defaultFloorSize = 200
	}
	coreTaken = ws.CoreTaken
	currentFloor = ws.CurrentFloor
	if currentFloor < 1 {
		currentFloor = 1
	}
	player.x, player.y = ws.Player.X, ws.Player.Y
	player.angle, player.pitch, player.camHeight = ws.Player.Angle, ws.Player.Pitch, ws.Player.CamHeight
	settings.FOV, settings.showMinimap = ws.Settings.FOV, ws.Settings.ShowMinimap
	wallStyle = ws.WallStyle
	if wallStyle < 0 || wallStyle >= len(wallPalettes) {
		wallStyle = 0
	}
	for i := range shards {
		if i < len(ws.Shards) {
			shards[i] = ws.Shards[i]
		} else {
			shards[i] = false
		}
	}
	if len(ws.Media) > 0 {
		restoreMedia(ws.Media)
	} else {
		wallImages, videos = nil, nil
	}
	m, ok := worldFloors[currentFloor]
	if !ok {
		return "World save has no active floor", 1
	}
	gameMap = m
	doors = append([]Door{}, gameMap.doors...)
	if len(doors) == 0 {
		doors = append([]Door{}, floorDoors[currentFloor]...)
		gameMap.doors = append([]Door{}, doors...)
	}
	openMode = false
	return fmt.Sprintf("Loaded world (%d visited floors, floor %d)", len(worldFloors), currentFloor), 0
}

func floorSaveDataToMap(src map[int]floorSaveData) map[int]Map {
	out := make(map[int]Map, len(src))
	for f, d := range src {
		out[f] = decodeFloor(d)
	}
	return out
}

func saveSingleFloor(f int, name string) (string, int) {
	m, ok := worldFloors[f]
	if !ok {
		if f == currentFloor && gameMap.width > 0 {
			m = gameMap
		} else {
			return fmt.Sprintf("Floor %d has not been explored", f), 1
		}
	}
	p, err := savePath(name)
	if err != nil {
		return err.Error(), 1
	}
	oldMap, oldFloor, oldDoors := gameMap, currentFloor, doors
	defer func() { gameMap, currentFloor, doors = oldMap, oldFloor, oldDoors }()
	gameMap, currentFloor, doors = m, f, floorDoors[f]
	out, code := writeRAMAPV4(p)
	if code == 0 {
		return fmt.Sprintf("Saved floor %d to %s", f, filepath.Base(p)), 0
	}
	return out, code
}

func loadSingleFloor(name string, f int) (string, int) {
	if f < 1 {
		return "Floor must be a positive integer", 1
	}
	p, err := savePath(name)
	if err != nil {
		return err.Error(), 1
	}
	oldMap, oldFloor, oldDoors := gameMap, currentFloor, doors
	oldPlayer, oldSettings, oldShards := player, settings, shards
	oldStyle, oldImages, oldVideos := wallStyle, wallImages, videos
	oldOpen, oldCore := openMode, coreTaken
	out, code := loadSaveFromPath(p)
	if code != 0 {
		return out, code
	}
	m, ds := gameMap, append([]Door{}, doors...)
	gameMap, currentFloor, doors = oldMap, oldFloor, oldDoors
	player, settings, shards = oldPlayer, oldSettings, oldShards
	wallStyle, wallImages, videos = oldStyle, oldImages, oldVideos
	openMode, coreTaken = oldOpen, oldCore
	worldFloors[f] = m
	floorDoors[f] = ds
	if f == currentFloor {
		gameMap = m
		doors = append([]Door{}, ds...)
	}
	if f > floorCount {
		floorCount = f
	}
	return fmt.Sprintf("Loaded floor %d from %s (player state kept)", f, filepath.Base(p)), 0
}

func writeFileAtomic(p string, buf []byte) error {
	return os.WriteFile(p, buf, 0644)
}
