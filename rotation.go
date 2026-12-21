package main

import "rgbled/pkg/pattern"

// Draw twice from the spiral deck, then once from the classics. Each deck
// runs through every entry before reshuffling. The eight spiral scenes always
// have a classic between the end of one pass and the next.
type rotation struct {
	spiral, classics deck
	turn             int
}

type deck struct {
	items []pattern.Pattern
	index int
}

func newRotation() *rotation {
	return &rotation{
		spiral: deck{items: pattern.SpiralScenes()},
		classics: deck{items: []pattern.Pattern{
			pattern.RedChase{}, pattern.GreenChase{}, pattern.BlueChase{},
			pattern.CyanChase{}, pattern.VioletChase{}, pattern.Collide{}, pattern.Breath{},
		}},
	}
}

func (d *deck) draw() pattern.Pattern {
	if d.index == 0 {
		random.Shuffle(len(d.items), func(i, j int) { d.items[i], d.items[j] = d.items[j], d.items[i] })
	}
	p := d.items[d.index]
	d.index = (d.index + 1) % len(d.items)
	return p
}

func (r *rotation) next() pattern.Pattern {
	r.turn = (r.turn + 1) % 3
	if r.turn == 0 {
		return r.classics.draw()
	}
	return r.spiral.draw()
}
