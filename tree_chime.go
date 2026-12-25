package main

import (
	led "github.com/aggronerd/rpio-apa102"
	"math"
	"time"
)

func hourFrame(frame []led.LED, cue BellCue, now time.Time) {
	t := now.Sub(cue.At).Seconds()
	section := band(cue.Note)
	f := math.Exp(-t / 0.48)
	if cue.Strike > 0 {
		f = math.Exp(-t / 1.35)
	}
	for i := range frame {
		v := f
		if cue.Strike == 0 && 4*i/len(frame) != section {
			v *= 0.06
		}
		frame[i] = led.LED{Red: byte(220 * v), Green: byte(124 * v), Blue: byte(32 * v), Brightness: 12}
	}
}
