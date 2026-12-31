package main

import (
	"math"
	"time"

	led "github.com/aggronerd/rpio-apa102"
)

// Ordinary days run 07:00 to 22:00. Only the midnight show can resume mid-file.
// The temple recording includes three seconds of sub wake-up and silence.
func chimeDue(now, last time.Time, delay time.Duration) (time.Time, bool) {
	if mid := yearBoundary(now); !mid.IsZero() {
		elapsed := now.Add(delay).Sub(mid)
		if elapsed >= -yearLead && elapsed < yearTail {
			return mid, !mid.Equal(last)
		}
	}
	target := bellNext(now)
	lead := bellLead
	if now.Minute() < 30 {
		target = target.Add(-30 * time.Minute)
		lead = templeLead
	}
	late := now.Sub(target.Add(-lead - delay))
	return target, scheduledTime(target) && !target.Equal(last) && late >= 0 && late < time.Second
}

// The front crosses each half of the spiral in 2.4 s. Behind it, the violet
// afterglow beats with the 0.34 Hz split of the bell's lowest speaker mode.
func templeFrame(frame []led.LED, seconds float64) {
	decay := math.Exp(-seconds/8) * math.Min(1, math.Max(0, (28-seconds)/4))
	breath := 0.65 + 0.35*math.Cos(2*math.Pi*0.34*seconds+0.28)
	for i := range frame {
		radius := math.Abs(float64(2*i+1-len(frame)) / float64(len(frame)))
		age := seconds - 2.4*radius
		front := math.Max(0, 1-math.Abs(age)/0.48)
		front = front * front * (3 - 2*front)
		glow := decay * breath * math.Min(1, math.Max(0, age/0.36))
		// Lavender at the leading edge, deep purple in its wake.
		frame[i] = led.LED{
			Red:        byte(177*front + 136*glow),
			Green:      byte(55*front + 5*glow),
			Blue:       byte(math.Min(255, 255*front+197*glow)),
			Brightness: 12,
		}
	}
}
