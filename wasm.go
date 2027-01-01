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
var loadedWasmPlugins []*wasmPlugin

type wasmPlugin struct {
	id       string
	ctx      context.Context
	runtime  wazero.Runtime
	module   api.Module
	npcs     []ModNPC
	commands map[string]modWasmCommand
	out      string
}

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

// writeWasmString writes a payload into WASM linear memory. Plugins may export
// alloc(size)->ptr for a safe address; otherwise we grow memory and use the new tail.
func (p *wasmPlugin) writeString(s string) (uint32, uint32) {
	data := []byte(s)
	if allocFn := p.module.ExportedFunction("alloc"); allocFn != nil {
		if res, err := allocFn.Call(p.ctx, uint64(len(data))); err == nil && len(res) > 0 {
			ptr := uint32(res[0])
			if p.module.Memory().Write(ptr, data) {
				return ptr, uint32(len(data))
			}
		}
	}
	mem := p.module.Memory()
	old := mem.Size()
	pages := (uint32(len(data)) + 65535) / 65536
	if _, ok := mem.Grow(pages); !ok {
		return 0, 0
	}
	if !mem.Write(old, data) {
		return 0, 0
	}
	return old, uint32(len(data))
}

func loadWasmMod(id, path string) (*wasmPlugin, error) {
	code, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	r := wazero.NewRuntime(ctx)
	wasi_snapshot_preview1.MustInstantiate(ctx, r)

	p := &wasmPlugin{
		id: id, ctx: ctx, runtime: r,
		commands: map[string]modWasmCommand{},
	}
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
		}).Export("log")
	host.NewFunctionBuilder().
		WithFunc(func(ctx context.Context, mod api.Module, ptr, size uint32) {
			var n wasmNPC
			if err := json.Unmarshal([]byte(readWasmString(mod, ptr, size)), &n); err == nil && n.Name != "" {
				p.npcs = append(p.npcs, ModNPC{Name: n.Name, X: n.X, Y: n.Y, Dialogue: n.Dialogue})
			}
		}).Export("npc")
	host.NewFunctionBuilder().
		WithFunc(func(ctx context.Context, mod api.Module, ptr, size uint32) {
			_ = applyWasmThemeJSON(id, readWasmString(mod, ptr, size))
		}).Export("theme")
	host.NewFunctionBuilder().
		WithFunc(func(ctx context.Context, mod api.Module, ptr, size uint32) {
			var s wasmPatchStructure
			if err := json.Unmarshal([]byte(readWasmString(mod, ptr, size)), &s); err == nil && s.Name != "" {
				if s.Weight <= 0 {
					s.Weight = 1
				}
				modStructures = append(modStructures, modStructureTemplate{
					ID: s.Name, ModID: id, Name: s.Name, Kind: s.Kind,
					Weight: s.Weight, MinSize: s.MinSize, MaxSize: s.MaxSize, Pattern: s.Pattern,
				})
			}
		}).Export("structure")
	host.NewFunctionBuilder().
		WithFunc(func(ctx context.Context, mod api.Module, ptr, size uint32) {
			var s wasmPatchInteract
			if err := json.Unmarshal([]byte(readWasmString(mod, ptr, size)), &s); err == nil {
				applyModInteractRule(&modInteractRule{
					ID: id, Priority: s.Priority, Target: s.Target, When: s.When,
					Fullscreen: s.Fullscreen, ExitKey: s.ExitKey, Hint: s.Hint,
					Action: s.Action, Args: s.Args,
				})
			}
		}).Export("interact")
	host.NewFunctionBuilder().
		WithFunc(func(ctx context.Context, mod api.Module, ptr, size uint32) {
			var s wasmPatchCommand
			if err := json.Unmarshal([]byte(readWasmString(mod, ptr, size)), &s); err == nil && s.Name != "" {
				name := s.Name
				p.commands[name] = modWasmCommand{
					ModID: id, Name: name, Usage: s.Usage,
					Run: func(args []string) (string, int) { return p.callCommand(name, args) },
				}
				if modWasmCommands == nil {
					modWasmCommands = map[string]modWasmCommand{}
				}
				modWasmCommands[name] = p.commands[name]
			}
		}).Export("command")
	host.NewFunctionBuilder().
		WithFunc(func(ctx context.Context, mod api.Module, ptr, size uint32) {
			p.out += readWasmString(mod, ptr, size)
		}).Export("print")
	if _, err := host.Instantiate(ctx); err != nil {
		_ = r.Close(ctx)
		return nil, err
	}

	mod, err := r.InstantiateWithConfig(ctx, code, wazero.NewModuleConfig().WithStartFunctions("_initialize"))
	if err != nil {
		_ = r.Close(ctx)
		return nil, err
	}
	p.module = mod
	register := mod.ExportedFunction("register")
	if register == nil {
		_ = mod.Close(ctx)
		_ = r.Close(ctx)
		return nil, fmt.Errorf("wasm mod %s has no register export", id)
	}
	if _, err := register.Call(ctx); err != nil {
		_ = mod.Close(ctx)
		_ = r.Close(ctx)
		return nil, err
	}
	loadedWasmPlugins = append(loadedWasmPlugins, p)
	return p, nil
}

type wasmCommandCall struct {
	Name string   `json:"name"`
	Args []string `json:"args"`
}

func (p *wasmPlugin) callCommand(name string, args []string) (string, int) {
	fn := p.module.ExportedFunction("run_command")
	if fn == nil {
		return p.id + ": WASM plugin has no run_command export", 1
	}
	payload, _ := json.Marshal(wasmCommandCall{Name: name, Args: args})
	p.out = ""
	ptr, size := p.writeString(string(payload))
	if ptr == 0 && size == 0 {
		return p.id + ": cannot allocate WASM memory", 1
	}
	if _, err := fn.Call(p.ctx, uint64(ptr), uint64(size)); err != nil {
		return p.id + ": " + err.Error(), 1
	}
	return p.out, 0
}

func closeWasmPlugins() {
	for _, p := range loadedWasmPlugins {
		_ = p.module.Close(p.ctx)
		_ = p.runtime.Close(p.ctx)
	}
	loadedWasmPlugins = nil
}

// Backward-compatible wrapper used by older code/tests.
func runWasmMod(id, path string) ([]ModNPC, error) {
	p, err := loadWasmMod(id, path)
	if err != nil {
		return nil, err
	}
	return p.npcs, nil
}
