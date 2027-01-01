package main

import (
	"fmt"
	"math"
	"testing"
	"time"
)

func TestSDFRenderPerf(t *testing.T) {
	sdfWorld.active = true
	sdfWorld.seed = 2026
	sdfWorld.level = 0
	resetSDFLevel()
	w, h := 80, 24
	screen.width, screen.height = w, h
	ensureBuffers(w, h)
	t0 := time.Now()
	for i := 0; i < 5; i++ {
		renderInfiniteSDF(w, h)
	}
	fmt.Printf("SDF %dx%d: %v per frame\n", w, h, time.Since(t0)/5)
}

func TestSDFSceneMovement(t *testing.T) {
	sdfWorld.active = true
	sdfWorld.seed = 2026
	sdfWorld.level = 0
	resetSDFLevel()
	if !sdfCanStand(sdfWorld.x, sdfWorld.z) {
		t.Fatal("spawn is not standable")
	}
	if sdfWorld.sector.walkDist(sdfWorld.x, sdfWorld.z) > -sdfBodyRadius {
		t.Fatal("spawn outside walkable area")
	}
	if len(sdfWorld.sector.lights) == 0 {
		t.Fatal("sector has no lights")
	}
	// Cast a forward ray; should hit geometry at a reasonable distance.
	dx, dz := math.Sin(sdfWorld.yaw), math.Cos(sdfWorld.yaw)
	dist, mat, ok := sdfMarch(sdfWorld.x, sdfEyeHeight, sdfWorld.z, dx, 0, dz)
	if !ok || dist > sdfMaxDist || mat == 0 {
		t.Fatalf("forward ray failed: dist=%.2f mat=%d ok=%v", dist, mat, ok)
	}
}
