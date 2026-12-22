package main

import (
	"reflect"
	"testing"

	"rgbled/pkg/pattern"
)

func TestSpiralOnlyRotation(t *testing.T) {
	r := newRotation()
	scenes := pattern.SpiralScenes()
	if len(r.items) != len(scenes) || len(scenes) == 0 {
		t.Fatal("expected only the spiral scenes")
	}
	previous := -1
	for pass := 0; pass < 100; pass++ {
		seen := make(map[int]bool)
		for range scenes {
			p := r.next()
			if reflect.TypeOf(p) != reflect.TypeOf(scenes[r.last]) {
				t.Fatalf("unexpected pattern %T", p)
			}
			if seen[r.last] || previous == r.last {
				t.Fatalf("repeated scene %d in pass %d", r.last, pass)
			}
			seen[r.last] = true
			previous = r.last
		}
	}
}
