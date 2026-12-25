package main

import (
	"math"

	led "github.com/aggronerd/rpio-apa102"
)

// Milliseconds. The LEDs and the sampler share the same three attacks.
var blasts = [...]struct{ start, length int }{{0, 170}, {260, 170}, {520, 850}}

// Synthesize once at startup. The lower horn puts weight around 240 Hz on
// the bookshelf speaker without needing to wake the sub. The upper pair
// has a stronger brass buzz around 1–2 kHz and slightly different tuning.
func airhorn() []int16 {
	const rate = 48000
	const size = 2048
	var brass, body [size]float64
	for i := range brass {
		x := 2 * math.Pi * float64(i) / size
		for j, amp := range [...]float64{1, .76, .68, .55, .32, .21, .13, .08, .055, .025} {
			brass[i] += amp * math.Sin(float64(j+1)*x+.19*float64(j*j))
		}
		body[i] = math.Sin(x) + .26*math.Sin(2*x+.3) + .15*math.Sin(3*x)
	}

	pcm := make([]int16, 2*rate)
	var previous, dc float64
	var noise uint32 = 227
	for _, blast := range blasts {
		var lead, twin, low, hiss float64
		n := blast.length * 48
		for i := 0; i < n; i++ {
			t := float64(i) / rate
			// Quick pressure rise and a downward pitch scoop as the valve closes.
			rise := max(0, 1-t/.028)
			fall := max(0, 1-float64(n-i-1)/min(6000, float64(n)/3))
			noise = 1664525*noise + 1013904223
			hiss += .27 * (float64(int32(noise))/(1<<31) - hiss)
			hz := 491 - 93*rise*rise - 31*t - 74*fall*fall + 10*hiss
			lead += hz * size / rate
			twin += (hz + 9 - 5*t) * size / rate
			low += (hz*.5 - 2) * size / rate
			x := brass[int(lead)%size] + .44*brass[int(twin)%size] + .89*body[int(low)%size]
			x = math.Tanh(.84*x + (.19+.62*rise)*hiss)
			// Remove DC introduced by the asymmetric reed and soft saturation.
			dc = x - previous + .994*dc
			previous = x
			env := min(1, t/.004) * (1 - fall*fall)
			pcm[blast.start*48+i] = int16(2700 * env * dc)
		}
	}
	// Early reflections thicken the horn; a darker slapback trails the last hit.
	// Read backwards so the taps don't feed back or build up on repeated blasts.
	for i := len(pcm) - 1; i >= 0; i-- {
		v := int(pcm[i])
		for _, tap := range [...]struct{ delay, gain int }{{13, 6}, {29, 8}, {53, 11}, {126, 5}, {252, 10}, {378, 22}} {
			j := i - 48*tap.delay
			if j >= 2 {
				v += (int(pcm[j]) + 2*int(pcm[j-1]) + int(pcm[j-2])) / (4 * tap.gain)
			}
		}
		pcm[i] = int16(v)
	}
	return pcm
}

// A moving band of hot pink and orange rather than a whole-tree strobe.
func airhornWave(frame []led.LED, age float64, velocity int) {
	for _, blast := range blasts {
		t := (age*1000 - float64(blast.start)) / float64(blast.length+140)
		if t < 0 || t > 1 {
			continue
		}
		for i := range frame {
			x := (float64(i) + .5) / float64(len(frame))
			d := (1.48*t - .24 - x) / .24
			if math.Abs(d) >= 1 {
				continue
			}
			v := (1 - d*d) * float64(velocity) / 127
			p := &frame[i]
			p.Red = byte(255*v + float64(p.Red)*(1-v))
			p.Green = byte((60-55*d)*v + float64(p.Green)*(1-v))
			p.Blue = byte((95+95*d)*v + float64(p.Blue)*(1-v))
			p.Brightness = 12
		}
	}
}
