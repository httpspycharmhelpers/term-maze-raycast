package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

type wasmNPC struct {
	Name     string `json:"name"`
	X        int    `json:"x"`
	Y        int    `json:"y"`
	Dialogue string `json:"dialogue"`
}

var wasmLogLines []string

func readWasmString(mod api.Module, ptr, size uint32) string {
	if size == 0 || size > 1<<20 {
		return ""
	}
	data, ok := mod.Memory().Read(ptr, size)
	if !ok {
		return ""
	}
	return string(data)
}

func runWasmMod(id, path string) ([]ModNPC, error) {
	code, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	r := wazero.NewRuntime(ctx)
	defer r.Close(ctx)
	wasi_snapshot_preview1.MustInstantiate(ctx, r)

	var npcs []ModNPC
	host := r.NewHostModuleBuilder("term_maze")
	host.NewFunctionBuilder().
		WithFunc(func(ctx context.Context, mod api.Module, ptr, size uint32) {
			line := readWasmString(mod, ptr, size)
			if line != "" {
				wasmLogLines = append(wasmLogLines, id+": "+line)
				if len(wasmLogLines) > 20 {
					wasmLogLines = wasmLogLines[len(wasmLogLines)-20:]
				}
			}
		}).
		Export("log")
	host.NewFunctionBuilder().
		WithFunc(func(ctx context.Context, mod api.Module, ptr, size uint32) {
			var n wasmNPC
			if err := json.Unmarshal([]byte(readWasmString(mod, ptr, size)), &n); err == nil && n.Name != "" {
				npcs = append(npcs, ModNPC{Name: n.Name, X: n.X, Y: n.Y, Dialogue: n.Dialogue})
			}
		}).
		Export("npc")
	if _, err := host.Instantiate(ctx); err != nil {
		return nil, err
	}

	mod, err := r.InstantiateWithConfig(ctx, code, wazero.NewModuleConfig().WithStartFunctions("_initialize"))
	if err != nil {
		return nil, err
	}
	defer mod.Close(ctx)
	register := mod.ExportedFunction("register")
	if register == nil {
		return nil, fmt.Errorf("wasm mod %s has no register export", id)
	}
	if _, err := register.Call(ctx); err != nil {
		return nil, err
	}
	return npcs, nil
}
