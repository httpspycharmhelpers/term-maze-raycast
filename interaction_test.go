package main

import "testing"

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
