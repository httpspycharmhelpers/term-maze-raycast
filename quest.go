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

var stairLock bool
var gameWon bool

func nextShardIndex() int {
	for i := range shards {
		if !shards[i] {
			return i
		}
	}
	return -1
}

func interactEggWall() bool {
	if interactNPC() || interactCore() {
		return true
	}
	tx := int(player.x + math.Sin(player.angle))
	ty := int(player.y + math.Cos(player.angle))
	if !gameMap.InBounds(tx, ty) || gameMap.EggAt(tx, ty) == 0 {
		setStatus("No egg wall ahead")
		return false
	}
	if gameMap.ClaimedAt(tx, ty) != 0 {
		setStatus("This wall was already searched")
		return true
	}
	gameMap.SetClaimed(tx, ty, 1)
	if rand.Float64() >= 0.03 {
		setStatus(fmt.Sprintf("Nothing in this wall... (%d/%d shards)", shardProgress(), shardCount))
		return true
	}
	idx := nextShardIndex()
	if idx < 0 {
		setStatus("All relic shards found; take the world core")
		return true
	}
	shards[idx] = true
	msg := fmt.Sprintf("Shard %d/%d found!", shardProgress(), shardCount)
	if shardProgress() == shardCount {
		msg += " ALL SHARDS FOUND - take the world core"
	}
	setStatus(msg)
	return true
}

func interactNPC() bool {
	for _, npc := range allNPCs() {
		dx := player.x - float64(npc.X)
		dy := player.y - float64(npc.Y)
		if dx*dx+dy*dy > 4 {
			continue
		}
		setStatus(npc.Name + ": " + npc.Dialogue)
		return true
	}
	return false
}

func interactCore() bool {
	if !gameMap.hasCore || coreTaken || gameWon {
		return false
	}
	dx := player.x - float64(gameMap.coreX)
	dy := player.y - float64(gameMap.coreY)
	if dx*dx+dy*dy > 4 {
		return false
	}
	coreTaken = true
	gameWon = true
	setStatus("WORLD CORE TAKEN - YOU WIN!")
	return true
}

func onStair() {
	if stairLock {
		return
	}
	_, up := stairAt(int(player.x), int(player.y))
	target := currentFloor + map[bool]int{true: 1, false: -1}[up]
	if target < 1 || target > floorCount {
		setStatus(fmt.Sprintf("No %s stair here", map[bool]string{true: "higher", false: "lower"}[up]))
		stairLock = true
		return
	}
	switchFloor(target)
	stairLock = true
	setStatus(fmt.Sprintf("Stairs %s: floor %d, shards %d/%d", map[bool]string{true: "up", false: "down"}[up], currentFloor, shardProgress(), shardCount))
}
