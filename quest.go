package main

import (
	"fmt"
	"math"
	"math/rand"
)

const shardCount = 10

var shards [shardCount]bool

func shardProgress() int {
	n := 0
	for _, got := range shards {
		if got {
			n++
		}
	}
	return n
}

func interactEggWall() {
	if currentFloor < 1 || currentFloor > shardCount {
		return
	}
	if shards[currentFloor-1] {
		setStatus(fmt.Sprintf("Floor %d shard already found (%d/%d)", currentFloor, shardProgress(), shardCount))
		return
	}
	tx := int(player.x + math.Sin(player.angle))
	ty := int(player.y + math.Cos(player.angle))
	if tx < 0 || tx >= gameMap.width || ty < 0 || ty >= gameMap.height {
		setStatus("No egg wall ahead")
		return
	}
	idx := ty*gameMap.width + tx
	if idx >= len(gameMap.egg) || gameMap.egg[idx] == 0 {
		setStatus("No egg wall ahead")
		return
	}
	if gameMap.eggClaimed[idx] != 0 {
		setStatus("This wall was already searched")
		return
	}
	if rand.Float64() >= 0.03 {
		setStatus(fmt.Sprintf("Nothing in this wall... (%d/%d shards)", shardProgress(), shardCount))
		return
	}
	gameMap.eggClaimed[idx] = 1
	shards[currentFloor-1] = true
	msg := fmt.Sprintf("Shard %d/%d found on floor %d!", shardProgress(), shardCount, currentFloor)
	if shardProgress() == shardCount {
		msg += " ALL SHARDS FOUND - maze master!"
	}
	setStatus(msg)
}

func onStair() {
	if currentFloor >= shardCount {
		setStatus("Top floor reached")
		return
	}
	enterFloor(currentFloor + 1)
	setStatus(fmt.Sprintf("Stairs up: floor %d, shard %d/%d", currentFloor, shardProgress(), shardCount))
}
