package main

import "time"

type Settings struct {
	FOV          float64
	showMinimap  bool
	frameTime    time.Duration
	drawInterval time.Duration
}

func (s *Settings) init() {
	s.FOV = 1.0
	s.showMinimap = false
	s.frameTime = defaultFrameTime()
	s.drawInterval = defaultDrawInterval()
}
