package main

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestNewYearSchedule(t *testing.T) {
	zone := time.FixedZone("EST", -5*3600)
	mid := time.Date(2027, 1, 1, 0, 0, 0, 0, zone)
	for _, tc := range []struct {
		before, want time.Duration
		kind         string
		count        int
	}{
		{119 * time.Minute, 60 * time.Minute, "hourly", 11},
		{59 * time.Minute, 0, "newyear", 12},
		{6 * time.Minute, 0, "newyear", 12},
		{time.Minute, -7 * time.Hour, "hourly", 7},
	} {
		next, h := upcoming(mid.Add(-tc.before))
		if next.Kind != tc.kind || next.Count != tc.count || next.Strike != mid.Add(-tc.want).UnixMilli() || h.Kind != "hourly" {
			t.Fatal(next, h)
		}
		if next.Kind == "newyear" && (next.Start != mid.Add(-yearLead).UnixMilli() || h.Count != 7) {
			t.Fatal(next, h)
		}
	}
	delay := 60 * time.Millisecond
	for _, d := range []time.Duration{-yearLead - time.Millisecond, -yearLead, -time.Second, 0, time.Second, yearTail - time.Millisecond, yearTail} {
		target, due := chimeDue(mid.Add(d-delay), time.Time{}, delay)
		if due != (d >= -yearLead && d < yearTail) || due && !target.Equal(mid) {
			t.Fatal(d, target, due)
		}
	}
	for _, d := range []time.Duration{-time.Hour, -30 * time.Minute} {
		lead := bellLead
		if d == -30*time.Minute {
			lead = templeLead
		}
		_, due := chimeDue(mid.Add(d-lead), time.Time{}, 0)
		if due != (d == -time.Hour) {
			t.Fatal(d, due)
		}
	}
	for _, d := range []time.Duration{-time.Minute, 0, 59 * time.Minute, time.Hour, 6 * time.Hour, 24 * time.Hour} {
		if lightsOn(mid.Add(d)) != (d < time.Hour || d == 6*time.Hour) {
			t.Fatal(d)
		}
	}
}

func TestNewYearShow(t *testing.T) {
	s := simulation()
	defer s.stop()
	mid := time.Date(2027, 1, 1, 0, 0, 0, 0, time.FixedZone("EST", -5*3600))
	ch := make(chan []byte, 16)
	s.listeners[ch] = false
	var relay []bool
	s.out.star = func(on bool) { relay = append(relay, on) }
	if s.handle(action{Op: "play", Kind: "hourly", Count: 12}, mid.Add(-2*time.Minute)) != 409 {
		t.Fatal("countdown collision")
	}
	for i := 5; i >= 0; i-- {
		mark := mid.Add(-time.Duration(i) * time.Minute)
		for _, d := range []time.Duration{-time.Millisecond, 25 * time.Millisecond, time.Second} {
			now := mark.Add(d)
			s.advance(now)
			s.draw(now)
		}
		select {
		case raw := <-ch:
			var v struct {
				Local   string `json:"local_time"`
				At      int64  `json:"at_ms"`
				Mid     int64  `json:"midnight_ms"`
				Minutes *int   `json:"minutes_to_midnight"`
				Source  string
			}
			text := string(raw)
			body, ok := strings.CutPrefix(text, "event: signal\ndata: ")
			if !ok || json.Unmarshal([]byte(body), &v) != nil || v.Local != mark.Format(time.RFC3339) || v.At != mark.UnixMilli() || v.Mid != mid.UnixMilli() || v.Source != "newyear" || v.Minutes == nil || *v.Minutes != i {
				t.Fatal(text)
			}
		default:
			t.Fatal("missing minute", i)
		}
		if len(ch) != 0 {
			t.Fatal("duplicate")
		}
		if i <= 1 && (s.Playing == nil || s.Playing.Kind != "newyear" || s.Playing.Strike != mid.UnixMilli()) {
			t.Fatal(s.Playing)
		}
	}
	s.announce(mid)
	if s.NewYear != mid.UnixMilli() {
		t.Fatal("reconnect")
	}
	s.stop()
	s.advance(mid.Add(2 * time.Second))
	if s.Playing != nil {
		t.Fatal("restarted after stop")
	}
	s.draw(mid.Add(time.Hour - time.Second))
	s.draw(mid.Add(time.Hour))
	if len(relay) != 2 || !relay[0] || relay[1] {
		t.Fatal(relay)
	}
	for i := 0; i < 12; i++ {
		yearFrame(s.pixels, (time.Duration(i) * bellGap).Seconds())
		for _, p := range s.pixels {
			if p.Brightness != 12 || p.Red < 50 {
				t.Fatal(i, p)
			}
		}
	}
	for _, at := range []float64{-.1, yearTail.Seconds()} {
		yearFrame(s.pixels, at)
		for _, p := range s.pixels {
			if p.Brightness != 0 && p.Red+p.Green+p.Blue != 0 {
				t.Fatal(at, p)
			}
		}
	}
}

func TestNewYearLateBoot(t *testing.T) {
	mid := time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, offset := range []time.Duration{-yearLead, -22 * time.Second, 18 * time.Second} {
		s := simulation()
		s.advance(mid.Add(offset))
		if s.Playing == nil || s.Playing.Kind != "newyear" || s.Playing.Start != mid.Add(-yearLead).UnixMilli() {
			t.Fatal("wrong epoch on restart", offset, s.Playing)
		}
		s.stop()
		ch := make(chan []byte, 8)
		s.listeners[ch] = false
		if offset < 0 {
			s.advance(mid)
			if len(ch) != 1 || s.Playing != nil {
				t.Fatal("midnight signal must survive Stop without replaying audio")
			}
		}
	}
}

func TestNewYearSilent(t *testing.T) {
	dir := os.Getenv("RGBLED_CHECK_NEWYEAR")
	if dir == "" {
		t.Skip("set RGBLED_CHECK_NEWYEAR for ALSA null")
	}
	b := TreeBells{Device: "null", WavDir: dir}
	for _, offset := range []time.Duration{yearLead, 0, -48 * time.Second} {
		if err := b.playNewYear(context.Background(), time.Now().Add(offset)); err != nil {
			t.Fatal(err)
		}
	}
}
