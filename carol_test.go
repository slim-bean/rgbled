package main

import (
	"testing"
	"time"
)

func TestCarol(t *testing.T) {
	s := simulation()
	defer s.stop()
	now := time.Date(2026, 12, 26, 11, 15, 0, 0, time.UTC)
	a := action{Op: "play", Kind: "carol"}
	if s.handle(a, now) != 202 {
		t.Fatal("rejected manual carol")
	}
	s.advance(now)
	if s.Playing == nil || s.Playing.Kind != "carol" || s.Playing.Strike != now.UnixMilli()+200 {
		t.Fatal(s.Playing)
	}
	last := -1
	for _, n := range carolNotes {
		if n[0] < last || n[2] <= 0 {
			t.Fatal(n)
		}
		last = n[0]
		carolFrame(s.pixels, time.Duration(last)*time.Millisecond)
		lit := false
		for _, p := range s.pixels {
			if p.Red+p.Green+p.Blue != 0 {
				lit = true
			}
			if p.Brightness > 12 {
				t.Fatal(p)
			}
		}
		if !lit {
			t.Fatal("missing light cue", n)
		}
	}
	carolFrame(s.pixels, carolDuration())
	for _, p := range s.pixels {
		if p.Red != 0 || p.Green != 0 || p.Blue != 0 {
			t.Fatal("ending did not fade")
		}
	}
	s.stop()
	if s.handle(a, now.Add(14*time.Minute)) != 409 {
		t.Fatal("must not collide with scheduled chime")
	}
}
