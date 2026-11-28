package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssetAndMapModTypes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	worldSnap := snapshotWorldTest()
	oldMods, oldActive, oldPack, oldModStyle := installedMods, activeNPCs, activeModPack, modUIStyle
	oldSaved := savedGameState
	defer func() {
		restoreWorldTest(worldSnap)
		installedMods, activeNPCs, activeModPack, modUIStyle = oldMods, oldActive, oldPack, oldModStyle
		savedGameState = oldSaved
	}()

	worldMode = false
	gameMap.regenSeed(31, 77)
	player.init(float64(gameMap.startX)+0.5, float64(gameMap.startY)+0.5)
	if out, code := cmdSave([]string{"modbase"}); code != 0 {
		t.Fatalf("base save failed: %s", out)
	}
	data, err := os.ReadFile(filepath.Join(home, "modbase.rmap"))
	if err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(home, "mappack.zip")
	writeZip(t, zipPath, map[string]string{
		"manifest":     "type: map\nname: Map Pack\nversion: 1.0\nworld: world.rmap\ngame: term-maze-raycast\napi: 1\n",
		"res/init.r":   "style=bracket\nnpcs=npcs.txt\n",
		"res/npcs.txt": "Guide|3|3|Welcome to the map pack\n",
		"world.rmap":   string(data),
	})

	if out, code := cmdMod([]string{"install", zipPath}); code != 0 {
		t.Fatalf("install failed: %s", out)
	}
	if activeUIStyle() != 1 {
		t.Fatalf("asset UI style not applied: %d", activeUIStyle())
	}
	info, code := cmdMod([]string{"info", "mappack"})
	if code != 0 || !strings.Contains(info, "Type=map") || !strings.Contains(info, "NPCs=1") {
		t.Fatalf("bad mod info: %q code=%d", info, code)
	}
	beforeX := player.x
	if out, code := cmdMod([]string{"use", "mappack"}); code != 0 {
		t.Fatalf("map mod use failed: %s", out)
	}
	if len(activeNPCs) != 1 || activeNPCs[0].Name != "Guide" || activeModPack != "mappack" {
		t.Fatalf("npcs not loaded: %+v pack=%q", activeNPCs, activeModPack)
	}
	player.x += 5
	if out, code := cmdMod([]string{"exit"}); code != 0 {
		t.Fatalf("mod exit failed: %s", out)
	}
	if activeModPack != "" || len(activeNPCs) != 0 {
		t.Fatal("map mod state not cleared")
	}
	if player.x != beforeX {
		t.Fatalf("player not restored: before=%.2f after=%.2f", beforeX, player.x)
	}
}
