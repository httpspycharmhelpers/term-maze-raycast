package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfficialX11asciiModContract(t *testing.T) {
	files := x11asciiModFiles()
	mf := parseKeyValues(files["manifest"])
	init := parseKeyValues(files["res/init.r"])
	if mf["game"] != modGameName || mf["api"] != modAPIVersion || mf["type"] != "asset" {
		t.Fatalf("bad manifest: %v", mf)
	}
	if init["command"] != "x11" || init["exec"] != "src/x11ascii" || init["terminal"] != "1" {
		t.Fatalf("bad init.r: %v", init)
	}
	if init["auto_build"] != "1" || !strings.Contains(init["build"], "go build -o x11ascii") {
		t.Fatalf("bad build contract: %v", init)
	}
	if init["project"] != "wall" || init["project_x"] != "5" || init["project_y"] != "5" {
		t.Fatalf("bad projection contract: %v", init)
	}
	if !strings.Contains(init["project_args"], "-source x11") {
		t.Fatalf("bad projection args: %v", init)
	}
	if !strings.Contains(files["src/main.go"], "package main") {
		t.Fatal("official x11ascii mod source is missing")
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
