package main

import "fmt"

const buildVersion = "1.2.1+20270101-key5-x11-sdf-light"

func cmdVersion(_ []string) (string, int) {
	return fmt.Sprintf("term-maze-raycast %s", buildVersion), 0
}
