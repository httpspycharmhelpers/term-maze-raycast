//go:build wasip1

package main

import (
	"encoding/json"
	"unsafe"
)

type npc struct {
	Name     string `json:"name"`
	X        int    `json:"x"`
	Y        int    `json:"y"`
	Dialogue string `json:"dialogue"`
}

//go:wasmimport term_maze npc
func registerNPC(ptr uint32, size uint32)

//go:wasmimport term_maze log
func hostLog(ptr uint32, size uint32)

//go:wasmexport register
func register() {
	n := npc{Name: "Wasm Guide", X: 5, Y: 5, Dialogue: "Hello from a compiled Go WASM mod"}
	data, _ := json.Marshal(n)
	registerNPC(uint32(uintptr(unsafe.Pointer(&data[0]))), uint32(len(data)))
	msg := []byte("Go WASM mod registered")
	hostLog(uint32(uintptr(unsafe.Pointer(&msg[0]))), uint32(len(msg)))
}

func main() {}
