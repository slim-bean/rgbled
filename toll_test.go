package main

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestTollPad(t *testing.T) {
	s := simulation()
	defer s.stop()
	now := time.Date(2026, 12, 25, 15, 0, 0, 0, time.UTC)
	s.advance(now)
	v := 127
	if s.handle(action{Op: "strike", Note: "TOLL", Velocity: &v}, now) != 202 {
		t.Fatal("toll not accepted")
	}
	s.draw(now)
	for i, led := range s.pixels {
		if led.Red != 220 || led.Green != 124 || led.Blue != 32 || led.Brightness != 12 {
			t.Fatalf("pixel %d: %+v", i, led)
		}
	}
	if s.Playing != nil {
		t.Fatal("should be a pad strike, not the full performance")
	}
}

func TestTollMix(t *testing.T) {
	var bank samples
	bank[tollPad] = []int16{200, -5500, -200, 5500}
	for _, tc := range []struct{ velocity, voices, sub, main int }{{127, 1, 200, -5500}, {64, 1, 100, -2771}, {127, 3, 226, -6000}} {
		var m mixer
		for i := 0; i < tc.voices; i++ {
			m.add(&bank, hit{tollPad, tc.velocity})
		}
		block := make([]byte, 12)
		m.mix(block)
		for i, want := range []int{tc.sub, tc.main, -tc.sub, -tc.main, 0, 0} {
			if got := int(int16(binary.LittleEndian.Uint16(block[i*2:]))); got != want {
				t.Fatalf("%+v sample %d: got %d, want %d", tc, i, got, want)
			}
		}
	}
}
