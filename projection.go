package main

import (
	"io"
	"os/exec"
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
	id     string
	x      int
	y      int
	cmd    *exec.Cmd
	canvas *ansiCanvas
	mu     sync.Mutex
}

var projections = map[string]*modProjection{}
var projectionMu sync.Mutex

type projectionWanted struct {
	id   string
	path string
	args []string
	x    int
	y    int
	cols int
	rows int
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
		w := projectionWanted{id: m.ID, path: path, x: 3, y: 3, cols: 40, rows: 20}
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

func isModFlag(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on", "wall":
		return true
	}
	return false
}

func startProjection(w projectionWanted) (*modProjection, error) {
	cmd := exec.Command(w.path, w.args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &modProjection{id: w.id, x: w.x, y: w.y, cmd: cmd, canvas: newANSICanvas(w.cols, w.rows)}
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
	return p, nil
}

func stopProjection(p *modProjection) {
	if p == nil {
		return
	}
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
		_ = p.cmd.Wait()
	}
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
