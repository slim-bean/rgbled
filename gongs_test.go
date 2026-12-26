package main

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestGongPads(t *testing.T) {
	s := simulation()
	defer s.stop()
	now := time.Date(2026, 12, 26, 14, 5, 0, 0, time.UTC)
	s.advance(now)
	var m mixer
	var bank samples
	for i, name := range []string{"GONG", "TAMTAM", "RISING"} {
		pad := band(name)
		if pad != firstGong+i || s.handle(action{Op: "strike", Note: name}, now) != 202 || s.strength[pad] != 96 {
			t.Fatal(name)
		}
		bank[pad] = []int16{100, -2500, -100, 2500}
		m.add(&bank, hit{pad, 127})
		clear(s.pixels)
		gongWave(s.pixels, i, 0, 127)
		p := s.pixels[0]
		if i == 0 && s.pixels[len(s.pixels)/2].Red < 200 || i == 1 && p.Blue < 200 || i == 2 && (p.Red < 180 || s.pixels[len(s.pixels)-1].Blue != 0) {
			t.Fatal("wrong gong front", name)
		}
	}
	buf := make([]byte, 12)
	m.mix(buf)
	for i, want := range []int16{226, -6000, -226, 6000, 0, 0} {
		if got := int16(binary.LittleEndian.Uint16(buf[2*i:])); got != want {
			t.Fatalf("sample %d: got %d want %d", i, got, want)
		}
	}
}
