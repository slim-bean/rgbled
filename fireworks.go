package main

import (
	"math"
	"time"

	led "github.com/aggronerd/rpio-apa102"
)

// All motion is a function of seconds from local midnight. A dropped SPI
// frame cannot move the countdown or throw a later explosion out of phase.
func yearFrame(frame []led.LED, t float64) {
	clear(frame)
	if t < -300 || t >= yearTail.Seconds() {
		return
	}
	if t >= 0 {
		fireworks(frame, t)
		return
	}
	left := int(math.Ceil(-t))
	minute := (left + 59) / 60
	tick := t + float64(left)
	beat := math.Exp(-4 * tick)
	for i := range frame {
		x := (float64(i) + .5) / float64(len(frame))
		var r, g, b float64
		switch {
		case left > 60:
			// Five, four, three, then two ice comets on a violet spiral. A gold
			// wave sweeps up the tree with each of the display's minute cues.
			phase := x*float64(minute) - t*(.48+.002*(300+t))
			trail := math.Exp(-6 * (math.Ceil(phase) - phase))
			wave := max(0, 1-5*math.Abs(x-(t+60*float64(minute))*.4))
			r, g, b = 23+66*trail+210*wave, 7+176*trail+146*wave, 55+196*trail+35*wave
		case left > 10:
			// Three LEDs per second. A white spark runs ahead of the rising gold.
			front := (60 + t) / 60
			spark := max(0, 1-22*math.Abs(x-front))
			if x < front {
				r, g, b = 121+82*beat, 53+60*beat, 7
			} else {
				r, g, b = 10, 11, 53+54*beat
			}
			r += 220 * spark
			g += 210 * spark
			b += 212 * spark
		default:
			// Count off ten sections, top to bottom. The final breath is dark.
			if x < float64(left)/10 {
				r, g, b = 154+100*beat, 48+130*beat, 12+75*beat
			} else {
				r, g, b = 11, 1, 28
			}
			if left == 1 {
				r, g, b = 255*beat, 200*beat, 95*beat
			}
			if t > -.25 {
				r, g, b = 0, 0, 0
			}
		}
		frame[i] = sparkColor(r, g, b)
	}
}

func sparkColor(r, g, b float64) led.LED {
	return led.LED{Red: byte(min(255., r)), Green: byte(min(255., g)), Blue: byte(min(255., b)), Brightness: 12}
}

func fireworks(frame []led.LED, t float64) {
	gap := float64(bellGap) / float64(time.Second)
	toll := min(11, int(t/gap))
	age := t - float64(toll)*gap
	palette := [...][3]float64{{255, 169, 31}, {85, 211, 255}, {255, 52, 107}, {129, 86, 255}, {22, 240, 159}, {255, 192, 62}}
	color := palette[toll%len(palette)]
	burst := math.Exp(-age * 1.65)
	fade := min(1., (yearTail.Seconds()-t)/6)
	// Gold and white on zero, a different burst centre and hue on each toll.
	center := .22 + .11*float64((toll*3)%6)
	radius := .68 * (1 - math.Exp(-age*1.8))
	for i := range frame {
		x := (float64(i) + .5) / float64(len(frame))
		ring := max(0, 1-13*math.Abs(math.Abs(x-center)-radius))
		fleck := float64((i*113+i*i*13+toll*29)%181) / 181
		phase := t*(.45+fleck) + fleck*17
		glitter := max(0, 1-9*(phase-math.Floor(phase)))
		energy := .12 + .73*burst + .68*ring*math.Exp(-age*.6) + .76*glitter
		white := 65*burst + 100*glitter
		if toll == 0 || toll == 11 {
			white += 72 * burst
		}
		frame[i] = sparkColor((color[0]*energy+white)*fade, (color[1]*energy+white)*fade, (color[2]*energy+white)*fade)
	}
}
