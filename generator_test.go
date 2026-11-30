package main

import "testing"

func TestDefaultGeneratorAppliesToEveryFloor(t *testing.T) {
	snap := snapshotWorldTest()
	defer restoreWorldTest(snap)
	oldGenerator := activeGenerator
	defer func() { activeGenerator = oldGenerator }()

	activeGenerator = genLevel0
	initWorld(31, 3, 1234)
	for f := 1; f <= floorCount; f++ {
		m := createFloor(f, 31, floorSeed(f))
		if m.generator != genLevel0 {
			t.Fatalf("floor %d generator = %s, want level0", f, generatorName(m.generator))
		}
	}
	if gameMap.generator != genLevel0 {
		t.Fatalf("active floor generator = %s, want level0", generatorName(gameMap.generator))
	}
}

func TestGeneratorSwitchRegeneratesVisitedFloors(t *testing.T) {
	snap := snapshotWorldTest()
	defer restoreWorldTest(snap)
	oldGenerator := activeGenerator
	defer func() { activeGenerator = oldGenerator }()

	activeGenerator = genLevel0
	initWorld(31, 2, 4242)
	activeGenerator = genMaze
	regenerateFiniteFloors()
	for f, m := range worldFloors {
		if m.generator != genMaze {
			t.Fatalf("floor %d generator = %s, want maze", f, generatorName(m.generator))
		}
	}
	activeGenerator = genLevel0
	regenerateFiniteFloors()
	for f, m := range worldFloors {
		if m.generator != genLevel0 {
			t.Fatalf("floor %d generator = %s, want level0", f, generatorName(m.generator))
		}
	}
}

func TestFloorSavePreservesGenerator(t *testing.T) {
	m := createFloorWithGenerator(1, 31, 4242, genLevel0)
	got := decodeFloor(encodeFloor(m))
	if got.generator != genLevel0 {
		t.Fatalf("saved generator = %s, want level0", generatorName(got.generator))
	}
}
