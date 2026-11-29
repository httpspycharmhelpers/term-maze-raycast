package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eiannone/keyboard"
)

func TestMenuNavigation(t *testing.T) {
	openMenu(menuStart)
	handleMenuKey(0, keyboard.KeyArrowDown)
	if menu.cursor != 1 {
		t.Fatalf("cursor=1 want 1, got %d", menu.cursor)
	}
	handleMenuKey(0, keyboard.KeyArrowUp)
	handleMenuKey(0, keyboard.KeyArrowUp)
	if menu.cursor != 7 {
		t.Fatalf("wrapped cursor want 7, got %d", menu.cursor)
	}
	handleMenuKey(0, keyboard.KeyArrowUp)
	handleMenuKey('\r', 0)
	if menu.mode != menuHelp {
		t.Fatalf("want help screen, got %d", menu.mode)
	}
	handleMenuKey(0, 0)
	if menu.mode != menuStart {
		t.Fatalf("want back to start, got %d", menu.mode)
	}
}

func TestMenuSettingsAdjust(t *testing.T) {
	oldMinimap := settings.showMinimap
	oldFOV := settings.FOV
	oldStyle := wallStyle
	oldInterval := settings.drawInterval
	defer func() {
		settings.showMinimap = oldMinimap
		settings.FOV = oldFOV
		wallStyle = oldStyle
		settings.drawInterval = oldInterval
	}()

	openMenu(menuSettings)
	handleMenuKey('\r', 0)
	if settings.showMinimap == oldMinimap {
		t.Fatal("minimap toggle had no effect")
	}
	handleMenuKey(0, keyboard.KeyArrowDown)
	for i := 0; i < 100; i++ {
		menuAdjust(+1)
	}
	if settings.FOV > 2.0 {
		t.Fatalf("FOV not clamped: %.2f", settings.FOV)
	}
	handleMenuKey(0, keyboard.KeyArrowDown)
	menuAdjust(+1)
	if wallStyle < 0 || wallStyle >= len(wallPalettes) {
		t.Fatalf("wallStyle out of range: %d", wallStyle)
	}
	handleMenuKey(0, keyboard.KeyArrowDown)
	menuAdjust(+1)
	if uiStyle < 0 || uiStyle >= len(uiStyleNames) {
		t.Fatalf("uiStyle out of range: %d", uiStyle)
	}
	handleMenuKey(0, keyboard.KeyArrowDown)
	menuAdjust(+1)
	if settings.drawInterval <= 0 {
		t.Fatalf("bad frame interval: %s", settings.drawInterval)
	}
}

func TestListSaves(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	for _, name := range []string{"a.rmap", "b.rmap", "skip.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := listSaves()
	if len(got) != 2 {
		t.Fatalf("want 2 saves, got %d: %v", len(got), got)
	}
	if filepath.Base(got[0]) != "a.rmap" || filepath.Base(got[1]) != "b.rmap" {
		t.Fatalf("unexpected order: %v", got)
	}
}

func TestMenuWindowKeepsCursorVisible(t *testing.T) {
	items := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	shown, offset := menuWindow(items, 7, 4)
	if offset != 4 || len(shown) != 4 || shown[0] != "e" || shown[3] != "h" {
		t.Fatalf("window=%v offset=%d", shown, offset)
	}
	shown, offset = menuWindow(items, 0, 4)
	if offset != 0 || shown[0] != "a" {
		t.Fatalf("window=%v offset=%d", shown, offset)
	}
}

func TestStartMenuTitleIsGameNameOnly(t *testing.T) {
	old := menu.mode
	defer func() { menu.mode = old }()
	menu.mode = menuStart
	if got := menuTitle(); got != "TERM MAZE RAYCAST" {
		t.Fatalf("start menu title=%q", got)
	}
}
