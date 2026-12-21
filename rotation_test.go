package main

import (
	"reflect"
	"testing"
)

func TestRotation(t *testing.T) {
	r := newRotation()
	classicTypes := make(map[reflect.Type]bool)
	for _, p := range r.classics.items {
		classicTypes[reflect.TypeOf(p)] = true
	}
	seen := make(map[reflect.Type]bool)
	spirals := 0
	for i := 0; i < 3*len(r.classics.items)*len(r.spiral.items); i++ {
		kind := reflect.TypeOf(r.next())
		if classicTypes[kind] != (i%3 == 2) {
			t.Fatalf("unexpected pattern %v at %d", kind, i)
		}
		if classicTypes[kind] {
			if seen[kind] {
				t.Fatalf("repeated %v before completing classic pass", kind)
			}
			seen[kind] = true
			if len(seen) == len(classicTypes) {
				seen = make(map[reflect.Type]bool)
			}
		} else {
			spirals++
			if r.spiral.index != spirals%len(r.spiral.items) {
				t.Fatal("skipped a spiral scene")
			}
		}
	}
}
