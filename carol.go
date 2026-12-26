package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"math"
	"sort"
	"time"

	led "github.com/aggronerd/rpio-apa102"
)

// Generated alongside carol.wav by render_carol.py: millisecond, pitch, level.
//
//go:embed assets/carol.json
var carolTiming []byte
var carolNotes = func() (notes [][3]int) {
	if err := json.Unmarshal(carolTiming, &notes); err != nil {
		panic(err)
	}
	return
}()

func carolDuration() time.Duration {
	return time.Duration(carolNotes[len(carolNotes)-1][0]+8200) * time.Millisecond
}
func (b TreeBells) playCarol(ctx context.Context) error {
	return b.playFile(ctx, "carol.wav", func(start time.Time) []BellCue {
		cues := make([]BellCue, len(carolNotes))
		for i, n := range carolNotes {
			cues[i] = BellCue{At: start.Add(time.Duration(n[0]) * time.Millisecond), Strike: i + 1, Count: len(cues)}
		}
		return cues
	})
}

// Each active register illuminates a different height, from low ruby and
// emerald to gold and frosty silver. Keep the closing chord ringing together.
func carolFrame(frame []led.LED, elapsed time.Duration) {
	ms := int(elapsed.Milliseconds())
	end := carolNotes[len(carolNotes)-1][0]
	var colors [ledCount][3]float64
	top := sort.Search(len(carolNotes), func(i int) bool { return carolNotes[i][0] > ms })
	for j := top - 1; j >= 0; j-- {
		n := carolNotes[j]
		age := float64(ms-n[0]) / 1000
		center := (float64(n[1]) - 43) / 40
		width, life := .19, .32
		color := [3]float64{255, 155, 42}
		switch {
		case n[1] < 48:
			center = .1
			width = .42
			life = .85
			color = [3]float64{255, 10, 32}
		case n[1] < 65:
			life = .54
			color = [3]float64{6, 205, 105}
		case n[1] >= 72:
			color = [3]float64{161, 220, 255}
		}
		if n[0] == end {
			life = 1.8
			width = .43
		}
		if age > 4*life {
			if age > 3.4 && n[0] != end {
				break
			}
			continue
		}
		v := float64(n[2]) / 100 * math.Exp(-age/life)
		for i := range frame {
			d := (float64(i)/float64(len(frame)) - center) / width
			if math.Abs(d) >= 1 {
				continue
			}
			for k, c := range color {
				colors[i][k] += v * c * (1 - d*d)
			}
		}
	}
	for i := range frame {
		c := colors[i]
		frame[i] = led.LED{Red: byte(min(255, c[0])), Green: byte(min(255, c[1])), Blue: byte(min(255, c[2])), Brightness: 12}
	}
}
