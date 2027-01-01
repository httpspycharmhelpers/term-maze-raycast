package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

type ansiCell struct {
	r  rune
	fg uint32
	bg uint32
}

type ansiCanvas struct {
	cols int
	rows int
	x    int
	y    int
	fg   uint32
	bg   uint32
	grid []ansiCell
	buf  []byte
	mode int
}

func newANSICanvas(cols, rows int) *ansiCanvas {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	c := &ansiCanvas{cols: cols, rows: rows, x: -1, y: -1}
	c.clear()
	return c
}

func (c *ansiCanvas) clear() {
	c.grid = make([]ansiCell, c.cols*c.rows)
	c.x, c.y = 0, 0
	c.fg, c.bg = 0, 0
}

func (c *ansiCanvas) place(r rune) {
	if c.x < 0 || c.y < 0 || c.x >= c.cols || c.y >= c.rows {
		return
	}
	c.grid[c.y*c.cols+c.x] = ansiCell{r: r, fg: c.fg, bg: c.bg}
	c.x++
	if c.x >= c.cols {
		c.x = 0
		c.y++
		if c.y >= c.rows {
			c.y = 0
		}
	}
}

func (c *ansiCanvas) feed(data []byte) {
	for i := 0; i < len(data); {
		b := data[i]
		switch c.mode {
		case 1:
			if b == '[' {
				c.buf = c.buf[:0]
				c.mode = 2
				i++
				continue
			}
			c.mode = 0
			i++
		case 2:
			if b >= 0x40 && b <= 0x7e {
				c.dispatch(b)
				c.mode = 0
				i++
				continue
			}
			c.buf = append(c.buf, b)
			i++
		default:
			if b == 0x1b {
				c.mode = 1
				i++
				continue
			}
			if b < 0x20 {
				i++
				continue
			}
			if b < 0x80 {
				c.place(rune(b))
				i++
				continue
			}
			r, size := utf8.DecodeRune(data[i:])
			if size < 1 {
				size = 1
			}
			c.place(r)
			i += size
		}
	}
}

func (c *ansiCanvas) params() []int {
	var out []int
	for _, p := range strings.Split(string(c.buf), ";") {
		if p == "" {
			out = append(out, 0)
			continue
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			n = 0
		}
		out = append(out, n)
	}
	return out
}

func (c *ansiCanvas) dispatch(final byte) {
	p := c.params()
	switch final {
	case 'H', 'f':
		row, col := 1, 1
		if len(p) > 0 && p[0] > 0 {
			row = p[0]
		}
		if len(p) > 1 && p[1] > 0 {
			col = p[1]
		}
		c.x, c.y = col-1, row-1
		if c.x >= c.cols {
			c.x = c.cols - 1
		}
		if c.y >= c.rows {
			c.y = c.rows - 1
		}
	case 'A':
		c.y -= firstParam(p, 1)
	case 'B':
		c.y += firstParam(p, 1)
	case 'C':
		c.x += firstParam(p, 1)
	case 'D':
		c.x -= firstParam(p, 1)
	case 'J':
		if len(p) > 0 && p[0] == 2 {
			c.clear()
		}
	case 'K':
		if c.y >= 0 && c.y < c.rows {
			start := 0
			if c.x > 0 && c.x < c.cols {
				start = c.x
			}
			for x := start; x < c.cols; x++ {
				c.grid[c.y*c.cols+x] = ansiCell{}
			}
		}
	case 'm':
		for i := 0; i < len(p); {
			switch p[i] {
			case 0:
				c.fg, c.bg = 0, 0
				i++
			case 38, 48:
				selector := p[i]
				var color uint32
				if i+4 < len(p) && p[i+1] == 2 {
					color = uint32(byte(p[i+2]))<<16 | uint32(byte(p[i+3]))<<8 | uint32(byte(p[i+4]))
					i += 5
				} else if i+2 < len(p) && p[i+1] == 5 {
					color = ansi256(p[i+2])
					i += 3
				} else {
					i++
				}
				if selector == 38 {
					c.fg = color
				} else {
					c.bg = color
				}
			default:
				i++
			}
		}
	}
}

func firstParam(p []int, fallback int) int {
	if len(p) > 0 && p[0] > 0 {
		return p[0]
	}
	return fallback
}

func ansi256(n int) uint32 {
	if n < 0 {
		n = 0
	}
	if n > 255 {
		n = 255
	}
	if n < 16 {
		v := []uint32{0, 128, 255}[n%3]
		return v<<16 | v<<8 | v
	}
	if n < 232 {
		v := n - 16
		r := v / 36
		g := (v % 36) / 6
		b := v % 6
		level := func(x int) uint32 {
			if x == 0 {
				return 0
			}
			return uint32(55 + x*40)
		}
		return level(r)<<16 | level(g)<<8 | level(b)
	}
	v := uint32(8 + (n-232)*10)
	return v<<16 | v<<8 | v
}

func (c *ansiCanvas) frame() WallImage {
	lines := make([]string, c.rows*2)
	colors := make([][]uint32, c.rows*2)
	for y := 0; y < c.rows; y++ {
		topLine := make([]rune, c.cols)
		botLine := make([]rune, c.cols)
		topColors := make([]uint32, c.cols)
		botColors := make([]uint32, c.cols)
		for x := 0; x < c.cols; x++ {
			cell := c.grid[y*c.cols+x]
			topLine[x], botLine[x] = ' ', ' '
			topColors[x], botColors[x] = cell.fg, cell.bg
		}
		lines[y*2], colors[y*2] = string(topLine), topColors
		lines[y*2+1], colors[y*2+1] = string(botLine), botColors
	}
	im := makeWallImage(lines, 0, 0)
	im.Colors = colors
	return im
}

type modProjection struct {
	id          string
	name        string
	x           int
	y           int
	args        []string
	cols        int
	rows        int
	cmd         *exec.Cmd
	canvas      *ansiCanvas
	input       *os.File
	interactive bool
	waited      chan struct{}
	mu          sync.Mutex
}

var projections = map[string]*modProjection{}
var projectionMu sync.Mutex

type projectionWanted struct {
	id          string
	name        string
	path        string
	args        []string
	x           int
	y           int
	cols        int
	rows        int
	interactive bool
}

func wantedProjections() []projectionWanted {
	var out []projectionWanted
	for _, m := range installedMods {
		if !m.Enabled {
			continue
		}
		if !isModFlag(m.Init["project"]) && !isModFlag(m.Manifest["project"]) {
			continue
		}
		path := modExecutablePath(m)
		if path == "" {
			continue
		}
		w := projectionWanted{
			id:          m.ID,
			name:        firstNonEmpty(firstCommandName(m), m.ID),
			path:        path,
			x:           3,
			y:           3,
			cols:        40,
			rows:        20,
			interactive: isModFlag(firstNonEmpty(m.Init["project_input"], m.Manifest["project_input"])),
		}
		if n, err := strconv.Atoi(m.Init["project_x"]); err == nil {
			w.x = n
		}
		if n, err := strconv.Atoi(m.Init["project_y"]); err == nil {
			w.y = n
		}
		if n, err := strconv.Atoi(m.Init["project_cols"]); err == nil && n > 0 {
			w.cols = n
		}
		if n, err := strconv.Atoi(m.Init["project_rows"]); err == nil && n > 0 {
			w.rows = n
		}
		for _, a := range strings.Fields(firstNonEmpty(m.Init["project_args"], m.Manifest["project_args"])) {
			if strings.HasPrefix(a, "-w") && len(a) > 2 {
				if n, err := strconv.Atoi(strings.TrimPrefix(a, "-w")); err == nil && n > 0 {
					w.cols = n
				}
			}
			if strings.HasPrefix(a, "-h") && len(a) > 2 {
				if n, err := strconv.Atoi(strings.TrimPrefix(a, "-h")); err == nil && n > 0 {
					w.rows = n
				}
			}
			w.args = append(w.args, a)
		}
		out = append(out, w)
	}
	return out
}

func firstCommandName(m ModInfo) string {
	names := modCommandNames(m)
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

func isModFlag(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on", "wall":
		return true
	}
	return false
}

func parseProjectionSize(args []string, cols, rows int) (int, int) {
	for i, a := range args {
		if (a == "-w" || a == "-h") && i+1 < len(args) {
			n, err := strconv.Atoi(args[i+1])
			if err == nil && n > 0 {
				if a == "-w" {
					cols = n
				} else {
					rows = n
				}
			}
			continue
		}
		if strings.HasPrefix(a, "-w") && len(a) > 2 {
			if n, err := strconv.Atoi(strings.TrimPrefix(a, "-w")); err == nil && n > 0 {
				cols = n
			}
		}
		if strings.HasPrefix(a, "-h") && len(a) > 2 {
			if n, err := strconv.Atoi(strings.TrimPrefix(a, "-h")); err == nil && n > 0 {
				rows = n
			}
		}
	}
	return cols, rows
}

func startProjection(w projectionWanted) (*modProjection, error) {
	cmd := exec.Command(w.path, w.args...)
	var input *os.File
	if w.interactive {
		stdin, err := cmd.StdinPipe()
		if err != nil {
			return nil, fmt.Errorf("stdin pipe: %w", err)
		}
		input = stdin.(*os.File)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		if input != nil {
			input.Close()
		}
		return nil, err
	}
	p := &modProjection{
		id: w.id, name: w.name, x: w.x, y: w.y, args: append([]string{}, w.args...),
		cols: w.cols, rows: w.rows, cmd: cmd, canvas: newANSICanvas(w.cols, w.rows),
		input: input, interactive: w.interactive, waited: make(chan struct{}),
	}
	go func() {
		buf := make([]byte, 8192)
		for {
			n, err := stdout.Read(buf)
			if n > 0 {
				p.mu.Lock()
				p.canvas.feed(buf[:n])
				p.mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()
	// Always reap the child so exited projections never become zombies.
	go func() { _ = cmd.Wait(); close(p.waited) }()
	return p, nil
}

func stopProjection(p *modProjection) {
	if p == nil {
		return
	}
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
	<-p.waited
	if p.input != nil {
		_ = p.input.Close()
	}
}

func replaceProjection(w projectionWanted) (*modProjection, error) {
	projectionMu.Lock()
	defer projectionMu.Unlock()
	if old, ok := projections[w.id]; ok {
		stopProjection(old)
		delete(projections, w.id)
	}
	p, err := startProjection(w)
	if err == nil {
		projections[w.id] = p
	}
	return p, err
}

func prefixedArgValue(v, prefix string) string {
	v = strings.TrimSpace(v)
	if prefix == "" || v == "" || strings.HasPrefix(v, prefix) || strings.Contains(v, ":") || strings.Contains(v, "/") {
		return v
	}
	return prefix + v
}

func parseSourceSize(v string) (int, int, bool) {
	wh := strings.Split(v, "+")[0]
	parts := strings.Split(wh, "x")
	if len(parts) != 2 {
		return 0, 0, false
	}
	w, err1 := strconv.Atoi(parts[0])
	h, err2 := strconv.Atoi(parts[1])
	return w, h, err1 == nil && err2 == nil && w > 0 && h > 0
}

func trailingProjectionPos(args []string) (x, y int, rest []string, ok bool) {
	if len(args) >= 2 {
		ix, err1 := strconv.Atoi(args[len(args)-2])
		iy, err2 := strconv.Atoi(args[len(args)-1])
		if err1 == nil && err2 == nil {
			return ix, iy, append([]string{}, args[:len(args)-2]...), true
		}
	}
	x, y, ok = parseWallPos(nil)
	return x, y, append([]string{}, args...), ok
}

func translateProjectionArgs(spec modCommandSpec, args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "-c":
			if spec.ArgC != "" && i+1 < len(args) {
				out = append(out, spec.ArgC, prefixedArgValue(args[i+1], spec.ArgCPrefix))
				i++
			} else {
				out = append(out, a)
			}
		case "-w":
			if spec.ArgW != "" && i+1 < len(args) {
				out = append(out, spec.ArgW, args[i+1])
				i++
			} else {
				out = append(out, a)
			}
		case "-s":
			if spec.ArgS != "" && i+1 < len(args) {
				v := args[i+1]
				out = append(out, spec.ArgS, v)
				if w, h, ok := parseSourceSize(v); ok && spec.ArgSDivX > 0 && spec.ArgSDivY > 0 && spec.ArgCols != "" && spec.ArgRows != "" {
					cols := clampInt(w/spec.ArgSDivX, 8, 240)
					rows := clampInt(h/spec.ArgSDivY, 4, 80)
					out = append(out, spec.ArgCols, strconv.Itoa(cols), spec.ArgRows, strconv.Itoa(rows))
				}
				i++
			} else {
				out = append(out, a)
			}
		case "-cols":
			if spec.ArgCols != "" && i+1 < len(args) {
				out = append(out, spec.ArgCols, args[i+1])
				i++
			} else {
				out = append(out, a)
			}
		case "-rows":
			if spec.ArgRows != "" && i+1 < len(args) {
				out = append(out, spec.ArgRows, args[i+1])
				i++
			} else {
				out = append(out, a)
			}
		default:
			out = append(out, a)
		}
	}
	return out
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func projectionIDs() []string {
	projectionMu.Lock()
	defer projectionMu.Unlock()
	ids := make([]string, 0, len(projections))
	for id := range projections {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func projectionNumber(id string) int {
	for i, cur := range projectionIDs() {
		if cur == id {
			return i + 1
		}
	}
	return 0
}

func runProjectionModCommand(spec modCommandSpec, args []string) cmdResult {
	usageFlags := spec.Usage
	if usageFlags == "" {
		usageFlags = "[flags] [x y]"
	}
	usage := "Usage: " + spec.Name + " " + usageFlags + " | list | stop [id] | remove <id|all>"
	if len(args) == 0 {
		return cmdResult{text: usage, code: 1}
	}
	if len(args) > 0 {
		switch args[0] {
		case "list":
			out := listProjections()
			if len(out) == 0 {
				return cmdResult{text: "No projections", code: 0}
			}
			return cmdResult{text: strings.Join(out, "\n"), code: 0}
		case "stop":
			if len(args) < 2 {
				n := len(projectionIDs())
				if n == 0 {
					return cmdResult{text: "No projections playing", code: 0}
				}
				stopNamedProjection("all")
				return cmdResult{text: fmt.Sprintf("Stopped all %d projections", n), code: 0}
			}
			id, err := strconv.Atoi(args[1])
			ids := projectionIDs()
			if err != nil || id < 1 || id > len(ids) {
				return cmdResult{text: fmt.Sprintf("Invalid id (1-%d)", len(ids)), code: 1}
			}
			stopNamedProjection(ids[id-1])
			return cmdResult{text: fmt.Sprintf("Stopped projection #%d", id), code: 0}
		case "remove":
			if len(args) < 2 {
				return cmdResult{text: "Usage: " + spec.Name + " remove <id|all>", code: 1}
			}
			if args[1] == "all" {
				n := len(projectionIDs())
				stopNamedProjection("all")
				return cmdResult{text: fmt.Sprintf("Removed all %d projections", n), code: 0}
			}
			id, err := strconv.Atoi(args[1])
			ids := projectionIDs()
			if err != nil || id < 1 || id > len(ids) {
				return cmdResult{text: fmt.Sprintf("Invalid id (1-%d)", len(ids)), code: 1}
			}
			stopNamedProjection(ids[id-1])
			return cmdResult{text: fmt.Sprintf("Removed projection #%d", id), code: 0}
		case "play":
			args = args[1:]
		}
	}
	x, y, flags, ok := trailingProjectionPos(args)
	if !ok {
		return cmdResult{text: "No wall position available", code: 1}
	}
	extra := translateProjectionArgs(spec, flags)
	w := projectionWanted{
		id: spec.ID, name: spec.Name, path: spec.Path,
		args: append(append([]string{}, spec.Args...), extra...),
		x:    x, y: y, cols: spec.Cols, rows: spec.Rows,
		interactive: spec.Interactive,
	}
	w.cols, w.rows = parseProjectionSize(w.args, w.cols, w.rows)
	p, err := replaceProjection(w)
	if err != nil {
		return cmdResult{text: spec.Name + ": " + err.Error(), code: 1}
	}
	mode := "wall projection"
	if p.interactive {
		mode = "interactive wall projection"
	}
	return cmdResult{text: fmt.Sprintf("%s #%d playing on wall (%d,%d) (%s, %dx%d; use %s stop)", spec.Name, projectionNumber(spec.ID), x, y, mode, w.cols, w.rows, spec.Name), code: 0}
}

func listProjections() []string {
	projectionMu.Lock()
	defer projectionMu.Unlock()
	ids := make([]string, 0, len(projections))
	for id := range projections {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []string
	for i, id := range ids {
		p := projections[id]
		args := strings.Join(p.args, " ")
		if args == "" {
			args = "-"
		}
		name := p.name
		if name == "" {
			name = id
		}
		out = append(out, fmt.Sprintf("#%d %s (%d,%d) %dx%d args:%s", i+1, name, p.x, p.y, p.cols, p.rows, args))
	}
	return out
}

func stopNamedProjection(id string) bool {
	projectionMu.Lock()
	defer projectionMu.Unlock()
	found := false
	for cur, p := range projections {
		if id != "all" && cur != id {
			continue
		}
		stopProjection(p)
		delete(projections, cur)
		found = true
	}
	return found
}

func projectionAt(x, y int) *modProjection {
	projectionMu.Lock()
	defer projectionMu.Unlock()
	for _, p := range projections {
		if p.x == x && p.y == y {
			return p
		}
	}
	return nil
}

func sendProjectionKey(p *modProjection, data []byte) {
	if p == nil || p.input == nil {
		return
	}
	_, _ = p.input.Write(data)
}

func syncProjections() {
	want := wantedProjections()
	wantByID := map[string]projectionWanted{}
	for _, w := range want {
		wantByID[w.id] = w
	}

	projectionMu.Lock()
	for id, p := range projections {
		if _, ok := wantByID[id]; !ok {
			stopProjection(p)
			delete(projections, id)
		}
	}
	for _, w := range want {
		if _, ok := projections[w.id]; ok {
			continue
		}
		p, err := startProjection(w)
		if err == nil {
			projections[w.id] = p
		}
	}
	projectionMu.Unlock()
}

func stopAllProjections() {
	projectionMu.Lock()
	defer projectionMu.Unlock()
	for id, p := range projections {
		stopProjection(p)
		delete(projections, id)
	}
}

func projectionFrameAt(x, y int) *WallImage {
	projectionMu.Lock()
	defer projectionMu.Unlock()
	for _, p := range projections {
		if p.x != x || p.y != y {
			continue
		}
		p.mu.Lock()
		frame := p.canvas.frame()
		p.mu.Unlock()
		frame.X, frame.Y = x, y
		return &frame
	}
	return nil
}
