package main

import (
	"testing"
	"time"

	led "github.com/aggronerd/rpio-apa102"
)

func TestChimeWindows(t *testing.T) {
	midnight := time.Date(2026, 12, 22, 0, 0, 0, 0, time.FixedZone("EST", -5*3600))
	delay := 60 * time.Millisecond
	for slot := 0; slot < 48; slot++ {
		target := midnight.Add(time.Duration(slot) * 30 * time.Minute)
		lead := 20 * time.Second
		if slot%2 == 1 {
			lead = 3 * time.Second
		}
		launch := target.Add(-lead - delay)
		for _, offset := range []time.Duration{-time.Millisecond, 0, 999 * time.Millisecond, time.Second} {
			now := launch.Add(offset)
			got, due := chimeDue(now, time.Time{}, delay)
			want := slot >= 14 && slot <= 44 && offset >= 0 && offset < time.Second
			if due != want || !got.Equal(target) {
				t.Errorf("at %v: target %v due %v, want %v %v", now, got, due, target, want)
			}
			if _, again := chimeDue(now, target, delay); again {
				t.Fatal("duplicate strike")
			}
		}
	}
}

func TestTempleWave(t *testing.T) {
	frame := make([]led.LED, 180)
	for _, tc := range []struct {
		seconds float64
		peak    int
	}{{0, 89}, {1.2, 45}, {2.4, 0}} {
		templeFrame(frame, tc.seconds)
		if frame[tc.peak].Blue < 245 {
			t.Errorf("wave missing at %v", tc)
		}
	}
	for step := 0; step <= 1400; step++ {
		templeFrame(frame, float64(step)/50)
		for i, v := range frame {
			if v != frame[179-i] || v.Brightness > 12 || v.Green > v.Red || v.Red > v.Blue {
				t.Fatalf("frame %d pixel %d: %+v", step, i, v)
			}
			if step == 1400 && v.Blue != 0 {
				t.Fatal("didn't fade out")
			}
		}
	}
}
