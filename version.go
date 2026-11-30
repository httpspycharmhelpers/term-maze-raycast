package main

import "fmt"

const buildVersion = "1.0.0+20261128-level-stairs-door5-mod3"

func cmdVersion(_ []string) (string, int) {
	return fmt.Sprintf("term-maze-raycast %s", buildVersion), 0
}
