package main

import (
	"testing"
	"time"
)

func TestCarol(t *testing.T) {
	for kind, first := range map[string]int64{"carol": 200, "cathedral": 250, "shchedryk": 250} {
		t.Run(kind, func(t *testing.T) { checkChoir(t, kind, first) })
	}
}

func checkChoir(t *testing.T, kind string, first int64) {
	c := choirs[kind]
	if kind == "shchedryk" {
		if len(c.notes) != 491 || c.duration != 77170*time.Millisecond {
			t.Fatal("unexpected historical score")
		}
		for _, n := range c.notes {
			if n[1] < 0 || n[1] > 3 {
				t.Fatal("invalid voice", n)
			}
		}
	} else if len(c.notes) != 497 || (kind == "cathedral" && c.duration != 104*time.Second) {
		t.Fatal("unexpected score")
	}
	s := simulation()
	defer s.stop()
	now := time.Date(2026, 12, 26, 11, 15, 0, 0, time.UTC)
	a := action{Op: "play", Kind: kind}
	if s.handle(a, now) != 202 {
		t.Fatal("rejected manual carol")
	}
	s.advance(now)
	if s.Playing == nil || s.Playing.Kind != kind || s.Playing.Strike != now.UnixMilli()+first {
		t.Fatal(s.Playing)
	}
	last := -1
	for _, n := range c.notes {
		if n[0] < last || n[2] <= 0 {
			t.Fatal(n)
		}
		last = n[0]
		c.frame(s.pixels, time.Duration(last)*time.Millisecond, c.notes)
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
	c.frame(s.pixels, c.duration, c.notes)
	for _, p := range s.pixels {
		if p.Red != 0 || p.Green != 0 || p.Blue != 0 {
			t.Fatal("ending did not fade")
		}
	}
	s.stop()
	a.Delay = 60000
	next, _ := upcoming(now)
	if s.handle(a, time.UnixMilli(next.Start).UTC().Add(-c.duration-time.Minute)) != 409 {
		t.Fatal("must not collide with scheduled chime")
	}
}
