# term-maze-raycast

A Go raycast-style ASCII maze game, combining:

- [raycast-game](https://github.com/httpspycharmhelpers/raycast-game) — DDA raycasting for walls, ceiling, floor, pitch, camera height and FOV, with the same key layout
- [term-maze-3d](https://github.com/Yadav106/termi-maze-3d) — random maze and free exploration gameplay

Pure Go implementation: no third-party image library. The only dependencies are `eiannone/keyboard` and `x/sys/unix`. One source tree provides **two builds**:

| Build | Target | Audio | Frame pacing | Generation | Video decode |
| --- | --- | --- | --- | --- | --- |
| default (Linux) | Desktop Linux | `ffplay` first | 60fps | up to 16 cores | ffmpeg, `-hwaccel auto` with software fallback |
| `-tags termux` | Termux (Android) | `termux-media-player` first | 40fps | up to 4 cores | ffmpeg software decode |

Only `ffmpeg` is required, and only for mp4. Images and GIFs use the Go standard library.

## Rendering

- DDA raycasting with edge outlines: vertical `|`, horizontal `_` (`\` `/` when looking up/down), corners `·`
- Distance-based floor ramp (`,` `.` `:` `-`) gives a cheap 2.5D ground plane
- Ceiling is empty by default; a mod can supply a ceiling glyph
- Up (`>`) and down (`<`) stairs are rendered as sloped walls; stepping on one moves between floors, keeping the player state unchanged. Closed doors use a fixed ASCII door texture with a frame and center mark instead of a plain `D`. A few closed doors are generated in straight corridors; `5` interacts with a door ahead; `door open all` opens every door
- Auto-scales to terminal size; no mojibake when the terminal is resized

## Maze and progression

- Default world: 10 floors of 200×200 cells, recursive backtracking; all paths are connected, no sealed-off areas
- Each floor has a few random up/down stairs. `stairs [up|down]` places one ahead like `door`; `stairs list` and `stairs clear` are also available
- `new infinite` or `new 1000000` switches to a lazy chunked endless world: 64×64 chunks are generated on demand from the seed, with deterministic openings on all four borders so adjacent chunks connect; negative coordinates work; a colorless ASCII progress bar is shown during large finite generation
- Braiding removes extra walls to create loops
- About 3% of wall cells are egg walls. Face one and press `5` (or `E`): each wall has a 3% chance to drop one relic shard, and can only be searched once. Ten shards exist; the world core appears at the center of floor 10 and taking it wins the game
- The explored area is remembered with fog-of-war and saved in RAMAP
- Player spawns in the top-left corner; the start tile always has two open neighbors

## Performance

- Egg walls use a pool of 1024 seed-derived 8×8 patterns instead of one pattern per wall: 1501² maps use well under 1MB instead of about 25MB
- Maps over 600² are carved in parallel CPU strips; smaller maps stay serial
- Per-frame rendering is serial (parallel rendering was slower: ~1.14ms vs ~0.28ms single-core); ffmpeg frame extraction and maze generation are parallel
- Incremental redraw: only changed rows are written; a still frame writes zero bytes
- Terminal size is sampled every 100ms to avoid keyboard-popup jitter
- `q` or Ctrl-C restores terminal echo and line mode

## Controls

| Key | Action |
| --- | --- |
| 2 / 8 | Forward / backward |
| 4 / 6 | Strafe left / right |
| 1 / 3 | Turn left / right |
| 5 / 0 | Interact: fullscreen wall img/video, toggle door, search relic wall, otherwise raise camera; lower camera |
| 7 / 9 | Look up / down |
| + / - | Widen / narrow FOV |
| % | Toggle minimap (top-left quarter) |
| E | Take the world core / talk to an NPC / search the wall in front |
| Space | Jump (gravity, no double jump) |
| / | Open the command panel |
| Esc / p | Exit fullscreen wall media first, otherwise open the pause menu |
| q | Quit confirmation |

The start menu is a full-screen colorless ASCII UI that fills the remaining screen with blanks. It offers Start, New World (default 200×200), Load Save, Settings, Mods, Saves, Help and Quit. Terminal key help lives in the `help` command and Help menu, not in the startup status line.

## Command panel `/`

`/` opens a bottom panel (about one third of the screen). Enter runs the command; `↑`/`↓` browse history; `PgUp`/`PgDn` or `Ctrl+U`/`Ctrl+D` scroll output; `Esc` closes. Pipes and sh-like operators work: `|`, `&&`, `||`, `;`, quotes and backslash escapes. Built-ins and commands explicitly declared by enabled Go source mods run; other external commands are rejected.

| Command | Description |
| --- | --- |
| new <size\|infinite> [floors] | Generate a new world (default 200×200, 10 floors); 1000000 or `infinite` enables the endless world |
| help | Show all commands |
| clear | Clear command history |
| where | Position, floor/total floors and size, shards, facing, pitch, height, FOV |
| home | Return to spawn |
| tp x y | Teleport (walls and out-of-bounds are rejected) |
| seed | Show map seed |
| fov [value\|wide\|normal\|+\|-] | FOV 0.5~5, default 1 |
| height [value\|high\|low\|ground\|+\|-] | Camera height -5~5, default 0 |
| reset | Reset pitch and height |
| spin [on\|off] | Auto-rotate camera |
| flip | Invert pitch |
| party | Cycle wall ASCII style |
| floorinfo | Current floor info |
| space / space close | 200×200 flat mode / return to maze |
| door [x y\|open\|close [all]\|list] | Place/open/close/list doors (fixed patterned texture) |
| stairs [up\|down\|list\|clear] | Place a stair ahead, or list/clear stairs |
| level [n\|new n size\|save n name\|load name n] | List/travel to floors, generate a floor, or save/load a single floor without changing player data |
| bookmark [name] / goto [name] | Mark / teleport to a bookmark |
| elevator [floor\|home\|list] | Change floor with fixed per-floor seeds (`level` is the main multi-floor command) |
| edit / edit off | Enter/leave edit mode |
| grab [x y] / place [x y] | Grab / place a tile |
| img load <file> [x y] | Paste image as color ASCII (`.png/.jpg/.gif` or text art) |
| img list / img remove <id\|all> | List / remove wall images |
| video play <file> [x y] | Play mp4 (ffmpeg), gif, image or text frames on a wall |
| video stop [id] / video list / video remove <id\|all> | Control wall videos |
| save [name] | Save as `~/name.rmap` (RAMAP) |
| load [name] | Load `~/name.rmap` |
| rename <old> <new> | Rename a save |
| file <path> | Identify game save / ELF / unknown |
| mod ... / mode ... | Install and manage zip mods; `mode` is an alias (see below) |
| version | Show build marker and active feature set |
| music load <file> / info / clear | Store a music payload in RAMAP |

Face a wall carrying an `img`, `video` or live mod projection and press `5` for a fullscreen view; `Esc` returns to the maze. An interactive mod projection accepts keyboard input while fullscreen. In fullscreen, maze movement is paused.

Edit mode keys: `2/8/4/6` or arrows move the cursor, `0` empty, `1` wall, `Space` toggle, `D` door, `G` grab, `P` place, `Q` quit.

## Saves (RAMAP)

`RAMAP v0x04` stores one finite floor: header, seed, size, floor, player state, doors, grid, claimed egg walls, explored fog, shards, FOV, wall style, minimap state, egg indices, ASCII media and a music payload. `RAMAP v0x05` stores a multi-floor world; only explored floors are written, and each floor keeps its own size, grid, doors, stairs and core flag. `level save <floor> [name]` / `level load <name> [floor]` handle a single-floor v0x04 file while preserving player data. Older v1/v2 files still load; header validation rejects invalid saves.

The Saves menu lists `~/ *.rmap` files and supports copy to `.bak`, rename and delete. Infinite worlds cannot be saved as RAMAP yet; switch to a finite world first.

## Floor management

- Startup: `$BIN <size> [floors]`, `$BIN -f <floors>` / `$BIN --floors=<floors>`, or `$BIN <size> --floors=<floors>`. Even sizes are normalized to the next odd size.
- In game: `/new <size|infinite> [floors]` regenerates the whole world; `/level` lists floors; `/level <n>` travels; `/level new <floor> <size>` adds or replaces a floor with its own dimensions; `/level save <floor> [name]` writes a single-floor RAMAP v0x04 file; `/level load <name> [floor]` reads one back while keeping player state.
- `/stairs list` proves which stairs exist; `/stairs up`, `/stairs down` and `/stairs clear` are also available. Generated stairs use `S`/`s` cells, appear as `>`/`<` on the minimap, and stepping on one switches floors.

## Mods

Mods are `.zip` archives installed with `mod install <file.zip>` and extracted under `~/mods/<id>/`. A valid mod must contain both `manifest` and `res/init.r`; missing either is rejected. Both files are read in that order, and the mod must declare `game: term-maze-raycast` and `api: 1` to be considered compatible. `mode` is an alias of `mod`. A `manifest` declares `type=texture|asset|map` (default `texture`) plus `name` / `version` / `author` / `depends`; missing fields show as `-`. `res/init.r` may also declare `command`, `exec`, `terminal`, `build` and `auto_build`. `mod check <id>` reports compatibility, resource paths, build command and mod-declared commands.

- **Texture/material pack** (`type=texture`): `res/init.r` keys `wall`, `floor`, `ceiling`, `egg`, `music` provide ASCII material overrides and an optional music payload, similar to a texture pack or shader pack.
- **Asset / UI patch set** (`type=asset`): `style=classic|bracket|hash` selects a built-in UI/game style from Settings. More assets can be layered through the same resource keys.
- **Map / modpack** (`type=map`): `world=world.rmap` (or `save=...`) is a RAMAP save loaded by `mod use <id>`. `res/npcs.txt` lines `Name|X|Y|Dialogue` define NPCs shown on the minimap as `N` and activated with `E`. `mod exit` restores the original world exactly; disabling or exiting a pack never modifies the base game.
- **Go/WASM story mod** (`wasm=story.wasm` in `res/init.r`): a Go program built with `GOOS=wasip1 GOARCH=wasm -buildmode=c-shared` can export `register()` and import `term_maze.npc` / `term_maze.log`. Host functions take a WASM memory pointer and length; NPC data is JSON. The module runs in a sandbox, so it cannot crash the game process or access the host filesystem. `examples/mods/go_story_mod.zip` is a working sample, with source under `examples/wasm_mod_src/`.
- **Go source mod / declared command / live wall projection**: the zip can carry a full Go module under `src/`. `build` is a shell command run from the mod directory; `auto_build=1` runs it on install and enable. `command=x11` and `exec=src/x11ascii` expose one or more commands only while the mod is enabled. `terminal=1` hands the terminal to a child program and restores the game when it exits; `project=wall` instead captures the child's ANSI output into a live wall image at `project_x` / `project_y`, and `project_input=1` makes it accept keyboard input in fullscreen. `project_cols` / `project_rows` or `-w` / `-h` in `project_args` set its size. The official `examples/mods/x11ascii.zip` contains the `x11ascii` source, exposes `/x11`, and projects an X11 desktop or window onto wall `(5,5)`. Use `/x11 play <file> [x y]` like `/video play` to (re)start the projection, `/x11 list`, `/x11 stop [id]` and `/x11 remove <id|all>` to control it. `<file>` can be a source name (`x11`, `test`), a quoted x11ascii argument string, or a file under `~/` containing arguments. The `x11` command disappears as soon as the mod is disabled or removed, and its projection stops without changing the original world.

For Go/story mods, put `build=<shell command>` in `res/init.r` together with the compatibility fields; `mod check <id>` validates the contract before building. Paths are relative to the mod directory and validated against traversal outside it. Resources are applied after the manifest. A build command runs automatically on install/enable only when `auto_build=1`; otherwise run `mod build <id> --yes` yourself. Declared mod commands never overwrite built-ins and disappear when the mod is disabled or removed. The Mods menu toggles enabled mods and shows their manifest details. Ready-to-test sample zips are in `examples/mods/`: `texture_pack.zip`, `asset_ui_pack.zip`, `map_modpack.zip`, `go_story_mod.zip` and `x11ascii.zip`. `examples/command_help.txt` shows the in-game `help` output, and `examples/demo_door.txt` shows the door texture.

## Build and run

The game build requires Go 1.22+; building the bundled `x11ascii` source mod requires Go 1.27+. `ffmpeg` is only needed for mp4. On Linux: `apt install golang ffmpeg` (or `dnf` / `pacman`). On Termux: `pkg install golang ffmpeg`.

```sh
# Rebuilds ./term-maze-raycast plus all dist/ artifacts (platform-name-version)
./build.sh

# Individual builds, if needed
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o dist/linux-arm64-term-maze-raycast-1.0.0 .
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o dist/linux-amd64-term-maze-raycast-1.0.0 .
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build -tags termux -o dist/termux-arm64-term-maze-raycast-1.0.0 .

BIN=./term-maze-raycast   # or a dist/ artifact
$BIN                  # default 10 floors of 200x200
$BIN 500 --floors=3   # 3 floors of 501x501
$BIN 41 6             # 6 floors of 41x41 (positional size, then floors)
$BIN 600              # 10 floors of 601x601 (odd sizes are normalized)
$BIN 2000             # larger
$BIN 1000000          # lazy chunked infinite world
$BIN -s world         # load ~/world.rmap at startup
$BIN --save=~/a.rmap  # --save / --save= / -s= / -s<path>
```

Minimap legend: border, `#` wall, `%` egg wall, `I` image/video wall, `D` door, `>`/`<` stairs, `@` world core, `N` NPC, `P` player, space unexplored or empty.
