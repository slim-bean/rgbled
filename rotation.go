package main

import "rgbled/pkg/pattern"

// The original chases, Collide and Breath remain in pkg/pattern, but aren't
// in the daily rotation. New Year's countdown runs separately in main.
type rotation struct {
	items []pattern.Pattern
	order []int
	last  int
}

func newRotation() *rotation {
	return &rotation{items: pattern.SpiralScenes(), last: -1}
}

func (r *rotation) next() pattern.Pattern {
	if len(r.order) == 0 {
		r.order = random.Perm(len(r.items))
		// Don't repeat the previous finale at the start of a new shuffle.
		if len(r.order) > 1 && r.order[0] == r.last {
			i := 1 + random.Intn(len(r.order)-1)
			r.order[0], r.order[i] = r.order[i], r.order[0]
		}
	}
	r.last, r.order = r.order[0], r.order[1:]
	return r.items[r.last]
}
