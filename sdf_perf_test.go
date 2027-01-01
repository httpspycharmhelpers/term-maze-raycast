package main

import (
	"fmt"
	"testing"
	"time"
)

func TestSDFRenderPerf(t *testing.T) {
	sdfWorld.active = true
	sdfWorld.seed = 2026
	sdfWorld.levelSeed = 2026 ^ sdfLevelSalt
	resetSDFLevel()
	w, h := 80, 24
	screen.width, screen.height = w, h
	ensureBuffers(w, h)
	t0 := time.Now()
	for i := 0; i < 3; i++ {
		renderInfiniteSDF(w, h)
	}
	fmt.Printf("SDF %dx%d: %v per frame\n", w, h, time.Since(t0)/3)
}
