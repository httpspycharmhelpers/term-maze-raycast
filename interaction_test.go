package main

import (
	"math"
	"testing"
)

func TestKey5OpensFullscreenWallMedia(t *testing.T) {
	snap := snapshotWorldTest()
	defer restoreWorldTest(snap)
	oldImages, oldVideos := wallImages, videos
	oldFullscreen := fullscreenMediaOn
	defer func() {
		wallImages, videos = oldImages, oldVideos
		fullscreenMediaOn = oldFullscreen
	}()

	initWorld(20, 1, 7)
	player.x, player.y, player.angle = 5.5, 5.5, 0
	wallImages = []WallImage{makeWallImage([]string{"IMG"}, 5, 6)}
	videos = nil
	fullscreenMediaOn = false

	interactKey5()
	if !fullscreenMediaOn {
		t.Fatal("key 5 did not open fullscreen wall media")
	}
	if currentFullscreenMedia() == nil {
		t.Fatal("fullscreen media frame is missing")
	}
	if !exitFullscreenMedia() || fullscreenMediaOn {
		t.Fatal("ESC exit helper did not close fullscreen media")
	}
}

func TestKey5OpensDoorWithStoryPatchInstalled(t *testing.T) {
	snap := snapshotWorldTest()
	defer restoreWorldTest(snap)
	oldRules := modInteractRules
	oldImages, oldVideos := wallImages, videos
	oldFullscreen := fullscreenMediaOn
	defer func() {
		modInteractRules = oldRules
		wallImages, videos = oldImages, oldVideos
		fullscreenMediaOn = oldFullscreen
	}()

	// story_patch registers a custom interact rule at priority 30.
	applyModInteractRule(&modInteractRule{
		ID: "story_patch", Priority: 30, Target: "custom",
		Action: "src/fragment.sh", Hint: "Chronicle fragment:",
	})
	initWorld(20, 1, 7)
	player.x, player.y, player.angle = 5.5, 5.5, math.Pi/2
	wallImages, videos, fullscreenMediaOn = nil, nil, false
	doors = append(doors, Door{X: 6, Y: 5})
	syncDoors()
	if i := doorIdxAt(6, 5); i < 0 || doors[i].Open {
		t.Fatalf("door not placed closed: %+v", doors)
	}

	interactKey5()
	if i := doorIdxAt(6, 5); i < 0 || !doors[i].Open {
		t.Fatalf("key 5 did not open door with story_patch installed: %+v", doors)
	}
	interactKey5()
	if i := doorIdxAt(6, 5); i < 0 || doors[i].Open {
		t.Fatalf("key 5 did not close door: %+v", doors)
	}
}

func TestKey5DoorWithAllRealMods(t *testing.T) {
	snap := snapshotWorldTest()
	defer restoreWorldTest(snap)
	stopAllProjections()
	oldTheme := currentThemeID
	oldMods := append([]ModInfo{}, installedMods...)
	defer func() {
		stopAllProjections()
		resetModPatches()
		installedMods = oldMods
		currentThemeID = oldTheme
	}()
	scanMods()
	applyMods()
	if len(installedMods) < 4 {
		t.Skip("official example mods not installed in ~/mods")
	}
	initWorld(20, 1, 7)
	player.x, player.y, player.angle = 5.5, 5.5, math.Pi/2
	doors = append(doors, Door{X: 6, Y: 5})
	syncDoors()
	interactKey5()
	if i := doorIdxAt(6, 5); i < 0 || !doors[i].Open {
		t.Fatalf("key 5 did not open door with all installed mods: %+v", doors)
	}
}

func TestKey5SearchesEggWall(t *testing.T) {
	snap := snapshotWorldTest()
	defer restoreWorldTest(snap)
	oldImages, oldVideos := wallImages, videos
	oldFullscreen := fullscreenMediaOn
	defer func() {
		wallImages, videos = oldImages, oldVideos
		fullscreenMediaOn = oldFullscreen
	}()

	initWorld(20, 1, 11)
	player.x, player.y, player.angle = 5.5, 5.5, 0
	wallImages, videos, fullscreenMediaOn = nil, nil, false
	gameMap.SetEgg(5, 6, 1)
	gameMap.SetClaimed(5, 6, 0)

	interactKey5()
	if gameMap.ClaimedAt(5, 6) == 0 {
		t.Fatal("key 5 did not search the egg wall")
	}
}
