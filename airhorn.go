package main

import (
	"math"

	led "github.com/aggronerd/rpio-apa102"
)

// Milliseconds. The LEDs and the sampler share the same three attacks.
var blasts = [...]struct{ start, length int }{{0, 170}, {260, 170}, {520, 850}}

// Synthesize once at startup. Two slightly detuned reeds bend up as the valve
// opens, then sag with falling pressure. A wavetable keeps this cheap on ARMv6.
func airhorn() []int16 {
	const rate = 48000
	const size = 2048
	var reed [size]float64
	for i := range reed {
		x := 2 * math.Pi * float64(i) / size
		for j, amp := range [...]float64{1, .72, .54, .34, .28, .16, .1, .065, .04} {
			reed[i] += amp * math.Sin(float64(j+1)*x)
		}
		reed[i] = math.Tanh(1.7 * reed[i])
	}
	pcm := make([]int16, 2*rate)
	for _, blast := range blasts {
		phase, second := 0.0, 0.0
		n := blast.length * 48
		for i := 0; i < n; i++ {
			t := float64(i) / rate
			attack := min(1, t/.038)
			release := min(1, float64(n-i-1)/2400)
			hz := 487 - 103*(1-attack)*(1-attack) - 25*t - 50*(1-release)
			phase += hz * size / rate
			second += (hz + 6.7) * size / rate
			sample := reed[int(phase)%size] + .39*reed[int(second)%size]
			pcm[blast.start*48+i] = int16(1150 * sample * min(1, t/.005) * release)
		}
	}
	// Two short reflections. Work backwards so the delay taps don't feed back.
	for i := len(pcm) - 1; i >= 48*112; i-- {
		pcm[i] += pcm[i-48*112] / 6
		if i >= 48*224 {
			pcm[i] += pcm[i-48*224] / 14
		}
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
