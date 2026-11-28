package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRAMAPV4RoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)

	oldMap, oldFloor, oldShards := gameMap, currentFloor, shards
	oldFOV, oldMini, oldStyle := settings.FOV, settings.showMinimap, wallStyle
	oldImages := wallImages
	oldMusic, oldMusicName := gameMusic, gameMusicName
	defer func() {
		gameMap, currentFloor, shards = oldMap, oldFloor, oldShards
		settings.FOV, settings.showMinimap, wallStyle = oldFOV, oldMini, oldStyle
		wallImages = oldImages
		gameMusic, gameMusicName = oldMusic, oldMusicName
	}()

	gameMap.regenSeed(51, 61)
	player.init(3.5, 5.5)
	player.angle = 1.25
	player.pitch = 0.2
	player.camHeight = 0.3
	currentFloor = 4
	shards = [shardCount]bool{}
	shards[0], shards[3] = true, true
	settings.FOV = 1.3
	settings.showMinimap = true
	wallStyle = 1 % len(wallPalettes)
	gameMap.explored[10] = 1
	gameMap.eggClaimed[11] = 1
	wallImages = []WallImage{{X: 2, Y: 3, W: 2, H: 1, Lines: []string{"AB"}, Runes: [][]rune{{'A', 'B'}}}}
	musicPath := filepath.Join(dir, "theme.bin")
	if err := os.WriteFile(musicPath, []byte("MUSIC-BYTES"), 0644); err != nil {
		t.Fatal(err)
	}
	if out, code := cmdMusic([]string{"load", musicPath}); code != 0 || !strings.Contains(out, "theme.bin") {
		t.Fatalf("music load failed: %q code=%d", out, code)
	}

	if out, code := cmdSave([]string{"v4test"}); code != 0 {
		t.Fatalf("save failed: %s", out)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "v4test.rmap"))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 6 || raw[5] != rmapVersion {
		t.Fatalf("expected RAMAP v%d, got %d", rmapVersion, raw[5])
	}

	gameMap.regenSeed(51, 99)
	player.init(1.5, 1.5)
	shards = [shardCount]bool{}
	settings.FOV = 1.0
	settings.showMinimap = false
	wallImages = nil
	gameMusic, gameMusicName = nil, ""
	if out, code := cmdLoad([]string{"v4test"}); code != 0 {
		t.Fatalf("load failed: %s", out)
	}
	if currentFloor != 4 || player.x != 3.5 || player.y != 5.5 || mathAbsDiff(player.angle, 1.25) > 1e-9 {
		t.Fatalf("player/floor not restored: floor=%d x=%.2f y=%.2f a=%.2f", currentFloor, player.x, player.y, player.angle)
	}
	if shardProgress() != 2 || !shards[0] || !shards[3] {
		t.Fatalf("shards not restored: %v", shards)
	}
	if mathAbsDiff(settings.FOV, 1.3) > 1e-9 || !settings.showMinimap {
		t.Fatalf("settings not restored: FOV=%.2f minimap=%v", settings.FOV, settings.showMinimap)
	}
	if gameMap.explored[10] != 1 || gameMap.eggClaimed[11] != 1 {
		t.Fatal("explored/claimed not restored")
	}
	if len(wallImages) != 1 || strings.Join(wallImages[0].Lines, "") != "AB" {
		t.Fatalf("media not restored: %+v", wallImages)
	}
	if string(gameMusic) != "MUSIC-BYTES" || gameMusicName != "theme.bin" {
		t.Fatalf("music not restored: %q %q", gameMusicName, gameMusic)
	}
}

func mathAbsDiff(a, b float64) float64 {
	if a > b {
		return a - b
	}
	return b - a
}

func TestRenameSave(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	if out, code := cmdSave([]string{"oldname"}); code != 0 {
		t.Fatalf("save failed: %s", out)
	}
	if out, code := cmdRename([]string{"oldname", "newname"}); code != 0 {
		t.Fatalf("rename failed: %s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "oldname.rmap")); err == nil {
		t.Fatal("old file still exists")
	}
	if _, err := os.Stat(filepath.Join(dir, "newname.rmap")); err != nil {
		t.Fatalf("new file missing: %v", err)
	}
}
