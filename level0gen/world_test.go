package level0gen

import "testing"

func testConfig(seed int64) GenConfig {
	cfg := DefaultGenConfig(seed)
	cfg.Width = 48
	cfg.Height = 48
	cfg.Fill = 0.52
	return cfg
}

func TestGenerateWorldDeterministic(t *testing.T) {
	a := GenerateWorld(testConfig(1234))
	b := GenerateWorld(testConfig(1234))
	if len(a.Grid) != len(b.Grid) {
		t.Fatalf("grid sizes differ: %d != %d", len(a.Grid), len(b.Grid))
	}
	for i := range a.Grid {
		if a.Grid[i] != b.Grid[i] {
			t.Fatalf("grid differs at %d", i)
		}
	}
	c := GenerateWorld(testConfig(5678))
	same := true
	for i := range a.Grid {
		if a.Grid[i] != c.Grid[i] {
			same = false
			break
		}
	}
	if same {
		t.Fatal("different seeds produced the same map")
	}
}

func TestGenerateWorldHasUsableSpace(t *testing.T) {
	w := GenerateWorld(testConfig(42))
	frac := w.floorFraction()
	if frac < 0.35 || frac > 0.9 {
		t.Fatalf("floor fraction %.3f is outside the expected range", frac)
	}
	cx, cy := w.FindSpawn()
	if w.At(cx, cy) != CellFloor {
		t.Fatalf("spawn %d,%d is not on floor", cx, cy)
	}
}

func TestDefaultWorldIsWalkableAtSpawn(t *testing.T) {
	w := GenerateWorld(DefaultGenConfig(2026))
	cx, cy := w.FindSpawn()
	if w.At(cx, cy) != CellFloor {
		t.Fatalf("default spawn %d,%d is not on floor", cx, cy)
	}
}
