package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestANSICanvasFrame(t *testing.T) {
	c := newANSICanvas(2, 1)
	c.feed([]byte("\x1b[1;1H\x1b[38;2;255;0;0m\x1b[48;2;0;0;255m▀"))
	f := c.frame()
	if f.W != 2 || f.H != 2 {
		t.Fatalf("unexpected frame size: %dx%d", f.W, f.H)
	}
	if f.Colors[0][0] != 0xff0000 || f.Colors[1][0] != 0x0000ff {
		t.Fatalf("ANSI colors not captured: %v %v", f.Colors[0], f.Colors[1])
	}
}

func TestModArgTranslation(t *testing.T) {
	spec := modCommandSpec{
		ArgC: "-display", ArgCPrefix: ":", ArgW: "-window", ArgS: "-region",
		ArgSDivX: 8, ArgSDivY: 16, ArgCols: "-w", ArgRows: "-h",
	}
	got := strings.Join(translateProjectionArgs(spec, []string{
		"-c", "0", "-w", "name:Firefox", "-s", "1280x720",
		"-fps", "20", "-cols", "80", "-rows", "24",
	}), " ")
	for _, want := range []string{"-display :0", "-window name:Firefox", "-region 1280x720", "-w 160", "-h 45", "-fps 20", "-w 80", "-h 24"} {
		if !strings.Contains(got, want) {
			t.Fatalf("translated args %q missing %q", got, want)
		}
	}
}

func TestProjectionAppearsAndDisappearsWithMod(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	oldMods, oldNPCs := installedMods, activeNPCs
	stopAllProjections()
	defer func() {
		stopAllProjections()
		installedMods, activeNPCs = oldMods, oldNPCs
	}()

	zipPath := filepath.Join(t.TempDir(), "proj_demo_source_mod.zip")
	writeZip(t, zipPath, map[string]string{
		"manifest":    "type: asset\nname: Projection Demo\nversion: 1.0\nauthor: opencode\ndepends: none\ngame: term-maze-raycast\napi: 1\n",
		"res/init.r":  "command=projdemo\nexec=src/projdemo\nbuild=cd src && go build -o projdemo .\nauto_build=1\nproject=wall\nproject_x=5\nproject_y=6\nproject_cols=2\nproject_rows=1\nproject_args=-source test\n",
		"src/go.mod":  "module projdemo\n\ngo 1.27.0\n",
		"src/main.go": "package main\n\nimport (\n\t\"fmt\"\n\t\"time\"\n)\n\nfunc main() {\n\tfmt.Print(\"\\x1b[1;1H\\x1b[38;2;255;0;0m\\x1b[48;2;0;0;255m▀\")\n\ttime.Sleep(3 * time.Second)\n}\n",
	})

	out, code := cmdMod([]string{"install", zipPath})
	if code != 0 || !strings.Contains(out, "Auto build complete") {
		t.Fatalf("projection mod install failed: %q code=%d", out, code)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if im := projectionFrameAt(5, 6); im != nil && len(im.Colors) > 1 {
			if im.Colors[0][0] == 0xff0000 && im.Colors[1][0] == 0x0000ff {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if im := projectionFrameAt(5, 6); im == nil || len(im.Colors) < 2 || im.Colors[0][0] != 0xff0000 {
		t.Fatalf("wall projection did not appear: %+v", im)
	}
	kind, _, im := imgLinkAt(5, 6)
	if kind != 2 || im == nil {
		t.Fatalf("imgLinkAt did not expose projection: kind=%d im=%+v", kind, im)
	}

	res := runCmd([]string{"projdemo", "play", "test", "7", "8"}, nil)
	if res.code != 0 || !strings.Contains(res.text, "projdemo #1 playing on wall (7,8)") {
		t.Fatalf("projection play failed: %q code=%d", res.text, res.code)
	}
	if im := projectionFrameAt(5, 6); im != nil {
		t.Fatalf("old projection remained after move: %+v", im)
	}
	if im := projectionFrameAt(7, 8); im == nil {
		t.Fatal("projection did not move to requested wall")
	}
	res = runCmd([]string{"projdemo", "list"}, nil)
	if res.code != 0 || !strings.Contains(res.text, "#1 projdemo (7,8)") {
		t.Fatalf("projection list failed: %q code=%d", res.text, res.code)
	}
	res = runCmd([]string{"projdemo", "stop", "1"}, nil)
	if res.code != 0 || !strings.Contains(res.text, "Stopped projection #1") || projectionFrameAt(7, 8) != nil {
		t.Fatalf("projection stop failed: %q code=%d", res.text, res.code)
	}

	if out, code := cmdMod([]string{"disable", "proj_demo_source_mod"}); code != 0 {
		t.Fatalf("disable failed: %q", out)
	}
	if im := projectionFrameAt(5, 6); im != nil {
		t.Fatalf("wall projection remained after disable: %+v", im)
	}
}
