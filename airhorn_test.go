package main

import (
	"encoding/binary"
	"math"
	"testing"
	"time"
)

func TestAirhornPad(t *testing.T) {
	s := simulation()
	defer s.stop()
	now := time.Date(2026, 12, 25, 2, 0, 0, 0, time.UTC)
	s.advance(now)
	if s.handle(action{Op: "strike", Note: "AIRHORN"}, now) != 202 || s.strength[airhornPad] != 96 {
		t.Fatal("airhorn strike not accepted")
	}
	var m mixer
	m.add(&s.bank, hit{airhornPad, 127})
	buf := make([]byte, 48000*2*4)
	if !m.mix(buf) {
		t.Fatal("missing sample")
	}
	var energy float64
	for i := 0; i < len(buf); i += 4 {
		if binary.LittleEndian.Uint16(buf[i:]) != 0 {
			t.Fatal("airhorn leaked to sub")
		}
		n := float64(int16(binary.LittleEndian.Uint16(buf[i+2:])))
		energy += n * n
		if math.Abs(n) > 4500 {
			t.Fatal("airhorn peak", n)
		}
	}
	// The original two-second sample measured 684 RMS at full velocity.
	if rms := math.Sqrt(energy / float64(len(buf)/4)); rms < 1300 || rms > 1500 {
		t.Fatalf("airhorn level: %.1f RMS", rms)
	}
	for _, ms := range []int{90, 350, 1000} {
		s.draw(now.Add(time.Duration(ms) * time.Millisecond))
		lit := 0
		for _, p := range s.pixels {
			if p.Red > 0 {
				lit++
			}
		}
		if lit == 0 || lit >= ledCount/2 {
			t.Fatalf("%d ms: %d LEDs lit", ms, lit)
		}
		peak := int16(0)
		for i := ms * 48 * 4; i < (ms+20)*48*4; i += 4 {
			peak = max(peak, int16(binary.LittleEndian.Uint16(buf[i+2:])))
		}
		if peak < 800 {
			t.Fatalf("weak or missing blast at %d ms", ms)
		}
	}
	s.draw(now.Add(2 * time.Second))
	for _, p := range s.pixels {
		if p.Red != 0 {
			t.Fatal("lights didn't clear")
		}
	}
}
