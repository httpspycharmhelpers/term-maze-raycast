package main

import (
	"fmt"
	"os"
	"strings"
)

var lastProgressWidth int

func drawProgressBar(p GenProgress) {
	if p.Percent < 0 {
		p.Percent = 0
	}
	if p.Percent > 100 {
		p.Percent = 100
	}
	const width = 32
	filled := p.Percent * width / 100
	bar := strings.Repeat("=", filled) + strings.Repeat(" ", width-filled)
	line := fmt.Sprintf("\r[%s] %3d%% %s", bar, p.Percent, p.Phase)
	if n := lastProgressWidth - len(line); n > 0 {
		line += strings.Repeat(" ", n)
	}
	fmt.Fprint(os.Stdout, line)
	lastProgressWidth = len(line)
	if p.Percent >= 100 {
		fmt.Fprint(os.Stdout, "\n")
		lastProgressWidth = 0
	}
}
