#!/bin/sh
set -eu
cd "$(dirname "$0")"

VERSION=1.0.2

GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -ldflags='-s -w' -o examples/mods/go_story_mod/res/story.wasm ./examples/wasm_mod_src
WRITE_SAMPLE_MODS=1 go test -run TestSampleModZipsManualAndCommandInstall ./...

go build -o term-maze-raycast .
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o dist/linux-arm64-term-maze-raycast-${VERSION} .
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o dist/linux-amd64-term-maze-raycast-${VERSION} .
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build -tags termux -o dist/termux-arm64-term-maze-raycast-${VERSION} .
