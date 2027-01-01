#!/bin/bash
# Emits a scripted interactive session for `~/tterm/tterm rec -o demo.tr`.
# Example:
#   ./demo_record.sh | ~/tterm/tterm rec -o demo.tr
#   ~/tterm/tterm video demo.tr -o demo.mp4 -f 10 -x 2
cd "$(dirname "$0")" || exit 1
send() { printf '%s' "$1"; sleep "${2:-0.35}"; }
cmd() { send '/' 0.12; send "$1" 0.12; send $'\r' "${2:-0.7}"; send $'\e' 0.25; }

send 'cd ~/term-maze-raycast && ./term-maze-raycast 41 3' 0.4
send $'\r' 2.0
send $'\r' 0.8           # Start Game

# Walk and look around
send '2222' 0.7
send '3' 0.4
send '22' 0.5

# Themes (mono -> holiday -> single-hue -> back)
cmd 'theme christmas' 0.9
cmd 'theme newyear' 0.9
cmd 'theme amber' 0.7
cmd 'theme mono' 0.7

# Human-readable models & map
cmd 'model corridor' 0.9
cmd 'model door' 0.7
cmd 'map' 0.8
cmd 'seed 2026' 0.8
cmd 'gen wonders' 1.4

# Hybrid engine: DDA -> 3D SDF endless -> view mode -> back
cmd 'engine sdf' 1.1
send $'\e' 0.3            # close pause menu opened by ESC after engine switch
send '2233' 0.8
cmd 'engine view' 0.8
cmd 'engine sdf dense' 1.0
cmd 'engine dda' 0.9
send $'\e' 0.3

# Patch mods: layers, interaction rules, playability scores
cmd 'mod list' 0.9
cmd 'mod patches' 0.8
cmd 'mod rules' 0.9
cmd 'mod commands' 0.9
cmd 'mod check ui_patch' 0.8
cmd 'chronicle 2' 0.8
cmd 'stamp list' 0.8

# x11ascii projection on wall, key 5 fullscreen, ESC exit
cmd 'theme classic' 0.7
cmd 'x11 -c 0' 1.6
send '5' 1.2
send $'\e' 0.5

cmd 'theme christmas' 0.9
cmd 'help engine' 0.8
cmd 'where' 0.7
send 'q' 0.4
send $'\r' 0.6
send $'\x03' 0.4
send $'\x03' 0.4
send $'\x03' 0.4
send 'exit' 0.3
send $'\r' 0.8
sleep 0.6
