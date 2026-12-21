package main

import (
	"testing"
	"time"
)

func TestClock(t *testing.T) {
	for h := 0; h < 24; h++ {
		target := time.Date(2026, 12, 25, h, 0, 0, 0, time.UTC)
		next := bellNext(target.Add(-20 * time.Second))
		want := h % 12
		if want == 0 {
			want = 12
		}
		if !next.Equal(target) || bellCount(next) != want {
			t.Fatal(h, next, bellCount(next))
		}
		p := bellPlan(target.Add(-20*time.Second), want)
		if len(p) != 16+want || p[15].Note != "E4" || !p[16].At.Equal(target) {
			t.Fatal(h, p)
		}
		for i, c := range p[16:] {
			if c.Strike != i+1 || c.At.Sub(target) != time.Duration(i)*4500*time.Millisecond {
				t.Fatal(h, c)
			}
		}
	}
}
