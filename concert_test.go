package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestConcerts(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 25, 12, 10, 0, 0, time.UTC)
	base := simulation()
	defer base.stop()
	a := action{Op: "play", Kind: "mars"}
	if base.handle(a, now) != 503 {
		t.Fatal("missing show offered")
	}
	put := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	data := make([]byte, 44+3*192000)
	copy(data, "RIFF....WAVEfmt \x10\x00\x00\x00\x01\x00\x02\x00")
	copy(data[32:], "\x04\x00\x10\x00data")
	for i, n := range map[int]int{4: len(data) - 8, 24: 48000, 28: 192000, 40: len(data) - 44} {
		binary.LittleEndian.PutUint32(data[i:], uint32(n))
	}
	put("mars.wav", data)
	for _, bad := range []string{`{}`, `{"seconds":3,"notes":[[3000,0,100]]}`, `{"seconds":3,"notes":[[200,4,100]]}`, `{"seconds":3,"notes":[[300,2,100],[100,1,70]]}`, `{"seconds":4,"notes":[[200,0,60]]}`} {
		put("mars.json", []byte(bad))
		if _, err := loadConcert(dir, "mars"); err == nil {
			t.Fatal(bad)
		}
	}
	for id := range concerts {
		put(id+".wav", data)
		cues := `{"seconds":3,"notes":[[250,0,90],[500,3,100]]}`
		if id == "virtuoso" || id == "chaos" {
			for _, bad := range []string{cues, `{"seconds":3,"notes":[[250,60,90],[250,62,100]]}`} {
				put(id+".json", []byte(bad))
				if _, err := loadConcert(dir, id); err == nil {
					t.Fatal("invalid flight accepted")
				}
			}
			cues = `{"seconds":3,"notes":[[250,42,90],[500,74,100],[750,48,100]]}`
		}
		put(id+".json", []byte(cues))
		c, err := loadConcert(dir, id)
		if err != nil {
			t.Fatal(err)
		}
		if id == "virtuoso" {
			prev := -1
			for _, ms := range []int{250, 445, 500} {
				c.frame(base.pixels, time.Duration(ms)*time.Millisecond, c.notes)
				peak := 0
				for i, p := range base.pixels {
					if p.Green > base.pixels[peak].Green {
						peak = i
					}
				}
				if peak <= prev {
					t.Fatal("comet failed to follow rising pitch")
				}
				prev = peak
			}
		}
		for _, ms := range []int{0, 250, 500, 3000} {
			c.frame(base.pixels, time.Duration(ms)*time.Millisecond, c.notes)
			lit := false
			for _, p := range base.pixels {
				lit = lit || p.Red+p.Blue+p.Green != 0
			}
			if lit != (ms >= 250 && ms < 3000) {
				t.Fatalf("%s at %dms", id, ms)
			}
		}
	}
	s := newShow(newRemote(), base.out, TreeBells{WavDir: dir}, true)
	defer s.stop()
	if s.Concerts["mars"] != 3 || s.handle(a, now) != 202 || s.Pending.Strike != now.UnixMilli()+250 {
		t.Fatal("concert selection")
	}
	s.stop()
	if s.handle(a, now.Add(19*time.Minute+54*time.Second)) != 409 {
		t.Fatal("collision accepted")
	}
	data[22] = 1
	put("mars.wav", data)
	if _, err := loadConcert(dir, "mars"); err == nil {
		t.Fatal("mono accepted")
	}
}
