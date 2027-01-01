package main

import "fmt"

const buildVersion = "1.3.0+20270101-true3d-sdf"

func cmdVersion(_ []string) (string, int) {
	return fmt.Sprintf("term-maze-raycast %s", buildVersion), 0
}
