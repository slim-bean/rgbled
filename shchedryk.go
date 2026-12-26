package main

import (
	"math"
	"sort"
	"time"

	led "github.com/aggronerd/rpio-apa102"
)

// Amber below, blue above. Each voice sends a new front up its own quarter
// of the spiral even when the altos take the tune over from the sopranos.
func shchedrykFrame(frame []led.LED, elapsed time.Duration, notes [][3]int) {
	ms := int(elapsed.Milliseconds())
	end := notes[len(notes)-1][0]
	clear(frame)
	if ms >= end+8000 {
		return
	}
	var pulse, glow, age [4]float64
	top := sort.Search(len(notes), func(i int) bool { return notes[i][0] > ms })
	for j := top - 1; j >= 0; j-- {
		n := notes[j]
		part := n[1]
		dt := float64(ms-n[0]) / 1000
		life := .55 - .08*float64(part)
		if n[0] == end {
			life = 2.4
		} else if dt > 3 {
			break
		}
		v := .01 * float64(n[2])
		if pulse[part] == 0 {
			pulse[part], age[part] = v, dt
		}
		glow[part] += v * math.Exp(-dt/life)
	}
	colors := [4][3]float64{{255, 110, 12}, {255, 219, 80}, {40, 130, 255}, {155, 222, 255}}
	fade := min(1, float64(end+8000-ms)/2000)
	for i := range frame {
		x := 4 * (float64(i) + .5) / float64(len(frame))
		part := int(x)
		front := max(0, 1-2.5*math.Abs(x-float64(part)-age[part]*4))
		energy := min(1, .56*glow[part]+pulse[part]*front) * fade
		c := colors[part]
		frame[i] = led.LED{Red: byte(c[0] * energy), Green: byte(c[1] * energy), Blue: byte(c[2] * energy), Brightness: 12}
	}
}
