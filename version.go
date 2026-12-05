package main

import "fmt"

const buildVersion = "1.0.2+20261205-infinite-mode"

func cmdVersion(_ []string) (string, int) {
	return fmt.Sprintf("term-maze-raycast %s", buildVersion), 0
}
