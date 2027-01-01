#!/data/data/com.termux/files/usr/bin/env bash
# One-command playable demo + ASCII material generator.
#   ./demo.sh           build, export demo frames, then launch the game
#   ./demo.sh frames    only export demo_frames/*.txt / *.ans
#   ./demo.sh x11       run the x11ascii renderer with the test source (mono ASCII)
#   ./demo.sh install   install the bundled x11ascii mod into ~/mods
set -e
cd "$(dirname "$0")"
MODE="${1:-all}"

export_frames() {
  mkdir -p demo_frames
  echo "[demo] exporting ASCII frames..."
  ./term-maze-raycast --frame=banner --cols=80 --rows=22 --plain > demo_frames/banner.txt
  ./term-maze-raycast --model=corridor --cols=80 --rows=24 --plain > demo_frames/model_corridor.txt
  ./term-maze-raycast --model=door --cols=80 --rows=24 --plain > demo_frames/model_door.txt
  ./term-maze-raycast --frame --theme=mono --cols=76 --rows=20 --seed=2026 --angle=0.78 \
    > demo_frames/scene_mono.txt
  ./term-maze-raycast --frame --theme=classic --cols=76 --rows=20 --seed=2026 --angle=0.78 \
    > demo_frames/scene_classic.ans
  ./term-maze-raycast --frame --theme=christmas --cols=76 --rows=20 --seed=2026 --angle=0.78 \
    > demo_frames/scene_christmas.ans
  ./term-maze-raycast --frame --theme=newyear --cols=76 --rows=20 --seed=2026 --angle=0.78 \
    > demo_frames/scene_newyear.ans
  ./term-maze-raycast --frame --theme=amber --cols=76 --rows=20 --seed=2026 --angle=0.78 \
    > demo_frames/scene_amber.ans
  ./term-maze-raycast --frame --engine=sdf --theme=mono --cols=76 --rows=20 --seed=2026 --angle=0.4 \
    > demo_frames/scene_sdf_mono.txt
  ./term-maze-raycast --frame --engine=sdf --visual=1 --theme=christmas --cols=76 --rows=20 --seed=2026 --angle=0.4 \
    > demo_frames/scene_sdf_christmas.ans
  echo "[demo] frames written to demo_frames/"
}

install_x11_mod() {
  if [ ! -f "$HOME/mods/x11ascii/res/init.r" ]; then
    echo "[demo] installing official x11ascii mod to ~/mods/x11ascii"
    mkdir -p "$HOME/mods"
    rm -rf "$HOME/mods/x11ascii"
    cp -r examples/mods/x11ascii "$HOME/mods/x11ascii"
    (cd "$HOME/mods/x11ascii/src" && go build -o x11ascii .)
  else
    echo "[demo] x11ascii mod already installed"
  fi
}

echo "[demo] building term-maze-raycast..."
go build -o term-maze-raycast .

case "$MODE" in
  frames)
    export_frames
    ;;
  install)
    install_x11_mod
    ;;
  x11)
    (cd ../x11ascii && go build -o x11ascii . && ./x11ascii -source test -w 80 -h 24 -charset ascii)
    ;;
  all)
    install_x11_mod
    export_frames
    if [ -t 0 ]; then
      echo "[demo] launching game... (/theme christmas, /model corridor, /x11 -c 0)"
      exec ./term-maze-raycast
    else
      echo "[demo] non-interactive stdin; frames ready in demo_frames/"
      echo "[demo] run './term-maze-raycast' in a real terminal to play."
    fi
    ;;
  *)
    echo "usage: ./demo.sh [all|frames|install|x11]" >&2
    exit 2
    ;;
esac
