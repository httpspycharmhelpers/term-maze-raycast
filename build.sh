#!/bin/sh
set -eu
cd "$(dirname "$0")"

go build -o term-maze-raycast .
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o dist/linux-arm64-term-maze-raycast-1.0.0 .
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o dist/linux-amd64-term-maze-raycast-1.0.0 .
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build -tags termux -o dist/termux-arm64-term-maze-raycast-1.0.0 .
