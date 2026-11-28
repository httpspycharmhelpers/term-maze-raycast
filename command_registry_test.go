package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLevelAndStairsCommandsAreReachable(t *testing.T) {
	for _, name := range []string{"level", "stairs", "door", "mod", "mode", "music", "version"} {
		if _, ok := builtins[name]; !ok {
			t.Fatalf("builtin %q is not registered", name)
		}
	}
	if res := runCmd([]string{"level"}, nil); res.code != 0 || !strings.Contains(res.text, "Floors") {
		t.Fatalf("level command failed: %q code=%d", res.text, res.code)
	}
	if res := runCmd([]string{"stairs", "list"}, nil); res.code != 0 {
		t.Fatalf("stairs command failed: %q code=%d", res.text, res.code)
	}
	help, code := cmdHelp(nil)
	if code != 0 {
		t.Fatalf("help failed with code %d", code)
	}
	for _, want := range []string{"level [n|new n size", "stairs [up|down|list|clear]", "key 5 interacts with door/egg/media", "mod list", "mode                  Alias of mod", "music load <file>", "version           Show build marker"} {
		if !strings.Contains(help, want) {
			t.Fatalf("help is missing %q:\n%s", want, help)
		}
	}
	if os.Getenv("WRITE_HELP") == "1" {
		if err := os.MkdirAll("examples", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join("examples", "command_help.txt"), []byte(help), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
