package main

import (
	"math"
	"sort"

	led "github.com/aggronerd/rpio-apa102"
)

// Trace the recent path, not just the current direction: a turnaround leaves
// the amber tail on the correct side. Chaos adds delayed, mirrored flights.
func flightFrame(frame []led.LED, ms int, notes [][3]int, low, high int, colors palette, end int, chaos bool) {
	clear(frame)
	if ms < notes[0][0] || ms >= end {
		return
	}
	last := notes[len(notes)-1][0]
	span := float64(len(frame) - 1)
	fade := min(1, float64(end-ms)/float64(end-last))
	swarm := 1
	if chaos {
		swarm += min(4, 5*ms/max(1, last))
	}
	for bee := 0; bee < swarm; bee++ {
		for age := 0; age < 300; age += 15 {
			t := ms - age - bee*173
			if t < notes[0][0] {
				break
			}
			k := sort.Search(len(notes), func(i int) bool { return notes[i][0] > t }) - 1
			n := notes[k]
			pitch := float64(n[1])
			if k+1 < len(notes) {
				next := notes[k+1]
				glide := min(110, next[0]-n[0])
				u := max(0, 1-float64(next[0]-t)/float64(glide))
				pitch += u * float64(next[1]-n[1])
			}
			x := (pitch - float64(low)) / float64(high-low)
			if bee%2 == 1 {
				x = 1 - x
			}
			if bee > 1 {
				x = math.Abs(x-.5) * 2
				if bee == 3 {
					x = 1 - x
				}
				if bee == 4 {
					x = math.Abs(x-.5) * 2
				}
			}
			center := x * span
			tail := float64(age) / 300
			energy := (.55 + .45*float64(n[2])/127) * (1 - tail) * fade
			if bee > 0 {
				energy *= .6
			}
			for i := max(0, int(center)-5); i < min(len(frame), int(center)+6); i++ {
				a := energy * max(0, 1-math.Abs(float64(i)-center)/5)
				blend := func(c int) byte { return byte(a * (colors[0][c]*(1-tail) + colors[1][c]*tail)) }
				p := &frame[i]
				p.Red = max(p.Red, blend(0))
				p.Green = max(p.Green, blend(1))
				p.Blue = max(p.Blue, blend(2))
				p.Brightness = 12
			}
		}
	}
	// The final staccato descent opens into a slowly fading pool of gold.
	if ms >= last {
		for i := range frame {
			a := fade * min(1, float64(ms-last)/700) * .52
			p := &frame[i]
			p.Red = max(p.Red, byte(255*a))
			p.Green = max(p.Green, byte(135*a))
			p.Brightness = 12
		}
	}
}
