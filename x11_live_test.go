package main

import (
	"os"
	"testing"
	"time"
)

// Live X11 integration: run with TERM_MAZE_X11_TEST=1 after startx11 and
// installing the official x11ascii mod into ~/mods/x11ascii.
func TestX11ModLiveProjectionAndKey5(t *testing.T) {
	if os.Getenv("TERM_MAZE_X11_TEST") != "1" {
		t.Skip("set TERM_MAZE_X11_TEST=1 with a running X11 server")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	stopAllProjections()
	scanMods()
	ui.out = nil
	executeLine("mod enable x11ascii")
	scanMods()
	defer stopAllProjections()

	found := false
	for _, m := range installedMods {
		if m.ID == "x11ascii" && m.Enabled {
			found = true
		}
	}
	if !found {
		t.Fatal("x11ascii mod is not installed/enabled in ~/mods")
	}
	if _, ok := enabledModCommands()["x11"]; !ok {
		t.Fatal("mod command x11 was not recognized by the command panel")
	}
	names := allCommandNames()
	seen := false
	for _, n := range names {
		if n == "x11" {
			seen = true
		}
	}
	if !seen {
		t.Fatal("Tab completion does not include x11")
	}
	rules := allInteractRules()
	if len(rules) == 0 || rules[0].ID != "x11ascii" || rules[0].Priority != 10 {
		t.Fatalf("interaction priority rule not applied: %+v", rules)
	}

	syncProjections()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if projectionFrameAt(5, 5) != nil {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	_, _, im := imgLinkAt(5, 5)
	if im == nil {
		t.Fatal("x11ascii projection did not produce a wall frame at (5,5)")
	}
	if !enterFullscreenMedia(5, 5) || !fullscreenMediaOn {
		t.Fatal("key 5 could not enter fullscreen on the x11 wall")
	}
	if !exitFullscreenMedia() || fullscreenMediaOn {
		t.Fatal("ESC could not exit fullscreen")
	}
}
