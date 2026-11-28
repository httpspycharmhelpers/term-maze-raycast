package main

import (
	"strings"
	"testing"
)

func TestVersionCommandShowsBuildMarker(t *testing.T) {
	if _, ok := builtins["version"]; !ok {
		t.Fatal("version command is not registered")
	}
	out, code := cmdVersion(nil)
	if code != 0 {
		t.Fatalf("version returned code %d", code)
	}
	for _, want := range []string{"term-maze-raycast", buildVersion, "level/stairs", "door key 5", "texture/asset/map mods"} {
		if !strings.Contains(out, want) {
			t.Fatalf("version output is missing %q:\n%s", want, out)
		}
	}
}
