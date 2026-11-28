package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestModInstallAndToggle(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	oldMods := installedMods
	defer func() { installedMods = oldMods }()
	zipPath := filepath.Join(dir, "pack.zip")
	writeZip(t, zipPath, map[string]string{
		"manifest":      "name: Test Pack\nversion: 1.2\nauthor: tester\ndepends: none\ngame: term-maze-raycast\napi: 1\n",
		"res/init.r":    "wall=wall.txt\nfloor=floor.txt\n",
		"res/wall.txt":  "abc\n",
		"res/floor.txt": ".:-\n",
	})
	out, code := cmdMod([]string{"install", zipPath})
	if code != 0 {
		t.Fatalf("install failed: %s", out)
	}
	if !strings.Contains(out, "Test Pack") {
		t.Fatalf("manifest not shown: %s", out)
	}
	list, _ := cmdMod([]string{"list"})
	if !strings.Contains(list, "pack [on/texture] Test Pack v1.2 by tester deps:none") {
		t.Fatalf("unexpected list: %s", list)
	}
	if string(modWallChars) != "abc" || string(modFloorChars) != ".:-" {
		t.Fatalf("wall/floor overrides not applied: %q %q", modWallChars, modFloorChars)
	}
	if _, code := cmdMod([]string{"disable", "pack"}); code != 0 {
		t.Fatal("disable failed")
	}
	if modWallChars != nil {
		t.Fatal("wall override not cleared after disable")
	}
	if _, code := cmdMod([]string{"enable", "pack"}); code != 0 {
		t.Fatal("enable failed")
	}
	if string(modWallChars) != "abc" {
		t.Fatal("wall override not restored after enable")
	}
}

func TestModRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	zipPath := filepath.Join(dir, "evil.zip")
	writeZip(t, zipPath, map[string]string{"../escape.txt": "bad", "manifest": "name: evil\n"})
	if out, code := cmdMod([]string{"install", zipPath}); code == 0 {
		t.Fatalf("traversal zip was accepted: %s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "escape.txt")); err == nil {
		t.Fatal("traversal extracted outside mods dir")
	}
}

func TestModBuildWarnsBeforeExecution(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	oldMods := installedMods
	defer func() { installedMods = oldMods }()
	modPath := filepath.Join(dir, "mods", "builder")
	if err := os.MkdirAll(filepath.Join(modPath, "res"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modPath, "manifest"), []byte("name: Builder\nversion: 1.0\ngame: term-maze-raycast\napi: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modPath, "res", "init.r"), []byte("build=echo BUILT > result.txt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	scanMods()
	out, code := cmdMod([]string{"build", "builder"})
	if code == 0 || !strings.Contains(out, "WARNING") {
		t.Fatalf("expected warning, got %q code=%d", out, code)
	}
	if _, err := os.Stat(filepath.Join(modPath, "result.txt")); err == nil {
		t.Fatal("build ran without confirmation")
	}
	out, code = cmdMod([]string{"build", "builder", "--yes"})
	if code != 0 || !strings.Contains(out, "Build complete") {
		t.Fatalf("confirmed build failed: %q code=%d", out, code)
	}
	if data, err := os.ReadFile(filepath.Join(modPath, "result.txt")); err != nil || strings.TrimSpace(string(data)) != "BUILT" {
		t.Fatalf("build did not run: %q %v", data, err)
	}
}

func TestModRejectsMissingManifestOrInit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	noManifest := filepath.Join(dir, "no_manifest.zip")
	writeZip(t, noManifest, map[string]string{"res/init.r": "wall=abc\n"})
	if out, code := cmdMod([]string{"install", noManifest}); code == 0 || !strings.Contains(out, "manifest is missing") {
		t.Fatalf("missing manifest accepted: %q code=%d", out, code)
	}
	noInit := filepath.Join(dir, "no_init.zip")
	writeZip(t, noInit, map[string]string{"manifest": "name: Bad\n"})
	if out, code := cmdMod([]string{"install", noInit}); code == 0 || !strings.Contains(out, "init.r is missing") {
		t.Fatalf("missing init.r accepted: %q code=%d", out, code)
	}
	mods, err := os.ReadDir(filepath.Join(dir, "mods"))
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 0 {
		t.Fatalf("invalid mods were extracted: %v", mods)
	}
}

func TestModeAliasWorks(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	out, code := cmdMode([]string{"install", filepath.Join(dir, "missing.zip")})
	if code == 0 || !strings.Contains(out, "Cannot open mod zip") {
		t.Fatalf("mode alias failed: %q code=%d", out, code)
	}
}

func TestModCompatibilityFieldsAreRequired(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	zipPath := filepath.Join(dir, "incompatible.zip")
	writeZip(t, zipPath, map[string]string{
		"manifest":     "name: Incompatible\nversion: 1.0\ngame: other-game\napi: 1\n",
		"res/init.r":   "wall=wall.txt\n",
		"res/wall.txt": "#\n",
	})
	if out, code := cmdMod([]string{"install", zipPath}); code == 0 || !strings.Contains(out, "incompatible") {
		t.Fatalf("incompatible mod accepted: %q code=%d", out, code)
	}
	if _, err := os.Stat(filepath.Join(dir, "mods", "incompatible")); err == nil {
		t.Fatal("incompatible mod was not cleaned up")
	}
}

func TestModCheckReportsCompatibleGoBuildContract(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	oldMods := installedMods
	defer func() { installedMods = oldMods }()
	modPath := filepath.Join(dir, "mods", "story")
	if err := os.MkdirAll(filepath.Join(modPath, "res"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "type: asset\nname: Story\nversion: 1.0\ngame: term-maze-raycast\napi: 1\n"
	if err := os.WriteFile(filepath.Join(modPath, "manifest"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	init := "build=go build -o storymod .\nnpcs=npcs.txt\n"
	if err := os.WriteFile(filepath.Join(modPath, "res", "init.r"), []byte(init), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modPath, "res", "npcs.txt"), []byte("Guide|1|1|Hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	scanMods()
	out, code := cmdMode([]string{"check", "story"})
	if code != 0 || !strings.Contains(out, "compatible") || !strings.Contains(out, "build=go build") {
		t.Fatalf("mode check failed: %q code=%d", out, code)
	}
}
