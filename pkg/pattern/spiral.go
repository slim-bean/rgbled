package pattern

import (
	"math"
	"time"

	led "github.com/aggronerd/rpio-apa102"
)

// Coordinates follow the wire: x is a fraction of the spiral, t is seconds.
// Use elapsed time rather than frame counts so SPI speed doesn't change motion.
type scene struct {
	name    string
	seconds float64
	paint   func(x, t float64) light
}

func (s scene) Name() string                                  { return s.name }
func (s scene) Duration() time.Duration                       { return time.Duration(s.seconds * float64(time.Second)) }
func (s scene) Frame(pixels []led.LED, elapsed time.Duration) { s.render(pixels, elapsed.Seconds()) }

// Scene also supports externally paced rendering for the interactive show.
type Scene interface {
	Pattern
	Name() string
	Duration() time.Duration
	Frame([]led.LED, time.Duration)
}

func SpiralScenes() []Pattern {
	return []Pattern{
		scene{"Northern Lights", 15, aurora},
		scene{"First Snow", 12, snow},
		scene{"Peppermint", 10, peppermint},
		scene{"Hearth", 14, hearth},
		scene{"Starburst", 12, starburst},
		scene{"Fireflies", 13, fireflies},
		scene{"Solstice", 12, solstice},
		scene{"Stained Glass", 12, glass},
	}
}

func (s scene) Display(c led.LEDController, pixels []led.LED) {
	tick := time.NewTicker(time.Second / 30)
	defer tick.Stop()
	start := time.Now()
	for {
		if ChimeDue != nil && ChimeDue() {
			return
		}
		t := time.Since(start).Seconds()
		if t >= s.seconds {
			return
		}
		s.render(pixels, t)
		c.Write(pixels)
		<-tick.C
	}
}

// Keep the global brightness fixed and shape fades in RGB. Even an overlapping
// pair of highlights can't drive a pixel beyond the chime's brightness setting.
func (s scene) render(pixels []led.LED, t float64) {
	fade := smooth(math.Min(t, s.seconds-t) / 0.55)
	for i := range pixels {
		x := (float64(i) + 0.5) / float64(len(pixels))
		v := s.paint(x, t).scale(fade)
		pixels[i] = led.LED{Red: channel(v.r), Green: channel(v.g), Blue: channel(v.b), Brightness: 12}
	}
}

type light struct{ r, g, b float64 }

func (a light) scale(k float64) light        { return light{a.r * k, a.g * k, a.b * k} }
func (a light) add(b light) light            { return light{a.r + b.r, a.g + b.g, a.b + b.b} }
func (a light) mix(b light, k float64) light { return a.scale(1 - k).add(b.scale(k)) }
func clamp(v float64) float64                { return math.Max(0, math.Min(1, v)) }
func channel(v float64) byte                 { return byte(255*clamp(v) + 0.5) }
func smooth(v float64) float64               { v = clamp(v); return v * v * (3 - 2*v) }
func frac(v float64) float64                 { return v - math.Floor(v) }
func wave(turns float64) float64             { return 0.5 + 0.5*math.Sin(2*math.Pi*turns) }
func glow(distance, width float64) float64   { return smooth(1 - math.Abs(distance)/width) }

var (
	gold = light{1, 0.46, 0.045}
	ice  = light{0.55, 0.86, 1}
	mint = light{0.02, 1, 0.42}
	plum = light{0.52, 0.025, 1}
)

// Two curtains drift in opposite directions; the narrow folds bend with them.
func aurora(x, t float64) light {
	fold := x + 0.065*math.Sin(9*x-0.9*t)
	a, b := wave(2.2*fold-0.11*t), wave(3*x+0.08*t)
	return light{0.01, 0.02, 0.17}.add(mint.scale(a * a * 0.86)).add(plum.scale(b * b * b * 0.76)).add(ice.scale(a * glow(wave(6*fold), 0.26) * 0.4))
}

// Different fall speeds and soft tails suggest depth behind the outer bulbs.
func snow(x, t float64) light {
	v := light{0.012, 0.055, 0.24}
	for i := 0; i < 9; i++ {
		j := float64(i)
		speed := 0.09 + 0.15*frac(j*0.38)
		d := x - (1.1 - 1.2*frac(j*0.618+t*speed))
		if d > -0.026 && d < 0.062 {
			v = v.add(ice.scale(glow(d, 0.014) + 0.32*glow(d-0.018, 0.043)))
		}
	}
	return v
}

func peppermint(x, t float64) light {
	stripe := math.Abs(frac(4*x-0.32*t+0.12*math.Sin(1.6*t)) - 0.5)
	c := light{1, 0.005, 0.012}.mix(light{1, 0.82, 0.57}, smooth((stripe-0.21)/0.055))
	return c.scale(0.78).mix(light{0, 0.58, 0.08}, glow(stripe-0.37, 0.052))
}

func hearth(x, t float64) light {
	heat := 0.49*wave(3*x-0.43*t) + 0.32*wave(7*x-0.87*t) + 0.19*wave(15*x-1.27*t)
	v := light{0.26, 0.004, 0}.mix(light{1, 0.19, 0.002}, heat).add(gold.scale(0.68 * smooth((heat-0.58)/0.4)))
	for i := 0; i < 4; i++ {
		age := frac(float64(i)*0.31 + t*(0.34+float64(i)*0.035))
		v = v.add(light{1, 0.75, 0.19}.scale((1 - age) * glow(x-age, 0.018)))
	}
	return v
}

// A fuse climbs to a different height each time, then splits into sparks.
func starburst(x, t float64) light {
	n := int(t/3) % 4
	center := [4]float64{0.53, 0.78, 0.36, 0.66}[n]
	color := [4]light{gold, mint, plum, light{1, 0.055, 0.16}}[n]
	age := t - 3*math.Floor(t/3) - 1
	v := light{0.012, 0, 0.055}
	if age < 0 {
		d := center*(1-age*age) - x
		return v.add(gold.scale(glow(d-0.05, 0.095))).add(ice.scale(glow(d, 0.018)))
	}
	d := math.Abs(x - center)
	v = v.add(light{1, 0.88, 0.54}.scale(glow(d, 0.1) * smooth(1-age/0.38)))
	for i := 1; i <= 5; i++ {
		r := float64(i) * 0.13 * age / (0.65 + age)
		v = v.add(color.scale(glow(d-r, 0.028) * smooth(1-age/2)))
	}
	return v
}

func fireflies(x, t float64) light {
	v := light{0.01, 0.085, 0.023}
	// One firefly per cell. Only adjacent cells can cast a halo here.
	cell := int(x * 14)
	for i := cell - 1; i <= cell+1; i++ {
		if i < 0 || i >= 14 {
			continue
		}
		j := float64(i)
		p := (j + 0.15 + 0.7*wave(t*0.19+j*0.618)) / 14
		pulse := wave(j*0.47 + t*(0.24+0.13*frac(j*0.71)))
		v = v.add(light{1, 0.72, 0.065}.scale(pulse * pulse * (glow(x-p, 0.019) + 0.32*glow(x-p, 0.058))))
	}
	return v
}

// Opposing comets leave colored trails and a widening ring at each crossing.
func solstice(x, t float64) light {
	// Sample earlier positions so tails bunch up naturally at each turn.
	var v light
	for i := 0; i < 6; i++ {
		j := float64(i)
		p := 0.5 + 0.48*math.Cos(math.Pi*(t-0.063*j)/3)
		width := 0.034 + 0.005*j
		k := 1 / (1 + j)
		v = v.add(ice.scale(k * glow(x-p, width))).add(gold.scale(k * glow(x-(1-p), width)))
	}
	age := 3 * frac((t+1.5)/3)
	return v.add(plum.scale(glow(math.Abs(x-0.5)-age*0.54, 0.09) * smooth(1-age)))
}

func glass(x, t float64) light {
	palette := [6]light{{0.95, 0.01, 0.07}, gold, mint, {0, 0.35, 1}, plum, {0.9, 0.015, 0.37}}
	p := 6 * frac(x-t/12+0.036*math.Sin(12*x+t))
	i := int(p) % len(palette)
	v := palette[i].mix(palette[(i+1)%len(palette)], smooth(frac(p)))
	return v.scale(0.32 + 0.5*wave(4*x+t*0.22)).add(ice.scale(0.62 * glow(frac(3*x+t*0.39)-0.5, 0.061)))
}
