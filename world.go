package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/eiannone/keyboard"
)

// ---- door ----

type Door struct {
	X, Y int
	Open bool
}

var doors []Door

func doorIdxAt(x, y int) int {
	for i := range doors {
		if doors[i].X == x && doors[i].Y == y {
			return i
		}
	}
	return -1
}

func closedDoorAt(x, y int) bool {
	if i := doorIdxAt(x, y); i >= 0 && !doors[i].Open {
		return true
	}
	return false
}

func isBlocked(x, y int) bool {
	if gameMap.isWall(x, y) {
		return true
	}
	return closedDoorAt(x, y)
}

func frontCell() (int, int, bool) {
	fx := int(player.x + math.Sin(player.angle)*0.8)
	fy := int(player.y + math.Cos(player.angle)*0.8)
	if !gameMap.InBounds(fx, fy) {
		return 0, 0, false
	}
	return fx, fy, true
}

func nearbyWallCell() (int, int, bool) {
	px, py := int(player.x), int(player.y)
	g := gameMap
	for r := 1; r <= 8; r++ {
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if absInt(dx) != r && absInt(dy) != r {
					continue
				}
				x, y := px+dx, py+dy
				if !g.InBounds(x, y) {
					continue
				}
				if _, _, im := imgLinkAt(x, y); im != nil {
					continue
				}
				if g.EggAt(x, y) != 0 {
					continue
				}
				if g.Cell(x, y) == '#' {
					return x, y, true
				}
			}
		}
	}
	return 0, 0, false
}

func removeDoorAt(x, y int) {
	for i := range doors {
		if doors[i].X == x && doors[i].Y == y {
			doors = append(doors[:i], doors[i+1:]...)
			syncDoors()
			return
		}
	}
}

func placeDoor(x, y int) (string, int) {
	if gameMap.isWall(x, y) {
		return fmt.Sprintf("(%d,%d) is a wall; cannot place a door", x, y), 1
	}
	if doorIdxAt(x, y) >= 0 {
		return fmt.Sprintf("(%d,%d) already has a door", x, y), 1
	}
	doors = append(doors, Door{X: x, Y: y})
	syncDoors()
	return fmt.Sprintf("Door placed at (%d,%d)", x, y), 0
}

func syncDoors() {
	gameMap.doors = append([]Door{}, doors...)
}

func doorListText() string {
	if len(doors) == 0 {
		return "No doors"
	}
	var out []string
	for i, d := range doors {
		state := "OPEN"
		if !d.Open {
			state = "CLOSED"
		}
		out = append(out, fmt.Sprintf("#%d door (%d,%d) %s", i, d.X, d.Y, state))
	}
	return strings.Join(out, "\n")
}

var currentFloor = 1

type bookmark struct {
	Name  string
	X, Y  float64
	Floor int
	Seed  int64
}

var bookmarks []bookmark

func floorSeed(f int) int64 {
	return int64(f)*48271 + 0xCAFEBABE
}

// ---- editmode ----

var editMode bool
var curX, curY int
var grabbedCell byte = ' '
var grabbedDoor bool
var grabDoorID = -1

func setEditMode(on bool) string {
	if on {
		editMode = true
		curX, curY = int(player.x), int(player.y)
		return "Edit mode: 2/8/4/6 or arrows move cursor, 0 empty, 1 wall, Space toggle, D door, G grab, P place, Q quit"
	}
	editMode = false
	return "Left edit mode"
}

func handleEditKey(char rune, key keyboard.Key) bool {
	switch {
	case key == keyboard.KeyArrowUp || char == '8':
		if gameMap.infinite || curY > 0 {
			curY--
		}
		return true
	case key == keyboard.KeyArrowDown || char == '2':
		if gameMap.infinite || curY < gameMap.height-1 {
			curY++
		}
		return true
	case key == keyboard.KeyArrowLeft || char == '4':
		if gameMap.infinite || curX > 0 {
			curX--
		}
		return true
	case key == keyboard.KeyArrowRight || char == '6':
		if gameMap.infinite || curX < gameMap.width-1 {
			curX++
		}
		return true
	case char == 'Q' || char == 'q' || key == keyboard.KeyEsc || char == 27:
		setEditMode(false)
		setStatus("Left edit mode")
		return true
	case char == ' ' || key == keyboard.KeySpace:
		if gameMap.Cell(curX, curY) == '#' {
			gameMap.SetCell(curX, curY, ' ')
		} else {
			gameMap.SetCell(curX, curY, '#')
		}
		removeDoorAt(curX, curY)
		return true
	case char == '0':
		gameMap.SetCell(curX, curY, ' ')
		removeDoorAt(curX, curY)
		return true
	case char == '1':
		gameMap.SetCell(curX, curY, '#')
		removeDoorAt(curX, curY)
		return true
	case char == 'D' || char == 'd':
		placeDoor(curX, curY)
		return true
	case char == 'G' || char == 'g':
		grabbedCell = gameMap.Cell(curX, curY)
		grabDoorID = doorIdxAt(curX, curY)
		grabbedDoor = grabDoorID >= 0
		setStatus(fmt.Sprintf("Grabbed: %q (%s)", grabbedCell, map[bool]string{true: "with door", false: "no door"}[grabbedDoor]))
		return true
	case char == 'P' || char == 'p':
		gameMap.SetCell(curX, curY, grabbedCell)
		removeDoorAt(curX, curY)
		if grabbedDoor {
			placeDoor(curX, curY)
			if i := doorIdxAt(curX, curY); i >= 0 {
				doors[i].Open = doors[grabDoorID].Open
			}
		}
		setStatus("Placed")
		return true
	case key == keyboard.KeyEnter:
		return true
	}
	return false
}

// ---- command ----

func toggleDoorAhead() bool {
	x, y, ok := frontCell()
	if !ok {
		setStatus("No position ahead")
		return false
	}
	i := doorIdxAt(x, y)
	if i < 0 {
		return false
	}
	doors[i].Open = !doors[i].Open
	syncDoors()
	setStatus(fmt.Sprintf("Door #%d (%d,%d) %s", i, x, y, map[bool]string{true: "opened", false: "closed"}[doors[i].Open]))
	return true
}

func cmdDoor(args []string) (string, int) {
	if len(args) == 0 {
		if x, y, ok := frontCell(); ok {
			return placeDoor(x, y)
		}
		return "No position ahead to place", 1
	}
	switch args[0] {
	case "open":
		if len(args) > 1 && args[1] == "all" {
			n := 0
			for i := range doors {
				if !doors[i].Open {
					doors[i].Open = true
					n++
				}
			}
			syncDoors()
			return fmt.Sprintf("Opened %d doors", n), 0
		}
		if x, y, ok := frontCell(); ok {
			if i := doorIdxAt(x, y); i >= 0 {
				doors[i].Open = true
				syncDoors()
				return fmt.Sprintf("Door #%d (%d,%d) opened", i, x, y), 0
			}
			return fmt.Sprintf("No door ahead at (%d,%d)", x, y), 1
		}
		return "No position ahead", 1
	case "close":
		if len(args) > 1 && args[1] == "all" {
			n := 0
			for i := range doors {
				if doors[i].Open {
					doors[i].Open = false
					n++
				}
			}
			syncDoors()
			return fmt.Sprintf("Closed %d doors", n), 0
		}
		if x, y, ok := frontCell(); ok {
			if i := doorIdxAt(x, y); i >= 0 {
				doors[i].Open = false
				syncDoors()
				return fmt.Sprintf("Door #%d (%d,%d) closed", i, x, y), 0
			}
			return fmt.Sprintf("No door ahead at (%d,%d)", x, y), 1
		}
		return "No position ahead", 1
	case "list":
		return doorListText(), 0
	default:
		if len(args) == 2 {
			x, err1 := strconv.Atoi(args[0])
			y, err2 := strconv.Atoi(args[1])
			if err1 == nil && err2 == nil {
				return placeDoor(x, y)
			}
			return "Coordinates must be integers", 1
		}
		return "Usage: door [x y | open|close [all] | list]", 1
	}
}

func cmdBookmark(args []string) (string, int) {
	name := strings.ToLower(strings.Join(args, "_"))
	if name == "" {
		name = fmt.Sprintf("point%d", len(bookmarks)+1)
	}
	for i := range bookmarks {
		if bookmarks[i].Name == name {
			bookmarks[i].X, bookmarks[i].Y = player.x, player.y
			bookmarks[i].Floor = currentFloor
			bookmarks[i].Seed = gameMap.seed
			return fmt.Sprintf("Bookmark %s updated to (%d,%d) floor%d", name, int(player.x), int(player.y), currentFloor), 0
		}
	}
	bookmarks = append(bookmarks, bookmark{Name: name, X: player.x, Y: player.y, Floor: currentFloor, Seed: gameMap.seed})
	return fmt.Sprintf("Bookmark %s saved at (%d,%d) floor%d", name, int(player.x), int(player.y), currentFloor), 0
}

func cmdGoto(args []string) (string, int) {
	if len(args) < 1 {
		if len(bookmarks) == 0 {
			return "No bookmarks yet (use bookmark [name] to save current position)", 0
		}
		var names []string
		for _, b := range bookmarks {
			names = append(names, fmt.Sprintf("%s:floor%d", b.Name, b.Floor))
		}
		return "Bookmarks: " + strings.Join(names, ","), 0
	}
	name := strings.ToLower(strings.Join(args, "_"))
	for _, b := range bookmarks {
		if b.Name != name {
			continue
		}
		if b.Floor != currentFloor && !gameMap.infinite {
			mazeBase := mazeSize
			if mazeBase < 7 {
				mazeBase = gameMap.width
			}
			gameMap.regenSeed(mazeBase, b.Seed)
			currentFloor = b.Floor
			openMode = false
			doors = nil
		}
		player.x, player.y = b.X, b.Y
		return fmt.Sprintf("Teleported to bookmark %s (floor%d)", name, currentFloor), 0
	}
	return fmt.Sprintf("No bookmark %s", name), 1
}

func cmdElevator(args []string) (string, int) {
	f := currentFloor + 1
	if len(args) > 0 {
		switch {
		case strings.EqualFold(args[0], "list"):
			return "Floor maze seed is fixed and reproducible", 0
		case strings.EqualFold(args[0], "home"):
			f = 1
		default:
			if n, err := strconv.Atoi(args[0]); err == nil && n >= 1 {
				f = n
			} else {
				return "Usage: elevator [floor|home|list]", 1
			}
		}
	}
	enterFloor(f)
	return fmt.Sprintf("Elevator arrived at floor %d", currentFloor), 0
}

func cmdEdit(args []string) (string, int) {
	if len(args) > 0 && (args[0] == "off" || args[0] == "0") {
		return setEditMode(false), 0
	}
	return setEditMode(true), 0
}

func drawEditWindow(w, h int) {
	rw, rh := w/2, h/2
	if rw < 8 || rh < 8 {
		return
	}
	for y := 0; y < rh; y++ {
		for x := 0; x < rw; x++ {
			colorRows[y][x] = 0
			if y == 0 || y == rh-1 || x == 0 || x == rw-1 {
				rows[y][x] = '|'
				continue
			}
			gx := curX + (x - rw/2)
			gy := curY + (y - rh/2)
			if !gameMap.InBounds(gx, gy) {
				rows[y][x] = ' '
				continue
			}
			if doorIdxAt(gx, gy) >= 0 {
				rows[y][x] = 'D'
				continue
			}
			if _, _, im := imgLinkAt(gx, gy); im != nil {
				rows[y][x] = 'I'
				continue
			}
			if gameMap.Cell(gx, gy) == '#' {
				rows[y][x] = '#'
				if gameMap.EggAt(gx, gy) != 0 {
					rows[y][x] = '%'
				}
			} else {
				rows[y][x] = ' '
			}
		}
	}
	rows[rh/2][rw/2] = '@'
	legend := "Edit view  cursor@ doorD  move with 2/8/4/6 or arrows"
	if rh > 1 && rw > 2 {
		r := rows[1]
		for i := 1; i < rw-1 && i-1 < len(legend); i++ {
			r[i] = rune(legend[i-1])
		}
	}
}

func editTarget(args []string) (int, int, bool) {
	if len(args) >= 2 {
		x, err1 := strconv.Atoi(args[0])
		y, err2 := strconv.Atoi(args[1])
		if err1 != nil || err2 != nil || !gameMap.InBounds(x, y) {
			return 0, 0, false
		}
		return x, y, true
	}
	if len(args) == 1 {
		return 0, 0, false
	}
	if !editMode {
		setEditMode(true)
	}
	return curX, curY, true
}

func cmdGrab(args []string) (string, int) {
	x, y, ok := editTarget(args)
	if !ok {
		return "Usage: grab [x y] (default: edit cursor)", 1
	}
	grabbedCell = gameMap.Cell(x, y)
	grabDoorID = doorIdxAt(x, y)
	grabbedDoor = grabDoorID >= 0
	return fmt.Sprintf("Grabbed %q (%d,%d) %s", grabbedCell, x, y, map[bool]string{true: "with door", false: "no door"}[grabbedDoor]), 0
}

func cmdPlace(args []string) (string, int) {
	x, y, ok := editTarget(args)
	if !ok {
		return "Usage: place [x y] (default: edit cursor)", 1
	}
	gameMap.SetCell(x, y, grabbedCell)
	removeDoorAt(x, y)
	note := ""
	if grabbedDoor {
		placeDoor(x, y)
		if j := doorIdxAt(x, y); j >= 0 && grabDoorID >= 0 && grabDoorID < len(doors) {
			doors[j].Open = doors[grabDoorID].Open
		}
		note = " (with door)"
	}
	return fmt.Sprintf("Placed %q at (%d,%d)%s", grabbedCell, x, y, note), 0
}

func doorTexture(edge float64, y, ds, de int, wx float64) rune {
	t := float64(y-ds) / float64(max(1, de-ds))
	switch {
	case edge < 0.08:
		return '|'
	case t < 0.12 || t > 0.88:
		return '-'
	case wx > 0.38 && wx < 0.62 && t > 0.38 && t < 0.62:
		return '*'
	case t > 0.28 && t < 0.72:
		return '+'
	default:
		return '#'
	}
}

func coreTexture(wx float64, y, ds, de int) rune {
	t := float64(y-ds) / float64(max(1, de-ds))
	if wx > 0.25 && wx < 0.75 && t > 0.2 && t < 0.8 {
		return '*'
	}
	return '@'
}
