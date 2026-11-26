package main

import (
	"math"
	"testing"
)

func TestStairGenerationAndTravel(t *testing.T) {
	oldMap, oldFloor := gameMap, currentFloor
	defer func() { gameMap, currentFloor = oldMap, oldFloor }()
	gameMap.regenSeed(51, 61)
	if gameMap.stairX < 0 || gameMap.stairY < 0 {
		t.Fatal("no stair generated")
	}
	idx := gameMap.stairY*gameMap.width + gameMap.stairX
	if gameMap.grid[idx] != 'S' {
		t.Fatalf("stair cell is %q", gameMap.grid[idx])
	}
	currentFloor = 1
	player.init(float64(gameMap.stairX)+0.5, float64(gameMap.stairY)+0.5)
	updatePlayer(0)
	if currentFloor != 2 {
		t.Fatalf("stair did not advance floor: %d", currentFloor)
	}
}

func TestEggWallShardChance(t *testing.T) {
	oldMap, oldFloor, oldShards := gameMap, currentFloor, shards
	defer func() { gameMap, currentFloor, shards = oldMap, oldFloor, oldShards }()
	m := &Map{width: 7, height: 7, grid: make([]byte, 49), egg: make([]int, 49), eggClaimed: make([]byte, 49), explored: make([]byte, 49), startX: 1, startY: 1}
	for i := range m.grid {
		m.grid[i] = '#'
	}
	m.grid[1*7+1] = ' '
	m.grid[1*7+2] = ' '
	m.egg[1*7+2] = 5
	gameMap = *m
	currentFloor = 1
	shards = [shardCount]bool{}
	player.init(1.5, 1.5)
	player.angle = math.Pi / 2
	for i := 0; i < 5000 && !shards[0]; i++ {
		gameMap.eggClaimed[1*7+2] = 0
		interactEggWall()
	}
	if !shards[0] || shardProgress() != 1 {
		t.Fatalf("no shard after 5000 rolls: %v", shards)
	}
}
