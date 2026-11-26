package main

import "testing"

func TestInfiniteWorldChunkAccess(t *testing.T) {
	var m Map
	m.regenInfinite(12345)
	if !m.infinite {
		t.Fatal("infinite mode was not enabled")
	}
	if m.Cell(1, 1) != ' ' {
		t.Fatalf("spawn cell is %q", m.Cell(1, 1))
	}
	if m.Cell(-1, -1) == 0 {
		t.Fatal("negative coordinates returned an empty cell byte")
	}
	m.SetCell(-1, -1, '@')
	if got := m.Cell(-1, -1); got != '@' {
		t.Fatalf("negative-coordinate write failed: %q", got)
	}
	m.SetCell(4097, 4099, '@')
	if got := m.Cell(4097, 4099); got != '@' {
		t.Fatalf("distant chunk write failed: %q", got)
	}
	if m.Cell(63, 32) != ' ' || m.Cell(64, 32) != ' ' {
		t.Fatal("chunk border openings are not connected")
	}
	m.SetExplored(-5, -5, 1)
	if m.ExploredAt(-5, -5) != 1 {
		t.Fatal("explored state was not kept for negative coordinates")
	}
}

func TestRegenProgressCallback(t *testing.T) {
	var m Map
	last := GenProgress{}
	m.regenSeedWithProgress(31, 4242, func(p GenProgress) { last = p })
	if last.Percent != 100 || last.Phase == "" {
		t.Fatalf("progress callback did not finish: %+v", last)
	}
}
