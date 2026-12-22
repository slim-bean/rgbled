package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"time"

	led "github.com/aggronerd/rpio-apa102"
	"rgbled/pkg/pattern"
)

// Called only by the existing display goroutine.
func setupChimes(ctx context.Context, controller led.LEDController, pixels []led.LED) {
	dir := os.Getenv("RGBLED_WAV")
	if dir == "" {
		return
	}
	delay, _ := time.ParseDuration(os.Getenv("RGBLED_DELAY"))
	if delay < 0 || delay > time.Second {
		delay = 0
	}
	clock := TreeBells{WavDir: dir, Device: os.Getenv("RGBLED_PCM"), Delay: delay}
	play := func(count int, temple bool) {
		events := make(chan BellCue, 32)
		done := make(chan error, 1)
		clock.Cue = func(c BellCue) { events <- c }
		go func() {
			if temple {
				done <- clock.playTemple(ctx)
			} else {
				done <- clock.Play(ctx, count)
			}
		}()
		tick := time.NewTicker(20 * time.Millisecond)
		defer tick.Stop()
		frame := make([]led.LED, len(pixels))
		var cue BellCue
		for {
			select {
			case err := <-done:
				if err != nil {
					fmt.Fprintln(os.Stderr, "chime:", err)
				}
				return
			case cue = <-events:
			case <-tick.C:
				if cue.At.IsZero() {
					continue
				}
				t := time.Since(cue.At).Seconds()
				if temple {
					templeFrame(frame, t)
					controller.Write(frame)
					continue
				}
				band := map[string]int{"B3": 0, "E4": 1, "F#4": 2, "G#4": 3}[cue.Note]
				f := math.Exp(-t / 0.48)
				if cue.Strike > 0 {
					f = math.Exp(-t / 1.35)
				}
				for i := range frame {
					v := f
					if cue.Strike == 0 && 4*i/len(frame) != band {
						v *= 0.06
					}
					frame[i] = led.LED{Red: byte(220 * v), Green: byte(124 * v), Blue: byte(32 * v), Brightness: 12}
				}
				controller.Write(frame)
			}
		}
	}
	if mode := os.Getenv("RGBLED_TEST"); mode == "1" || mode == "once" {
		play(3, false)
	} else if mode == "temple" {
		play(1, true)
	}
	var last time.Time
	pattern.ChimeDue = func() bool {
		target, due := chimeDue(time.Now(), last, delay)
		if !due {
			return false
		}
		last = target
		if target.Minute() == 30 {
			play(1, true)
		} else {
			play(bellCount(target), false)
		}
		return true
	}
}
