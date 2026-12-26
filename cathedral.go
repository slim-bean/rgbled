package main

import (
	"math"
	"sort"
	"time"

	led "github.com/aggronerd/rpio-apa102"
)

// Four pools of stained-glass light. Sum envelopes before painting the
// spiral, so a dense passage still costs only four bands per pixel.
func cathedralFrame(frame []led.LED, elapsed time.Duration, notes [][3]int) {
	ms := int(elapsed.Milliseconds())
	end := notes[len(notes)-1][0]
	var energy [4]float64
	colors := [4][3]float64{{248, 32, 48}, {36, 164, 255}, {255, 161, 40}, {214, 231, 255}}
	top := sort.Search(len(notes), func(i int) bool { return notes[i][0] > ms })
	for j := top - 1; j >= 0; j-- {
		t, pitch, level := notes[j][0], notes[j][1], notes[j][2]
		age := float64(ms-t) / 1000
		if age > 6 && t != end {
			break
		}
		part := 0
		switch {
		case pitch >= 72:
			part = 3
		case pitch >= 65:
			part = 2
		case pitch >= 48:
			part = 1
		}
		life := [4]float64{1.45, .84, .52, .45}[part]
		if t == end {
			life = 3.8
		}
		energy[part] += float64(level) / 100 * math.Exp(-age/life)
	}
	for k, v := range energy {
		energy[k] = 1 - math.Exp(-1.35*v)
	}
	// Let the final chord open into a single warm column and fade with the WAV.
	tail := max(0, float64(ms-end)/1000)
	gold := min(1, tail/1.4) * math.Exp(-tail/4.8)
	fade := min(1, max(0, (14-tail)/3))
	for i := range frame {
		x := (float64(i) + .5) / float64(len(frame))
		r, g, b := gold*210, gold*145, gold*60
		for k, color := range colors {
			d := (4*x - float64(k) - .5) / (1.12 + .5*gold)
			v := energy[k] * max(0, 1-d*d)
			r += color[0] * v
			g += color[1] * v
			b += color[2] * v
		}
		frame[i] = led.LED{Red: byte(min(255, r*fade)), Green: byte(min(255, g*fade)), Blue: byte(min(255, b*fade)), Brightness: 12}
	}
}
