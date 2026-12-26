package main

import (
	"math"
	"path/filepath"

	led "github.com/aggronerd/rpio-apa102"
)

func loadGongs(dir string, bank *samples) error {
	var pads [len(noteNames) - firstGong][]int16
	for i, name := range []string{"gong-temple.wav", "gong-tam-tam.wav", "gong-rising.wav"} {
		pcm, err := readStereoPad(filepath.Join(dir, name), 0, 18)
		if err != nil {
			return err
		}
		pads[i] = pcm
	}
	copy(bank[firstGong:], pads[:])
	return nil
}

// Temple spreads from the middle, Tam-tam blooms inwards from both ends,
// and Rising sweeps up the spiral with the upward bend in pitch.
func gongWave(frame []led.LED, gong int, age float64, velocity int) {
	color := [3][3]float64{{255, 148, 37}, {69, 164, 255}, {224, 95, 255}}[gong]
	width := [3]float64{1.45, 1.05, .68}[gong]
	for i := range frame {
		x := (float64(i) + .5) / float64(len(frame))
		d := math.Abs(2*x - 1)
		if gong == 1 {
			d = 1 - d
		} else if gong == 2 {
			d = x
		}
		t := age - width*d
		if t < -.18 {
			continue
		}
		front := max(0, 1-math.Abs(t)/.18)
		trail := max(0, 1-math.Abs(t-1.25)/1.25)
		v := float64(velocity) / 127 * min(1, front+.55*trail+.22*(1-age/6))
		p := &frame[i]
		p.Red = byte(float64(p.Red)*(1-v) + color[0]*v)
		p.Green = byte(float64(p.Green)*(1-v) + color[1]*v)
		p.Blue = byte(float64(p.Blue)*(1-v) + color[2]*v)
		p.Brightness = 12
	}
}
