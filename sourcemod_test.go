package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOfficialX11asciiModContract(t *testing.T) {
	files := x11asciiModFiles()
	mf := parseKeyValues(files["manifest"])
	init := parseKeyValues(files["res/init.r"])
	if mf["game"] != modGameName || mf["api"] != modAPIVersion || mf["type"] != "asset" {
		t.Fatalf("bad manifest: %v", mf)
	}
	if init["command"] != "x11" || init["exec"] != "src/x11ascii" || init["project_input"] != "1" {
		t.Fatalf("bad init.r: %v", init)
	}
	if isModFlag(init["terminal"]) {
		t.Fatalf("x11 command must project to a wall instead of taking over the terminal: %v", init)
	}
	if init["usage"] == "" || init["arg_c"] == "" || init["arg_w"] == "" || init["arg_s"] == "" {
		t.Fatalf("bad mod command contract: %v", init)
	}
	if init["auto_build"] != "1" || !strings.Contains(init["build"], "go build -o x11ascii") {
		t.Fatalf("bad build contract: %v", init)
	}
	if init["project"] != "wall" || init["project_x"] != "5" || init["project_y"] != "5" {
		t.Fatalf("bad projection contract: %v", init)
	}
	if !strings.Contains(init["project_args"], "-source x11") || !strings.Contains(init["project_args"], "-input") || !strings.Contains(init["project_args"], "-forceinput") {
		t.Fatalf("bad projection args: %v", init)
	}
	if !strings.Contains(files["src/main.go"], "package main") {
		t.Fatal("official x11ascii mod source is missing")
	}
}

func TestOfficialX11CommandControlsWallProjection(t *testing.T) {
	realHome := os.Getenv("HOME")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GOPATH", filepath.Join(realHome, "go"))
	t.Setenv("GOMODCACHE", filepath.Join(realHome, "go", "pkg", "mod"))
	t.Setenv("GOPROXY", "off")
	oldMods, oldNPCs := installedMods, activeNPCs
	stopAllProjections()
	defer func() {
		stopAllProjections()
		installedMods, activeNPCs = oldMods, oldNPCs
	}()

	zipPath := filepath.Join(t.TempDir(), "x11ascii.zip")
	writeZip(t, zipPath, x11asciiModFiles())
	out, code := cmdMod([]string{"install", zipPath})
	if code != 0 || !strings.Contains(out, "Auto build complete") {
		t.Fatalf("x11ascii install failed: %q code=%d", out, code)
	}

	res := runCmd([]string{"x11", "-source", "test", "-cols", "8", "-rows", "4", "-keybar=0", "-mouse=false", "-v=false", "11", "12"}, nil)
	if res.code != 0 || !strings.Contains(res.text, "x11 #1 playing on wall (11,12)") {
		t.Fatalf("x11 play failed: %q code=%d", res.text, res.code)
	}
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if im := projectionFrameAt(11, 12); im != nil && len(im.Colors) > 1 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if im := projectionFrameAt(11, 12); im == nil || len(im.Colors) < 2 {
		t.Fatalf("x11 command did not create a live wall frame: %+v", im)
	}
	res = runCmd([]string{"x11", "list"}, nil)
	if res.code != 0 || !strings.Contains(res.text, "#1 x11 (11,12)") {
		t.Fatalf("x11 list failed: %q code=%d", res.text, res.code)
	}
	res = runCmd([]string{"x11", "stop"}, nil)
	if res.code != 0 || !strings.Contains(res.text, "Stopped all 1 projections") || projectionFrameAt(11, 12) != nil {
		t.Fatalf("x11 stop failed: %q code=%d", res.text, res.code)
	}

	out, code = cmdMod([]string{"disable", "x11ascii"})
	if code != 0 {
		t.Fatalf("x11ascii disable failed: %q", out)
	}
	res = runCmd([]string{"x11", "list"}, nil)
	if res.code != 127 || !strings.Contains(res.text, "unknown command") {
		t.Fatalf("x11 command remained after disable: %q code=%d", res.text, res.code)
	}
}

func TestGoSourceModBuildsAndRegistersCommand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	oldMods, oldNPCs := installedMods, activeNPCs
	defer func() {
		installedMods, activeNPCs = oldMods, oldNPCs
	}()

	zipPath := filepath.Join(t.TempDir(), "demo_source_mod.zip")
	writeZip(t, zipPath, map[string]string{
		"manifest":    "type: asset\nname: Source Demo\nversion: 1.0\nauthor: opencode\ndepends: none\ngame: term-maze-raycast\napi: 1\n",
		"res/init.r":  "command=demomod\nexec=src/demomod\nterminal=0\nbuild=cd src && go build -o demomod .\nauto_build=1\n",
		"src/go.mod":  "module demomod\n\ngo 1.27.0\n",
		"src/main.go": "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc main() {\n\tfmt.Println(\"source mod:\", os.Args[1])\n}\n",
	})

	out, code := cmdMod([]string{"install", zipPath})
	if code != 0 || !strings.Contains(out, "Auto build complete") {
		t.Fatalf("source mod auto build failed: %q code=%d", out, code)
	}
	res := runCmd([]string{"demomod", "hello"}, nil)
	if res.code != 0 || !strings.Contains(res.text, "source mod: hello") {
		t.Fatalf("mod command failed: %q code=%d", res.text, res.code)
	}
	help, _ := cmdHelp(nil)
	if !strings.Contains(help, "Mod commands: demomod") {
		t.Fatalf("help is missing mod command:\n%s", help)
	}
	if _, err := os.Stat(filepath.Join(home, "mods", "demo_source_mod", "src", "demomod")); err != nil {
		t.Fatal(err)
	}
}
