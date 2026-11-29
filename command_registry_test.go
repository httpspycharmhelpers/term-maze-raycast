package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLevelAndStairsCommandsAreReachable(t *testing.T) {
	for _, name := range []string{"level", "stairs", "door", "mod", "mode", "music", "version"} {
		if _, ok := builtins[name]; !ok {
			t.Fatalf("builtin %q is not registered", name)
		}
	}
	if res := runCmd([]string{"level"}, nil); res.code != 0 || !strings.Contains(res.text, "Floors") {
		t.Fatalf("level command failed: %q code=%d", res.text, res.code)
	}
	if res := runCmd([]string{"stairs", "list"}, nil); res.code != 0 {
		t.Fatalf("stairs command failed: %q code=%d", res.text, res.code)
	}
	help, code := cmdHelp(nil)
	if code != 0 {
		t.Fatalf("help failed with code %d", code)
	}
	for _, want := range []string{"level [n|new n size", "stairs [up|down|list|clear]", "space [close]", "elevator [floor|home]", "edit [off]", "mod list", "mode                  Alias of mod (init.r overrides manifest)", "music load <file>", "version           Show build marker"} {
		if !strings.Contains(help, want) {
			t.Fatalf("help is missing %q:\n%s", want, help)
		}
	}
	if os.Getenv("WRITE_HELP") == "1" {
		if err := os.MkdirAll("examples", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join("examples", "command_help.txt"), []byte(help), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHelpShowsCommandsFromMultipleMods(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	snap := snapshotGameState()
	defer restoreGameState(snap)

	manifest := "name: Tool\nversion: 1\ngame: term-maze-raycast\napi: 1\n"
	for _, tc := range []struct {
		id, command string
	}{
		{"alpha_tool", "alpha"},
		{"beta_tool", "beta"},
	} {
		zipPath := filepath.Join(home, tc.id+".zip")
		writeZip(t, zipPath, map[string]string{
			"manifest":   manifest,
			"res/init.r": "command=" + tc.command + "\nexec=tool.bin\nusage=[args]\n",
			"tool.bin":   "tool\n",
		})
		if out, code := cmdMod([]string{"install", zipPath}); code != 0 {
			t.Fatalf("install %s failed: %q code=%d", tc.id, out, code)
		}
	}
	help, _ := cmdHelp(nil)
	for _, want := range []string{"Mod commands: alpha beta", "alpha [args]", "beta [args]"} {
		if !strings.Contains(help, want) {
			t.Fatalf("help is missing %q:\n%s", want, help)
		}
	}
}

func TestNewInfiniteWithFloorsStaysStable(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	old := snapshotGameState()
	oldOpen, oldMazeSize := openMode, mazeSize
	defer func() {
		restoreGameState(old)
		openMode, mazeSize = oldOpen, oldMazeSize
	}()

	openMode = true
	mazeSize = 123
	res := runCmd([]string{"new", "infinite", "11"}, nil)
	if res.code != 0 {
		t.Fatalf("new infinite 11 failed: %q code=%d", res.text, res.code)
	}
	if !gameMap.infinite || floorCount != 1 || openMode {
		t.Fatalf("infinite world state is inconsistent: infinite=%v floors=%d open=%v", gameMap.infinite, floorCount, openMode)
	}
	if !strings.Contains(res.text, "floors=11 ignored") {
		t.Fatalf("infinite floors were not explained: %q", res.text)
	}
}

func TestBuiltinCommandSmoke(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	old := snapshotGameState()
	oldUI, oldSpin, oldProgress := ui, spinOn, floorProgress
	defer func() {
		restoreGameState(old)
		ui, spinOn, floorProgress = oldUI, oldSpin, oldProgress
	}()

	initWorld(21, 3, 12345)
	player.x, player.y = float64(gameMap.startX)+0.5, float64(gameMap.startY)+0.5

	cases := map[string][]string{
		"help":      {},
		"clear":     {},
		"where":     {},
		"home":      {},
		"tp":        {"1", "1"},
		"seed":      {},
		"fov":       {"wide"},
		"height":    {"high"},
		"reset":     {},
		"spin":      {"off"},
		"flip":      {},
		"party":     {},
		"floorinfo": {},
		"space":     {"close"},
		"save":      {"smoke_save"},
		"load":      {"missing_save"},
		"rename":    {"missing", "renamed"},
		"file":      {"missing"},
		"music":     {"info"},
		"door":      {"list"},
		"stairs":    {"list"},
		"level":     {},
		"version":   {},
		"mode":      {"list"},
		"bookmark":  {"smoke"},
		"goto":      {"smoke"},
		"elevator":  {"home"},
		"edit":      {"off"},
		"grab":      {},
		"place":     {},
		"img":       {"list"},
		"video":     {"list"},
		"mod":       {"list"},
	}
	for name, args := range cases {
		if _, ok := builtins[name]; !ok {
			t.Fatalf("builtin %q is not registered", name)
		}
		res := runCmd(append(append([]string{}, name), args...), nil)
		if strings.Contains(res.text, "bad arguments or internal error") {
			t.Errorf("%s panicked: %q", name, res.text)
		}
		if res.code == 127 {
			t.Errorf("%s was treated as unknown: %q", name, res.text)
		}
	}
}
