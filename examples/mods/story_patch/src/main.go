//go:build wasip1

package main

import (
	"encoding/json"
	"strings"
	"unsafe"
)

// Official example layer-3 WASM patch: registers a story command, a theme,
// a structure and a key-5 interaction rule without changing the game binary.

type callPayload struct {
	Name string   `json:"name"`
	Args []string `json:"args"`
}

var buf [16384]byte

//go:wasmimport term_maze print
func hostPrint(ptr uint32, size uint32)

//go:wasmimport term_maze theme
func hostTheme(ptr uint32, size uint32)

//go:wasmimport term_maze structure
func hostStructure(ptr uint32, size uint32)

//go:wasmimport term_maze interact
func hostInteract(ptr uint32, size uint32)

//go:wasmimport term_maze command
func hostCommand(ptr uint32, size uint32)

//go:wasmimport term_maze log
func hostLog(ptr uint32, size uint32)

//go:wasmexport alloc
func alloc(size uint32) uint32 {
	if size > uint32(len(buf)) {
		return 0
	}
	return uint32(uintptr(unsafe.Pointer(&buf[0])))
}

func emit(fn func(uint32, uint32), s string) {
	data := []byte(s)
	if len(data) > len(buf) {
		return
	}
	copy(buf[:], data)
	fn(uint32(uintptr(unsafe.Pointer(&buf[0]))), uint32(len(data)))
}

func runChronicle(args []string) {
	emit(hostPrint, "=== CHRONICLE OF THE ENDLESS MAZE ===\n")
	if len(args) == 0 {
		emit(hostPrint, "The walls remember every explorer. Press 5 near a rune wall to reveal a fragment.\n")
		emit(hostPrint, "Use: chronicle [1|2|3] to read a chapter.\n")
		return
	}
	switch args[0] {
	case "1":
		emit(hostPrint, "I. The first cartographer drew corridors that changed when nobody watched.\n")
	case "2":
		emit(hostPrint, "II. A traveler installed a single patch and the whole maze became winter.\n")
	case "3":
		emit(hostPrint, "III. Beyond the grid, a volumetric sea of symbols waited to be rendered.\n")
	default:
		emit(hostPrint, "Unknown chapter: "+strings.Join(args, " ")+"\n")
	}
}

//go:wasmexport run_command
func runCommand(ptr uint32, size uint32) {
	if size == 0 || int(size) > len(buf) {
		return
	}
	var p callPayload
	if err := json.Unmarshal(buf[:size], &p); err != nil {
		return
	}
	if p.Name == "chronicle" {
		runChronicle(p.Args)
	}
}

//go:wasmexport register
func register() {
	emit(hostLog, "official story_patch WASM registered")
	emit(hostCommand, `{"name":"chronicle","usage":"[1|2|3] - read an in-world story chapter"}`)
	emit(hostTheme, `{"id":"story_dusk","base":"mono","name":"Story Dusk","desc":"Ink-on-parchment ASCII from the WASM layer","mono":true,"wall":"|_/+","floor":".,:-"}`)
	emit(hostStructure, `{"name":"Chronicle Arch","kind":"gate","weight":2,"min_size":7,"max_size":12,"pattern":["###.###","#.....#","#.###.#","...C...","#.###.#","#.....#","###.###"]}`)
	emit(hostInteract, `{"priority":30,"target":"custom","action":"src/fragment.sh","hint":"Chronicle fragment:"}`)
}

func main() {}
