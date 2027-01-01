package main

import (
	"math/rand"
)

type roomRect struct{ x, y, w, h int }

// regenRoomsSeedWithProgress builds a "rooms & halls" layout: open rectangular
// rooms, pillar clusters, wide L-shaped corridors and a few extra loops.
// Unlike classic recursive-backtracking mazes this generator favours sightlines
// and landmarks, which makes the raycasted 3D model much easier to read.
func (m *Map) regenRoomsSeedWithProgress(size int, seed int64, cb func(GenProgress)) {
	w, h := size, size
	if w < 7 {
		w = 7
	}
	if h < 7 {
		h = 7
	}
	if w%2 == 0 {
		w++
	}
	if h%2 == 0 {
		h++
	}
	reportGen(cb, "Allocating", 10)
	grid := make([]byte, w*h)
	for i := range grid {
		grid[i] = '#'
	}
	rng := rand.New(rand.NewSource(seed))
	setOpen := func(x, y int) {
		if x > 0 && y > 0 && x < w-1 && y < h-1 {
			grid[y*w+x] = ' '
		}
	}
	carveH := func(x0, x1, y int) {
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		for x := x0; x <= x1; x++ {
			setOpen(x, y)
		}
	}
	carveV := func(y0, y1, x int) {
		if y0 > y1 {
			y0, y1 = y1, y0
		}
		for y := y0; y <= y1; y++ {
			setOpen(x, y)
		}
	}

	target := w * h / 550
	if target < 14 {
		target = 14
	}
	if target > 180 {
		target = 180
	}
	var rooms []roomRect
	for attempt := 0; attempt < target*14 && len(rooms) < target; attempt++ {
		rw := 5 + rng.Intn(9)
		rh := 4 + rng.Intn(7)
		if rw >= w-2 || rh >= h-2 {
			continue
		}
		rx := 1 + rng.Intn(w-rw-2)
		ry := 1 + rng.Intn(h-rh-2)
		overlap := false
		for _, r := range rooms {
			if rx <= r.x+r.w+1 && rx+rw+1 >= r.x && ry <= r.y+r.h+1 && ry+rh+1 >= r.y {
				overlap = true
				break
			}
		}
		if overlap {
			continue
		}
		for y := ry; y < ry+rh; y++ {
			for x := rx; x < rx+rw; x++ {
				setOpen(x, y)
			}
		}
		rooms = append(rooms, roomRect{rx, ry, rw, rh})
	}
	reportGen(cb, "Corridors", 45)
	for i := 1; i < len(rooms); i++ {
		a, b := rooms[i-1], rooms[i]
		ax, ay := a.x+a.w/2, a.y+a.h/2
		bx, by := b.x+b.w/2, b.y+b.h/2
		if rng.Intn(2) == 0 {
			carveH(ax, bx, ay)
			carveV(ay, by, bx)
		} else {
			carveV(ay, by, ax)
			carveH(ax, bx, by)
		}
	}
	// A few extra links create loops so the player is never trapped in a dead end.
	for i := 0; len(rooms) > 0 && i < len(rooms)/5; i++ {
		a := rooms[rng.Intn(len(rooms))]
		b := rooms[rng.Intn(len(rooms))]
		carveH(a.x+a.w/2, b.x+b.w/2, a.y+a.h/2)
		carveV(a.y+a.h/2, b.y+b.h/2, b.x+b.w/2)
	}
	reportGen(cb, "Pillars", 70)
	for _, r := range rooms {
		if r.w < 7 || r.h < 6 || rng.Intn(3) == 0 {
			continue
		}
		px := r.x + 2 + rng.Intn(r.w-4)
		py := r.y + 2 + rng.Intn(r.h-4)
		setCell := func(x, y int, c byte) {
			if x > 0 && y > 0 && x < w-1 && y < h-1 {
				grid[y*w+x] = c
			}
		}
		setCell(px, py, '#')
		if rng.Intn(2) == 0 && px+1 < r.x+r.w-1 {
			setCell(px+1, py, '#')
		}
		if rng.Intn(2) == 0 && py+1 < r.y+r.h-1 {
			setCell(px, py+1, '#')
		}
	}
	// Central plaza for landmarks and the world core.
	cx, cy := w/2, h/2
	if w >= 41 && h >= 41 {
		for dy := -3; dy <= 3; dy++ {
			for dx := -3; dx <= 3; dx++ {
				setOpen(cx+dx, cy+dy)
			}
		}
	}
	if len(rooms) > 0 {
		r := rooms[0]
		m.startX, m.startY = r.x+r.w/2, r.y+r.h/2
	} else {
		m.startX, m.startY = 1, 1
		setOpen(1, 1)
	}
	grid[m.startY*w+m.startX] = ' '
	m.width, m.height, m.seed, m.grid = w, h, seed, grid
	reportGen(cb, "Egg walls", 90)
	m.fillEggs(rng)
	m.explored = make([]byte, len(grid))
	m.eggClaimed = make([]byte, len(grid))
	m.placeStair(rng)
	m.generator = genRooms
	reportGen(cb, "Ready", 100)
}
