package main

import "fmt"

const buildVersion = "1.2.0+20270101-patch-wonders-sdf"

func cmdVersion(_ []string) (string, int) {
	return fmt.Sprintf("term-maze-raycast %s", buildVersion), 0
}
