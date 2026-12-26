package main

import (
	"encoding/csv"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestShowCues(t *testing.T) {
	f, err := os.Open("cues.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	start := time.Now()
	plan := bellPlan(start, 12)
	if err != nil || len(rows) != len(plan)+1 {
		t.Fatalf("unexpected cue sheet: %v", err)
	}
	for i, cue := range plan {
		row := rows[i+1]
		if row[2] != strconv.FormatInt(cue.At.Sub(start).Milliseconds(), 10) || row[3] != cue.Note {
			t.Fatalf("recording cue %v differs from LED cue %+v", row, cue)
		}
	}
}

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
