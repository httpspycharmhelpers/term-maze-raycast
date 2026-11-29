package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sampleWorldBytes(t *testing.T, home string) []byte {
	t.Helper()
	snap := snapshotWorldTest()
	defer restoreWorldTest(snap)
	worldMode = false
	gameMap.regenSeed(31, 20261127)
	player.init(float64(gameMap.startX)+0.5, float64(gameMap.startY)+0.5)
	if out, code := cmdSave([]string{"sample_base"}); code != 0 {
		t.Fatalf("sample base save failed: %s", out)
	}
	data, err := os.ReadFile(filepath.Join(home, "sample_base.rmap"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func x11asciiModFiles() map[string]string {
	files := map[string]string{
		"manifest":   "type: asset\nname: Official x11ascii Mod\nversion: 1.0\nauthor: httpspycharmhelpers\ndepends: X11 client libraries for x11 sources\ngame: term-maze-raycast\napi: 1\n",
		"res/init.r": "command=x11\nexec=src/x11ascii\nusage=[-c N] [-w window] [-s WxH] [projector flags] [x y]\narg_c=-display\narg_c_prefix=:\narg_w=-window\narg_s=-region\narg_s_div=8x16\narg_cols=-w\narg_rows=-h\nbuild=cd src && go build -o x11ascii .\nauto_build=1\nproject=wall\nproject_input=1\nproject_x=5\nproject_y=5\nproject_cols=40\nproject_rows=20\nproject_args=-source x11 -w 40 -h 20 -fps 10 -resize-term=false -keybar=0 -mouse=false -input -forceinput -v=false\n",
	}
	entries, err := os.ReadDir(filepath.Join("examples", "mods", "x11ascii", "src"))
	if err != nil {
		return files
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if name != "go.mod" && name != "go.sum" && !strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, ".md") {
			continue
		}
		data, err := os.ReadFile(filepath.Join("examples", "mods", "x11ascii", "src", name))
		if err == nil {
			files["src/"+name] = string(data)
		}
	}
	return files
}

func sampleModZipFiles(save []byte, wasm []byte) map[string]map[string]string {
	return map[string]map[string]string{
		"texture_pack.zip": {
			"manifest":        "type: texture\nname: Sample Texture Pack\nversion: 1.0\nauthor: opencode\ndepends: none\ngame: term-maze-raycast\napi: 1\n",
			"res/init.r":      "wall=wall.txt\nfloor=floor.txt\nceiling=ceiling.txt\negg=egg.txt\n",
			"res/wall.txt":    "#%X\n",
			"res/floor.txt":   ".,:-\n",
			"res/ceiling.txt": "'",
			"res/egg.txt":     "AAAAAAAA\nABBBBBBA\nABCDDCBA\nABCDDCBA\nABCDDCBA\nABCDDCBA\nABBBBBBA\nAAAAAAAA\n",
		},
		"asset_ui_pack.zip": {
			"manifest":     "type: asset\nname: Sample UI Pack\nversion: 1.0\nauthor: opencode\ndepends: none\ngame: term-maze-raycast\napi: 1\nstyle: hash\n",
			"res/init.r":   "style=hash\nwall=wall.txt\n",
			"res/wall.txt": "#=#\n",
		},
		"map_modpack.zip": {
			"manifest":     "type: map\nname: Sample Map Modpack\nversion: 1.0\nauthor: opencode\ndepends: none\nworld: world.rmap\ngame: term-maze-raycast\napi: 1\n",
			"res/init.r":   "npcs=npcs.txt\n",
			"res/npcs.txt": "Guide|3|3|Welcome to the sample map modpack\n",
			"world.rmap":   string(save),
		},
		"go_story_mod.zip": {
			"manifest":       "type: asset\nname: Sample Go WASM Mod\nversion: 1.0\nauthor: opencode\ndepends: none\ngame: term-maze-raycast\napi: 1\n",
			"res/init.r":     "wasm=story.wasm\n",
			"res/story.wasm": string(wasm),
		},
		"x11ascii.zip": x11asciiModFiles(),
	}
}

func TestSampleModZipsManualAndCommandInstall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	snap := snapshotWorldTest()
	oldMods, oldNPCs, oldPack, oldSaved := installedMods, activeNPCs, activeModPack, savedGameState
	oldWasmNPCs := wasmNPCs
	oldUIStyle, oldModStyles := uiStyle, append([]int{}, modUIStyles...)
	defer func() {
		restoreWorldTest(snap)
		installedMods, activeNPCs, activeModPack, savedGameState = oldMods, oldNPCs, oldPack, oldSaved
		wasmNPCs = oldWasmNPCs
		uiStyle, modUIStyles = oldUIStyle, oldModStyles
	}()
	uiStyle = 0

	wasm, err := os.ReadFile(filepath.Join("examples", "mods", "go_story_mod", "res", "story.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	files := sampleModZipFiles(sampleWorldBytes(t, home), wasm)
	zipDir := filepath.Join(home, "zip")
	if err := os.MkdirAll(zipDir, 0o755); err != nil {
		t.Fatal(err)
	}
	zipPaths := map[string]string{}
	for name, body := range files {
		p := filepath.Join(zipDir, name)
		writeZip(t, p, body)
		zipPaths[name] = p
	}
	if os.Getenv("WRITE_SAMPLE_MODS") == "1" {
		outDir := filepath.Join("examples", "mods")
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, body := range files {
			writeZip(t, filepath.Join(outDir, name), body)
		}
	}

	root, err := modsRoot()
	if err != nil {
		t.Fatal(err)
	}
	manual := map[string]map[string]string{
		"texture_pack":  {"manifest": files["texture_pack.zip"]["manifest"], "res/init.r": files["texture_pack.zip"]["res/init.r"], "res/wall.txt": files["texture_pack.zip"]["res/wall.txt"]},
		"asset_ui_pack": {"manifest": files["asset_ui_pack.zip"]["manifest"], "res/init.r": files["asset_ui_pack.zip"]["res/init.r"]},
		"map_modpack":   {"manifest": files["map_modpack.zip"]["manifest"], "res/init.r": files["map_modpack.zip"]["res/init.r"], "res/npcs.txt": files["map_modpack.zip"]["res/npcs.txt"], "world.rmap": files["map_modpack.zip"]["world.rmap"]},
	}
	for id, entries := range manual {
		for rel, body := range entries {
			p := filepath.Join(root, id, rel)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, id := range []string{"texture_pack", "asset_ui_pack", "map_modpack", "go_story_mod"} {
		_ = os.Remove(filepath.Join(root, id+".zip"))
	}
	scanMods()
	list, _ := cmdMod([]string{"list"})
	for _, want := range []string{"texture_pack [off/texture]", "asset_ui_pack [off/asset]", "map_modpack [off/map]"} {
		if !strings.Contains(list, want) {
			t.Fatalf("manual mod not detected (%s):\n%s", want, list)
		}
	}
	if !strings.Contains(list, "Map Modpack") || !strings.Contains(list, "UI Pack") || !strings.Contains(list, "Texture Pack") {
		t.Fatalf("manual mod names missing:\n%s", list)
	}

	for _, id := range []string{"texture_pack", "asset_ui_pack", "map_modpack"} {
		if err := os.RemoveAll(filepath.Join(root, id)); err != nil {
			t.Fatal(err)
		}
	}
	installedMods = nil
	for _, name := range []string{"texture_pack.zip", "asset_ui_pack.zip", "map_modpack.zip", "go_story_mod.zip"} {
		if out, code := cmdMod([]string{"install", zipPaths[name]}); code != 0 {
			t.Fatalf("cmdMod install %s failed: %s", name, out)
		}
	}
	list, _ = cmdMod([]string{"list"})
	for _, want := range []string{"texture_pack [on/texture]", "asset_ui_pack [on/asset]", "map_modpack [on/map]"} {
		if !strings.Contains(list, want) {
			t.Fatalf("installed mod not detected (%s):\n%s", want, list)
		}
	}
	if activeUIStyle() != 2 {
		t.Fatalf("asset UI style not visible: %d", activeUIStyle())
	}
	if out, code := cmdMod([]string{"use", "map_modpack"}); code != 0 {
		t.Fatalf("map mod use failed: %s", out)
	}
	if len(activeNPCs) != 1 {
		t.Fatalf("map NPC missing: %+v", activeNPCs)
	}
	if len(wasmNPCs) != 1 || wasmNPCs[0].Name != "Wasm Guide" {
		t.Fatalf("Go WASM NPC missing: %+v", wasmNPCs)
	}
	if out, code := cmdMod([]string{"exit"}); code != 0 {
		t.Fatalf("map mod exit failed: %s", out)
	}
}
