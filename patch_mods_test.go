package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Installs and exercises all four official example patch packs.
// Run with TERM_MAZE_PATCH_TEST=1 (uses real ~/mods).
func TestOfficialPatchPacksInstallAndApply(t *testing.T) {
	if os.Getenv("TERM_MAZE_PATCH_TEST") != "1" {
		t.Skip("set TERM_MAZE_PATCH_TEST=1 to install official example patches into ~/mods")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	stopAllProjections()

	zips := []string{"ui_patch.zip", "story_patch.zip", "structure_patch.zip"}
	for _, z := range zips {
		id := strings.TrimSuffix(z, ".zip")
		_ = os.RemoveAll(filepath.Join(home, "mods", id))
	}
	scanMods()
	saveEnabledMods()

	modsDir, err := filepath.Abs("examples/mods")
	if err != nil {
		t.Fatal(err)
	}
	for _, z := range zips {
		p := filepath.Join(modsDir, z)
		ui.out = nil
		code := executeLine("mod install " + p)
		if code != 0 {
			t.Fatalf("install %s failed: %v", z, ui.out)
		}
	}
	scanMods()

	// Layer 1: declarative UI/theme patch + structure catalog.
	if activeTheme().ID != "ui_patch" {
		t.Errorf("ui_patch theme not active: %s", activeTheme().ID)
	}
	if len(modStructures) < 4 {
		t.Errorf("expected >=4 mod structures, got %d", len(modStructures))
	}
	// Layer 2: declared command from structure_patch.
	if _, ok := enabledModCommands()["stamp"]; !ok {
		t.Error("structure_patch command 'stamp' not recognized")
	}
	if code := executeLine("stamp list"); code != 0 || !strings.Contains(strings.Join(ui.out, "\n"), "Rune Cross") {
		t.Errorf("stamp command failed: code=%d out=%v", code, ui.out)
	}
	// Layer 3: WASM command, theme, structure, interaction rule.
	if _, ok := enabledModCommands()["chronicle"]; !ok {
		t.Error("story_patch WASM command 'chronicle' not recognized")
	}
	ui.out = nil
	executeLine("chronicle 2")
	if !strings.Contains(strings.Join(ui.out, "\n"), "traveler installed a single patch") {
		t.Errorf("chronicle output unexpected: %v", ui.out)
	}
	foundChronicle := false
	for _, s := range modStructures {
		if s.Name == "Chronicle Arch" {
			foundChronicle = true
		}
	}
	if !foundChronicle {
		t.Error("WASM-declared structure not registered")
	}
	rules := allInteractRules()
	storyRule := -1
	for i, r := range rules {
		if r.ID == "story_patch" {
			storyRule = i
		}
		if i > 0 && rules[i].Priority < rules[i-1].Priority {
			t.Errorf("interaction rules not sorted by priority: %+v", rules)
		}
	}
	if storyRule < 0 || rules[storyRule].Priority != ambientInteractPriority {
		t.Errorf("WASM interaction rule not registered as ambient fallback: %+v", rules)
	}
	// Key 5 must still open doors even with all four patch packs installed.
	snap := snapshotWorldTest()
	defer restoreWorldTest(snap)
	initWorld(20, 1, 7)
	player.x, player.y, player.angle = 5.5, 5.5, math.Pi/2
	doors = append(doors, Door{X: 6, Y: 5})
	syncDoors()
	interactKey5()
	if i := doorIdxAt(6, 5); i < 0 || !doors[i].Open {
		t.Errorf("key 5 did not open door with all patch packs installed: %+v", doors)
	}
	ui.out = nil
	executeLine("mod patches")
	if !strings.Contains(strings.Join(ui.out, "\n"), "instant") {
		t.Errorf("mod patches missing patch mode: %v", ui.out)
	}
	helpText, _ := cmdHelp(nil)
	_ = os.WriteFile("examples/command_help_with_mods.txt", []byte(helpText+"\n"), 0o644)
	for _, id := range []string{"ui_patch", "story_patch", "structure_patch", "x11ascii"} {
		ui.out = nil
		if code := executeLine("mod check " + id); code != 0 {
			t.Errorf("mod check %s failed: %v", id, ui.out)
		} else {
			t.Logf("%s: %s", id, strings.Join(ui.out, " | "))
		}
	}
}
