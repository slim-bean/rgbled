package pattern

import (
	led "github.com/aggronerd/rpio-apa102"
	"testing"
)

func TestSpiralScenes(t *testing.T) {
	names := make(map[string]bool)
	for _, p := range SpiralScenes() {
		s := p.(scene)
		if names[s.name] || s.name == "" {
			t.Fatalf("missing or repeated scene name %q", s.name)
		}
		names[s.name] = true
		t.Run(s.name, func(t *testing.T) {
			pixels := make([]led.LED, 180)
			var previous [180]led.LED
			changes, peak := 0, 0
			for step := 0; step <= int(s.seconds*10); step++ {
				s.render(pixels, float64(step)/10)
				sum := 0
				changed := false
				for i, v := range pixels {
					if v.Brightness > 12 {
						t.Fatalf("brightness exceeded: %v", v)
					}
					sum += int(v.Red) + int(v.Green) + int(v.Blue)
					if v != previous[i] {
						changed = true
					}
					previous[i] = v
				}
				if changed {
					changes++
				}
				if sum > peak {
					peak = sum
				}
				if (step == 0 || step == int(s.seconds*10)) && sum != 0 {
					t.Fatal("expected black at transition")
				}
			}
			if changes < int(s.seconds*8) || peak == 0 {
				t.Fatal("expected an animated scene")
			}
			t.Logf("peak RGB sum %d", peak)
		})
	}
}

func TestSceneYieldsBeforeSPI(t *testing.T) {
	old := ChimeDue
	defer func() { ChimeDue = old }()
	calls := 0
	ChimeDue = func() bool { calls++; return true }
	for _, s := range SpiralScenes() {
		s.Display(led.LEDController{}, nil)
	}
	if calls != len(SpiralScenes()) {
		t.Fatal("missing chime checks")
	}
}

func BenchmarkSpiral(b *testing.B) {
	pixels := make([]led.LED, 180)
	for _, p := range SpiralScenes() {
		s := p.(scene)
		b.Run(s.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				s.render(pixels, float64(i%300)/30)
			}
		})
	}
}
