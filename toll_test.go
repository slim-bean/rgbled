package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIsolatedToll(t *testing.T) {
	dir := t.TempDir()
	fixture := func(name string, intro int, sub uint16) {
		const rate = 48000
		data := make([]byte, 44+(intro+14)*rate*4)
		le := binary.LittleEndian
		copy(data, "RIFF")
		le.PutUint32(data[4:], uint32(len(data)-8))
		copy(data[8:], "WAVEfmt ")
		le.PutUint32(data[16:], 16)
		le.PutUint16(data[20:], 1)
		le.PutUint16(data[22:], 2)
		le.PutUint32(data[24:], rate)
		le.PutUint32(data[28:], rate*4)
		le.PutUint16(data[32:], 4)
		le.PutUint16(data[34:], 16)
		copy(data[36:], "data")
		le.PutUint32(data[40:], uint32(len(data)-44))
		le.PutUint16(data[44+intro*rate*4:], sub)
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	fixture("01.wav", 20, 316)
	if pcm, err := loadToll(dir); err != nil || pcm[0] != 224 {
		t.Fatalf("show trim not removed: %v", err)
	}
	fixture("01.wav", 20, 50)
	for _, want := range []int16{50, 120} {
		if want == 120 {
			fixture("toll.wav", 0, 120)
		}
		pcm, err := loadToll(dir)
		if err != nil || len(pcm) != 14*48000*2 || pcm[0] != want {
			t.Fatalf("expected toll %d: %v", want, err)
		}
	}
	fixture("toll.wav", 0, 227)
	if _, err := loadToll(dir); err == nil {
		t.Fatal("accepted unsafe toll")
	}
}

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

func TestLiveSubTrim(t *testing.T) {
	s := simulation()
	defer s.stop()
	if s.SubDB != -33 || 224*s.subGain.Load()/unity != 316 {
		t.Fatal("unexpected initial subwoofer level")
	}
	var bank samples
	for i := 0; i < 480*4; i++ {
		bank[tollPad] = append(bank[tollPad], 224, -1900)
	}
	m := mixer{level: &s.subGain}
	m.add(&bank, hit{tollPad, 127})
	buf := make([]byte, 480*4)
	prev := 224
	for _, tc := range []struct{ db, want int }{{-36, 224}, {-30, 446}, {-48, 56}, {-36, 224}} {
		if s.handle(action{Op: "sub", SubDB: &tc.db}, time.Now()) != 202 || s.SubDB != tc.db {
			t.Fatalf("setting %d dB", tc.db)
		}
		m.mix(buf)
		for i := 0; i < len(buf); i += 4 {
			v := int(binary.LittleEndian.Uint16(buf[i:]))
			if v-prev > 1 || prev-v > 1 || int16(binary.LittleEndian.Uint16(buf[i+2:])) != -1900 {
				t.Fatalf("discontinuity or changed main at %d", i)
			}
			prev = v
		}
		if prev != tc.want {
			t.Fatalf("%d dB: got %d, want %d", tc.db, prev, tc.want)
		}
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
