package main

import "fmt"

const buildVersion = "1.0.0+20261128-level-stairs-door5-mod3"

func cmdVersion(_ []string) (string, int) {
	return fmt.Sprintf("term-maze-raycast %s\nfeatures: %d floors, level/stairs, door key 5, texture/asset/map mods", buildVersion, floorCount), 0
}
