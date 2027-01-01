package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eiannone/keyboard"
)

func TestOperatorsShortCircuit(t *testing.T) {
	var m Map
	m.regen(51)
	gameMap = m
	ui.out = nil
	// tp -5 -5 fails, so && must skip the following command and || must run.
	code := executeLine(`tp -5 -5 && seed || seed`)
	if code != 0 {
		t.Fatalf("expected exit 0 from || fallback, got %d: %v", code, ui.out)
	}
	out := strings.Join(ui.out, "\n")
	if strings.Contains(out, "Teleported to") {
		t.Fatalf("&& branch should have been skipped: %s", out)
	}
	if !strings.Contains(out, "Seed:") {
		t.Fatalf("|| branch should have executed: %s", out)
	}

	// A failing command followed by && must not run the second command.
	ui.out = nil
	code = executeLine(`tp -5 -5 && where`)
	if code == 0 {
		t.Fatalf("expected non-zero exit when && short-circuits")
	}
	if strings.Contains(strings.Join(ui.out, "\n"), "Position") {
		t.Fatalf("where should not run after failed && left side")
	}

	if _, err := parse(`where |`); err == nil {
		t.Fatal("trailing | should be a syntax error")
	}
	if _, err := parse(`| where`); err == nil {
		t.Fatal("leading | should be a syntax error")
	}
}

func TestThemeSwitchAndMonochrome(t *testing.T) {
	old := currentThemeID
	defer func() { currentThemeID = old }()
	for _, id := range []string{"mono", "classic", "amber", "green", "christmas", "newyear", "cyber"} {
		if _, code := cmdTheme([]string{id}); code != 0 {
			t.Fatalf("theme %s rejected", id)
		}
		if activeTheme().ID != id {
			t.Fatalf("theme did not activate: %s", id)
		}
	}
	if _, code := cmdTheme([]string{"unknown"}); code == 0 {
		t.Fatal("unknown theme should be rejected")
	}
	if _, code := cmdTheme([]string{"list"}); code != 0 {
		t.Fatal("theme list failed")
	}
}

func TestRoomsGenerator(t *testing.T) {
	old := activeGenerator
	defer func() { activeGenerator = old }()
	activeGenerator = genRooms
	var m Map
	m.regenRoomsSeedWithProgress(51, 12345, nil)
	if m.generator != genRooms || m.width != 51 || m.height != 51 {
		t.Fatalf("rooms generator state wrong: %+v", m.generator)
	}
	open := 0
	for _, c := range m.grid {
		if c == ' ' {
			open++
		}
	}
	if open < 200 {
		t.Fatalf("rooms generator carved too little open space: %d", open)
	}
	if m.grid[m.startY*m.width+m.startX] != ' ' {
		t.Fatal("spawn must be open")
	}
	if m.egg == nil || len(m.egg) != len(m.grid) {
		t.Fatal("egg pool missing")
	}
	// Deterministic for the same seed.
	var m2 Map
	m2.regenRoomsSeedWithProgress(51, 12345, nil)
	if string(m.grid) != string(m2.grid) {
		t.Fatal("rooms generator is not deterministic")
	}
	if name := generatorName(genRooms); name != "rooms" {
		t.Fatalf("unexpected generator name %q", name)
	}
}

func TestMapAndModelCommands(t *testing.T) {
	old := menu.mode
	defer func() { menu.mode = old }()
	var m Map
	m.regen(31)
	gameMap = m
	player.x, player.y = float64(m.startX)+0.5, float64(m.startY)+0.5
	out, code := cmdMap(nil)
	if code != 0 || !strings.Contains(out, "P") || !strings.Contains(out, "MAP:") {
		t.Fatalf("map output missing player/legend: %q", out)
	}
	if _, code := cmdModel([]string{"door"}); code != 0 || menu.mode != menuModel || modelKind != "door" {
		t.Fatalf("model command failed: code=%d mode=%d kind=%s", code, menu.mode, modelKind)
	}
	if _, code := cmdModel([]string{"nope"}); code == 0 {
		t.Fatal("unknown model should be rejected")
	}
	// Any key closes the model overlay.
	handleMenuKey(0, 0)
	if menu.mode != menuOff {
		t.Fatal("model overlay did not close")
	}
}

func TestTabCompletionIncludesModCommands(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	manifest := "name: Tool\nversion: 1\ngame: term-maze-raycast\napi: 1\n"
	zipPath := filepath.Join(home, "alpha_tool.zip")
	writeZip(t, zipPath, map[string]string{
		"manifest":   manifest,
		"res/init.r": "command=alphatest\nexec=tool.bin\nusage=[args]\n",
		"tool.bin":   "tool\n",
	})
	if out, code := cmdMod([]string{"install", zipPath}); code != 0 {
		t.Fatalf("install failed: %s", out)
	}
	defer func() { installedMods = nil }()
	ui.active, ui.closing = true, false
	ui.buf = []rune("alpha")
	completeCmd()
	if string(ui.buf) != "alphatest " {
		t.Fatalf("Tab completion missed mod command: %q", string(ui.buf))
	}
	ui.buf = []rune("the")
	completeCmd()
	if string(ui.buf) != "theme " {
		t.Fatalf("Tab completion missed builtin: %q", string(ui.buf))
	}
	if out, code := cmdMod([]string{"commands"}); code != 0 || !strings.Contains(out, "alphatest") {
		t.Fatalf("mod commands missing declared command: %q", out)
	}
	handleCmdKey('\t', keyboard.KeyTab)
	ui.active = false
}

func TestModReviewsAndPlayabilityScore(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	manifest := "name: Sample\nversion: 1\ngame: term-maze-raycast\napi: 1\n"
	zipPath := filepath.Join(home, "sample_mod.zip")
	writeZip(t, zipPath, map[string]string{
		"manifest":   manifest,
		"res/init.r": "command=sample\nexec=tool.bin\nusage=[args]\n",
		"tool.bin":   "tool\n",
	})
	if out, code := cmdMod([]string{"install", zipPath}); code != 0 {
		t.Fatalf("install failed: %s", out)
	}
	defer func() { installedMods = nil }()
	if out, code := cmdMod([]string{"rate", "sample_mod", "5", "very playable"}); code != 0 {
		t.Fatalf("rate failed: %s", out)
	}
	if _, code := cmdMod([]string{"rate", "sample_mod", "9"}); code == 0 {
		t.Fatal("out-of-range score should be rejected")
	}
	out, code := cmdMod([]string{"reviews", "sample_mod"})
	if code != 0 || !strings.Contains(out, "5/5") || !strings.Contains(out, "very playable") {
		t.Fatalf("review missing: %q", out)
	}
	m, err := loadModInfo("sample_mod")
	if err != nil {
		t.Fatal(err)
	}
	score, _ := modPlayabilityScore(m)
	if score < 60 || score > 100 {
		t.Fatalf("playability score out of expected range: %d", score)
	}
	if out, code := modCheck(m); code != 0 || !strings.Contains(out, "Playability score") {
		t.Fatalf("mod check missing score: %q", out)
	}
	if _, err := os.Stat(filepath.Join(home, "mods", "reviews.txt")); err != nil {
		t.Fatalf("reviews file not written: %v", err)
	}
}
