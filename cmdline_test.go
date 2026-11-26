package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eiannone/keyboard"
)

func TestParsePipeline(t *testing.T) {
	tests := []struct {
		in   string
		n    int
		opts []string
	}{
		{`echo hi`, 1, nil},
		{`echo hi | grep i`, 1, nil},
		{`echo a && echo b || echo c ; echo d`, 4, []string{"&&", "||", ";"}},
		{`echo "a b" 'c d'`, 1, nil},
		{`echo a\ b`, 1, nil},
	}
	for _, tt := range tests {
		p, err := parse(tt.in)
		if err != nil {
			t.Fatalf("%q: %v", tt.in, err)
		}
		if len(p) != tt.n {
			t.Errorf("%q: expected %d segments, got %d", tt.in, tt.n, len(p))
		}
	}
	p, err := parse(`where | seed && fov+`)
	if err != nil {
		t.Fatal(err)
	}
	if len(p) != 2 {
		t.Fatalf("expected 2 segments, got %d", len(p))
	}
}

func TestExecuteBuiltins(t *testing.T) {
	ui.out = nil
	var m Map
	m.regen(51)
	gameMap = m
	player.x, player.y = 1.5, 1.5
	player.angle, player.pitch, player.camHeight = 0, 0, 0
	settings.FOV = 1.0

	tests := []struct {
		line string
		want string
		code int
	}{
		{`where`, "Position", 0},
		{`seed`, "Seed: ", 0},
		{`fov wide`, "FOV", 0},
		{`fov +`, "FOV", 0},
		{`tp 3 3`, "Teleported", 0},
		{`tp -5 -5`, "outside map", 1},
		{`home`, "Teleported to spawn", 0},
		{`reset`, "reset", 0},
		{`flip`, "Pitch inverted", 0},
		{`floorinfo`, "maze", 0},
	}
	for _, tt := range tests {
		ui.out = nil
		exit := executeLine(tt.line)
		if exit != tt.code {
			t.Errorf("%q: exit code %d, expected %d", tt.line, exit, tt.code)
		}
		joined := strings.Join(ui.out, "\n")
		if !strings.Contains(joined, tt.want) {
			t.Errorf("%q: output %q missing %q", tt.line, joined, tt.want)
		}
	}

	if s, _ := cmdSeed(nil); !strings.HasPrefix(s, "Seed: ") {
		t.Errorf("unexpected seed output: %q", s)
	}
}

func TestExternalDenied(t *testing.T) {
	// only built-in commands are allowed; external commands are rejected
	for _, line := range []string{`printf hi`, `printf hi | tr 'a-z' 'A-Z'`, `ls`, `sh`} {
		ui.out = nil
		exit := executeLine(line)
		if exit == 0 {
			t.Errorf("%q should be rejected (built-in commands only)", line)
		}
		joined := strings.Join(ui.out, "\n")
		if !strings.Contains(joined, "unknown command") {
			t.Errorf("%q should report an unknown command, got %q", line, joined)
		}
	}
}

func TestSaveLoadFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var m Map
	m.regen(51)
	gameMap = m

	ui.out = nil
	if exit := executeLine(`save testmap`); exit != 0 {
		t.Fatalf("save exit code %d, output %v", exit, ui.out)
	}
	path := home + "/testmap.rmap"
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("save file was not written: %v", err)
	}
	if string(data[:5]) != "RAMAP" {
		t.Errorf("magic should be RAMAP, got %q", data[:5])
	}

	ui.out = nil
	if exit := executeLine(`file ` + path); exit != 0 {
		t.Fatalf("file exit code %d", exit)
	}
	if !strings.Contains(strings.Join(ui.out, ""), "Game save") {
		t.Errorf("unexpected file identification: %v", ui.out)
	}

	gameMap.regen(101)
	ui.out = nil
	if exit := executeLine(`load testmap`); exit != 0 {
		t.Fatalf("load exit code %d, output %v", exit, ui.out)
	}
	if gameMap.width != 51 || gameMap.height != 51 {
		t.Errorf("size after load should be 51x51, got %dx%d", gameMap.width, gameMap.height)
	}
	if gameMap.grid[m.startY*m.width+m.startX] != ' ' {
		t.Errorf("spawn should be open after load")
	}
}

func TestFileIdentities(t *testing.T) {
	ui.out = nil
	if exit := executeLine(`file /nonexistent`); exit == 0 {
		t.Errorf("a missing file should return non-zero")
	}
}

func TestDoors(t *testing.T) {
	var m Map
	m.regen(51)
	gameMap = m
	doors = nil

	// cannot place on a wall ((0,0) is an outer wall)
	ui.out = nil
	if exit := executeLine(`door 0 0`); exit == 0 {
		t.Errorf("placing a door on a wall should fail")
	}
	// place on open floor
	if exit := executeLine(`door 3 3`); exit != 0 {
		t.Fatalf("door placement failed: %v", ui.out)
	}
	if doorIdxAt(3, 3) < 0 {
		t.Fatalf("door was not registered")
	}
	// a closed door blocks movement
	if !isBlocked(3, 3) {
		t.Errorf("a closed door should block movement")
	}
	// door list
	ui.out = nil
	if exit := executeLine(`door list`); exit != 0 {
		t.Fatalf("door list failed")
	}
	if !strings.Contains(strings.Join(ui.out, ""), "3") {
		t.Errorf("door list missing door coordinates: %v", ui.out)
	}
	// door open with no position
	if exit := executeLine(`door open all`); exit != 0 {
		t.Fatalf("door open all failed")
	}
	if isBlocked(3, 3) {
		t.Errorf("an open door should not block movement")
	}
	// door close all
	if exit := executeLine(`door close all`); exit != 0 {
		t.Fatalf("door close all failed")
	}
	if !isBlocked(3, 3) {
		t.Errorf("a closed door should block movement again")
	}
}

func TestBookmarkGotoElevator(t *testing.T) {
	var m Map
	m.regen(101)
	gameMap = m
	doors = nil
	currentFloor = 3
	player.x, player.y = 3.5, 5.5

	if exit := executeLine(`bookmark base`); exit != 0 {
		t.Fatalf("bookmark failed")
	}
	player.x, player.y = 40.5, 50.5
	if exit := executeLine(`goto base`); exit != 0 {
		t.Fatalf("goto failed: %v", ui.out)
	}
	if int(player.x) != 3 || int(player.y) != 5 {
		t.Errorf("goto should return to the bookmark coordinates, got %.1f,%.1f", player.x, player.y)
	}
	// elevator changes floor and generates a new map
	got := executeLine(`elevator 5`)
	if got != 0 {
		t.Fatalf("elevator failed")
	}
	if currentFloor != 5 {
		t.Errorf("elevator should leave the current floor at 5, got %d", currentFloor)
	}
	// goto returns to the bookmark floor
	executeLine(`goto base`)
	if currentFloor != 3 {
		t.Errorf("goto should return to floor 3, got %d", currentFloor)
	}
}

func TestSaveLoadComplete(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var m Map
	m.regen(41)
	gameMap = m
	doors = []Door{{X: 3, Y: 3, Open: true}, {X: 5, Y: 7, Open: false}}
	currentFloor = 2
	player.x, player.y, player.angle = 12.5, 14.5, 1.1

	ui.out = nil
	if exit := executeLine(`save full`); exit != 0 {
		t.Fatalf("save failed: %v", ui.out)
	}
	doors = nil
	currentFloor = 1
	player.x, player.y, player.angle = 1.5, 1.5, 0
	if exit := executeLine(`load full`); exit != 0 {
		t.Fatalf("load failed: %v", ui.out)
	}
	if currentFloor != 2 {
		t.Errorf("floor after load should be 2, got %d", currentFloor)
	}
	if len(doors) != 2 || doorIdxAt(3, 3) < 0 || !closedDoorAt(5, 7) {
		t.Errorf("doors incomplete after load: %v", doors)
	}
	if int(player.x) != 12 || int(player.y) != 14 || player.angle != 1.1 {
		t.Errorf("player state incomplete after load: %.1f,%.1f,%.1f", player.x, player.y, player.angle)
	}
}

func TestPanelAnimNoPanic(t *testing.T) {
	var m Map
	m.regen(51)
	gameMap = m
	screen.width, screen.height = 177, 63
	ensureBuffers(177, 63)
	for i := 0; i < 200; i++ {
		ui.out = append(ui.out, "xxxx")
	}

	// Panel open animation: sample every 0.5ms to cover the tiny-height transition at ph=1/2
	ui.active = false
	ui.closing = false
	var firstLine = time.Now().Add(-time.Second)
	ui.openT = firstLine
	for off := 0; off < 160; off++ {
		ui.openT = time.Now().Add(-time.Duration(off) * 500 * time.Microsecond)
		ui.active = true
		_ = drawCmdPanel(177, 63)
		if off == 0 { // a fully open panel should still be fine
			ui.openT = firstLine
		}
	}

	// Panel close animation: approach the final instant step by step, covering decreasing ph down to 1
	ui.closing = true
	for off := 0; off < 160; off++ {
		ui.closeT = time.Now().Add(-time.Duration(off) * 500 * time.Microsecond)
		_ = drawCmdPanel(177, 63)
	}
	ui.active = false
	ui.closing = false
}

func TestEditModePersistence(t *testing.T) {
	var m Map
	m.regen(51)
	gameMap = m
	doors = nil

	executeLine(`edit`)
	if !editMode {
		t.Fatalf("edit did not enter edit mode")
	}
	curX, curY = 2, 2
	if !handleEditKey('1', keyboard.Key(0)) {
		t.Errorf("setting a wall should consume the key")
	}
	if gameMap.grid[2*51+2] != '#' {
		t.Errorf("cursor cell should be a wall")
	}
	handleEditKey('0', keyboard.Key(0))
	if gameMap.grid[2*51+2] != ' ' {
		t.Errorf("cursor cell should be open floor")
	}
	handleEditKey('D', keyboard.Key(0))
	if doorIdxAt(2, 2) < 0 {
		t.Errorf("D should place a door")
	}
	handleEditKey('G', keyboard.Key(0))
	if grabbedCell != ' ' || !grabbedDoor {
		t.Errorf("G grab error: %q door=%v", grabbedCell, grabbedDoor)
	}
	curX, curY = 4, 4
	handleEditKey('P', keyboard.Key(0))
	if doorIdxAt(4, 4) < 0 {
		t.Errorf("P should place the grabbed door")
	}
	handleEditKey('Q', keyboard.Key(0))
	if editMode {
		t.Errorf("Q should leave edit mode")
	}
}

func TestEggWalls(t *testing.T) {
	var m Map
	m.regen(61)
	if m.egg == nil || len(m.egg) != len(m.grid) {
		t.Fatalf("egg pool was not initialized")
	}
	total, hit := 0, 0
	inside := 0
	for i, c := range m.grid {
		if c == '#' {
			total++
			if m.egg[i] > 0 {
				hit++
				if m.egg[i] > len(eggPatterns) {
					t.Errorf("egg index out of range %d (pool size %d)", m.egg[i], len(eggPatterns))
				}
			}
			if i >= m.width && i < len(m.grid)-m.width && i%m.width != 0 && i%m.width != m.width-1 {
				inside++
			}
		}
	}
	_ = inside
	if total == 0 {
		t.Fatalf("maze has no walls")
	}
	if hit == 0 {
		t.Errorf("seed 61 has no egg wall")
	}
	f := float64(hit) / float64(total)
	if f < 0.02 || f > 0.2 {
		t.Errorf("egg ratio %.3f deviates too far from about 9%%", f)
	}
	// eggs appear only in wall cells
	for i, e := range m.egg {
		if e > 0 && m.grid[i] != '#' {
			t.Fatalf("non-wall cell %d marked as egg", i)
		}
	}
}

func TestImgVideoCommands(t *testing.T) {
	dir := t.TempDir()
	oldHome := os.Getenv("HOME")
	os.Setenv("HOME", dir)
	defer os.Setenv("HOME", oldHome)
	defer func() { wallImages = nil; videos = nil }()

	art := "AA\n BB\n"
	vid := "111\n111\n---\n222\n222\n"
	if err := os.WriteFile(filepath.Join(dir, "art.txt"), []byte(art), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "vid.txt"), []byte(vid), 0o644); err != nil {
		t.Fatal(err)
	}

	msg, code := cmdImg([]string{"load", "art.txt", "3", "3"})
	if code != 0 {
		t.Fatalf("img load failed: %s", msg)
	}
	if len(wallImages) != 1 || wallImages[0].X != 3 || wallImages[0].Y != 3 {
		t.Fatalf("pasted pattern did not take effect: %+v", wallImages)
	}
	if wallImages[0].W != 3 || wallImages[0].H != 2 {
		t.Fatalf("wrong size: %+v", wallImages[0])
	}

	_, code = cmdVideo([]string{"play", "vid.txt", "5", "5"})
	if code != 0 {
		t.Fatalf("video play failed")
	}
	if len(videos) != 1 || !videos[0].Playing || len(videos[0].Frames) != 2 {
		t.Fatalf("video did not take effect: %+v", videos)
	}
	kt, _, im := imgLinkAt(5, 5)
	if kt != 1 || im == nil {
		t.Fatalf("a playing video should take priority on the wall")
	}

	_, code = cmdVideo([]string{"stop", "1"})
	if code != 0 || videos[0].Playing {
		t.Fatalf("stop failed")
	}
	_, code = cmdVideo([]string{"remove", "1"})
	if code != 0 || len(videos) != 0 {
		t.Fatalf("remove failed")
	}
	_, code = cmdImg([]string{"remove", "1"})
	if code != 0 || len(wallImages) != 0 {
		t.Fatalf("img remove failed")
	}
	if _, code := cmdImg([]string{"load", "not-exist.txt", "1", "1"}); code == 0 {
		t.Fatalf("a missing file should report an error")
	}
	// absolute paths outside HOME are rejected
	if _, code := cmdImg([]string{"load", "/etc/hosts", "1", "1"}); code == 0 {
		t.Fatalf("should block access outside HOME")
	}
	if _, code := cmdImg([]string{"load", "../etc/hosts", "1", "1"}); code == 0 {
		t.Fatalf("should block traversal paths")
	}
}

// A space can arrive as char=0 + KeySpace (terminals treat space as a special key); the input must accept it, and Ctrl+U/D must scroll
func TestRealMedia(t *testing.T) {
	dir := t.TempDir()
	oldHome := os.Getenv("HOME")
	os.Setenv("HOME", dir)
	defer os.Setenv("HOME", oldHome)
	defer func() { wallImages = nil; videos = nil }()

	// Create a real PNG (black on the left, white on the right); ASCII should show different brightness characters
	pngBuf := &bytes.Buffer{}
	pngImg := image.NewGray(image.Rect(0, 0, 20, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			v := uint8(0)
			if x >= 10 {
				v = 255
			}
			pngImg.SetGray(x, y, color.Gray{Y: v})
		}
	}
	if err := png.Encode(pngBuf, pngImg); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pic.png"), pngBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create a two-frame GIF with different content
	gifFrames := []*image.Paletted{}
	pal := color.Palette{color.Black, color.White}
	for f := 0; f < 2; f++ {
		p := image.NewPaletted(image.Rect(0, 0, 12, 12), pal)
		for y := 0; y < 12; y++ {
			for x := 0; x < 12; x++ {
				if x < 6 == (f == 0) {
					p.SetColorIndex(x, y, 1)
				}
			}
		}
		gifFrames = append(gifFrames, p)
	}
	gifBuf := &bytes.Buffer{}
	gifImg := &gif.GIF{Image: gifFrames, Delay: []int{10, 10}, LoopCount: 0}
	if err := gif.EncodeAll(gifBuf, gifImg); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "anim.gif"), gifBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	// img load identifies .png and converts to ASCII with non-zero size
	msg, code := cmdImg([]string{"load", "pic.png", "2", "2"})
	if code != 0 {
		t.Fatalf("img load png failed: %s", msg)
	}
	if len(wallImages) != 1 || wallImages[0].H == 0 || wallImages[0].W == 0 {
		t.Fatalf("png decode failed: %+v", wallImages)
	}

	// video play .gif → manyframeplay
	_, code = cmdVideo([]string{"play", "anim.gif", "4", "4"})
	if code != 0 {
		t.Fatalf("video play gif failed")
	}
	if len(videos) != 1 || !videos[0].Playing || len(videos[0].Frames) < 2 {
		t.Fatalf("gif shouldat least 2 frame: %+v", videos)
	}
	_, code = cmdVideo([]string{"stop", "1"})
	if code != 0 {
		t.Fatalf("stop failed")
	}

	// list should show both the ~ directory scan results and already loaded items
	msg, _ = cmdImg([]string{"list"})
	if !strings.Contains(msg, "pic.png") || !strings.Contains(msg, "anim.gif") {
		t.Fatalf("img list should include a file from ~: %s", msg)
	}
	if !strings.Contains(msg, "Images placed on walls") {
		t.Fatalf("img list should include the loaded item: %s", msg)
	}
	msg, _ = cmdVideo([]string{"list"})
	if !strings.Contains(msg, "anim.gif") {
		t.Fatalf("video list should include the gif: %s", msg)
	}

	// mp4 appears in list but play explicitly rejects it
	if err := os.WriteFile(filepath.Join(dir, "movie.mp4"), []byte("not really mp4"), 0o644); err != nil {
		t.Fatal(err)
	}
	msg, code = cmdVideo([]string{"play", "movie.mp4", "1", "1"})
	if code == 0 || !strings.Contains(msg, "mp4") {
		t.Fatalf("mp4 should clearly report that it is not supported: %s", msg)
	}
	msg, _ = cmdVideo([]string{"list"})
	if !strings.Contains(msg, "movie.mp4") {
		t.Fatalf("video list should include the mp4: %s", msg)
	}
}

// A wall with an image/video should show I on the minimap (not #); nearbyWallCell should find a wall near the player
func TestMinimapMediaMarkerAndAutoWall(t *testing.T) {
	defer func() { wallImages = nil; videos = nil }()
	// manually build a small map
	mw, mh := 12, 12
	grid := make([]byte, mw*mh)
	for i := range grid {
		grid[i] = ' '
	}
	for x := 0; x < mw; x++ {
		grid[x] = '#'           // top row all walls
		grid[mw*(mh-1)+x] = '#' // bottom row all walls
	}
	for y := 0; y < mh; y++ {
		grid[y*mw] = '#'
		grid[y*mw+mw-1] = '#'
	}
	oldGrid := gameMap.grid
	oldW, oldH := gameMap.width, gameMap.height
	oldEgg := gameMap.egg
	gameMap.grid = grid
	gameMap.width = mw
	gameMap.height = mh
	gameMap.egg = nil
	defer func() {
		gameMap.grid = oldGrid
		gameMap.width = oldW
		gameMap.height = oldH
		gameMap.egg = oldEgg
	}()

	px := 5.5
	py := 5.5
	oldPlayer := player
	player.x = px
	player.y = py
	defer func() { player = oldPlayer }()

	// nearest-wall ring search should hit a top-row wall such as (5,0)
	wx, wy, ok := nearbyWallCell()
	if !ok {
		t.Fatalf("nearbyWallCell should find a wall")
	}
	if !gameMap.isWall(wx, wy) {
		t.Fatalf("found cell (%d,%d) is not a wall", wx, wy)
	}

	// Place a video and a pattern near the top row above the player and verify the minimap shows I for both
	videos = append(videos, Video{X: 5, Y: 3, Frames: []WallImage{makeWallImage([]string{"V1"}, 5, 3), makeWallImage([]string{"V2"}, 5, 3)}, Playing: true})

	ensureBuffers(60, 30)
	rh, rw := 30/2, 60/2

	drawMinimap(60, 30)
	// map coordinate (5,3) maps to screen (rw/2+0, rh/2-2)
	sx := rw/2 + int(5-px)
	sy := rh/2 + int(3-py)
	if rows[sy][sx] != 'I' {
		t.Fatalf("video wall should show I on the minimap，got %q at (%d,%d)", rows[sy][sx], sx, sy)
	}

	// paste a static pattern at (6,3); it should also show I
	wallImages = append(wallImages, makeWallImage([]string{"IMG"}, 6, 3))
	drawMinimap(60, 30)
	sx2 := rw/2 + int(6-px)
	if rows[rh/2+int(3-py)][sx2] != 'I' {
		t.Fatalf("image wall should show I on the minimap，got %q", rows[rh/2+int(3-py)][sx2])
	}
	// a plain top-row wall remains #
	sy3 := rh/2 + int(0-py) // map (5,0)
	if rows[sy3][rw/2] != '#' {
		t.Fatalf("plain wall should show # on the minimap，got %q at (%d,%d)", rows[sy3][rw/2], rw/2, sy3)
	}
}

func TestCmdKeySpaceIsTyped(t *testing.T) {
	ui.active = true
	ui.closing = false
	ui.buf = ui.buf[:0]
	ui.out = nil
	handleCmdKey(0, keyboard.KeySpace)
	if string(ui.buf) != " " {
		t.Fatalf("the space key should input a space，got %q", string(ui.buf))
	}
	ui.out = make([]string, 10)
	for i := range ui.out {
		ui.out[i] = "row"
	}
	ui.visible = 4
	ui.scroll = 0
	handleCmdKey(0, keyboard.KeyCtrlU)
	if ui.scroll == 0 {
		t.Fatalf("Ctrl+U should scroll up，scroll=%d", ui.scroll)
	}
	handleCmdKey(0, keyboard.KeyCtrlD)
	if ui.scroll != 0 {
		t.Fatalf("Ctrl+D should scroll back to the bottom")
	}
	ui.active = false
	ui.buf = ui.buf[:0]
}

func TestJump(t *testing.T) {
	player.init(1, 1)
	px := player.x
	player.jumpV = jumpVel
	maxH := 0.0
	for i := 0; i < 200; i++ {
		updatePlayer(0.02)
		if player.jumpY > maxH {
			maxH = player.jumpY
		}
	}
	if maxH < 0.3 {
		t.Errorf("jump height should be at least 0.3，got %.3f", maxH)
	}
	if player.jumpY != 0 || player.jumpV != 0 {
		t.Errorf("jump should land back on the ground，got jumpY=%.3f jumpV=%.3f", player.jumpY, player.jumpV)
	}
	if player.x != px {
		t.Errorf("jump should not change horizontal position")
	}
}
