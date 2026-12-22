// Playback needs only aplay, a working stereo output, and the supplied WAVs.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// BellCue is sent for each of the 16 melody notes and each low toll.
// Strike is zero in the melody and 1..Count during the time announcement.
type BellCue struct {
	At     time.Time
	Note   string
	Strike int
	Count  int
}

type TreeBells struct {
	WavDir string
	Device string        // e.g. "plughw:CARD=Device,DEV=0" from aplay -L
	Delay  time.Duration // measured process launch to audible output
	Cue    func(BellCue) // optional. Keep this fast, e.g. enqueue for the LED loop
}

const templeLead = 3 * time.Second
const bellLead = 20 * time.Second
const bellGap = 4500 * time.Millisecond

func bellPlan(start time.Time, count int) []BellCue {
	notes := []string{
		"E4", "G#4", "F#4", "B3", "E4", "F#4", "G#4", "E4",
		"G#4", "E4", "F#4", "B3", "B3", "F#4", "G#4", "E4",
	}
	var plan []BellCue
	for i, note := range notes {
		dt := time.Duration(200+960*(i+i/4)) * time.Millisecond
		plan = append(plan, BellCue{start.Add(dt), note, 0, count})
	}
	for i := 0; i < count; i++ {
		dt := bellLead + time.Duration(i)*bellGap
		plan = append(plan, BellCue{start.Add(dt), "E3", i + 1, count})
	}
	return plan
}

// Play blocks until the WAV finishes. Run it outside the LED refresh loop.
func (b TreeBells) Play(ctx context.Context, count int) error {
	if count < 1 || count > 12 {
		return fmt.Errorf("bell count must be 1 through 12")
	}
	return b.playFile(ctx, fmt.Sprintf("%02d.wav", count), func(start time.Time) []BellCue {
		return bellPlan(start, count)
	})
}

func (b TreeBells) playTemple(ctx context.Context) error {
	return b.playFile(ctx, "bonsho.wav", func(start time.Time) []BellCue {
		return []BellCue{{At: start.Add(templeLead), Strike: 1, Count: 1}}
	})
}

func (b TreeBells) playFile(ctx context.Context, name string, plan func(time.Time) []BellCue) error {
	path := filepath.Join(b.WavDir, name)
	dev := b.Device
	if dev == "" {
		dev = "default"
	}
	cmd := exec.CommandContext(ctx, "aplay", "-q", "-D", dev, path)
	cmd.Stderr = os.Stderr
	start := time.Now().Add(b.Delay)
	if err := cmd.Start(); err != nil {
		return err
	}
	if b.Cue == nil {
		return cmd.Wait()
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for _, cue := range plan(start) {
		t := time.NewTimer(time.Until(cue.At))
		select {
		case err := <-done:
			t.Stop()
			return err
		case <-ctx.Done():
			t.Stop()
			<-done
			return ctx.Err()
		case <-t.C:
			b.Cue(cue)
		}
	}
	return <-done
}

// Use local wall time. Adding elapsed time also handles the US DST transitions.
func bellNext(now time.Time) time.Time {
	elapsed := time.Duration(now.Minute())*time.Minute +
		time.Duration(now.Second())*time.Second + time.Duration(now.Nanosecond())
	return now.Add(time.Hour - elapsed).Round(0)
}

func bellCount(t time.Time) int { return (t.Hour()+11)%12 + 1 }

// Run schedules one file per hour, inclusive local hours, e.g. 9 to 21.
// It skips missed starts and never plays a backlog on boot.
func (b TreeBells) Run(ctx context.Context, first, last int) error {
	if first < 0 || last > 23 || first > last || b.Delay < 0 || b.Delay >= time.Minute {
		return fmt.Errorf("use 0 <= first <= last <= 23 and delay from 0 to under 60s")
	}
	var previous time.Time
	for ctx.Err() == nil {
		now := time.Now()
		target := bellNext(now)
		until := target.Add(-bellLead - b.Delay).Sub(now)
		allowed := target.Hour() >= first && target.Hour() <= last
		if allowed && !target.Equal(previous) && until <= 0 && until > -time.Second {
			previous = target
			if err := b.Play(ctx, bellCount(target)); err != nil && ctx.Err() == nil {
				log.Printf("tree bells: %v", err)
			}
			continue
		}
		// Re-evaluate on a clock correction, without busy polling.
		if until <= 0 || until > 30*time.Second {
			until = 30 * time.Second
		}
		t := time.NewTimer(until)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
	}
	return ctx.Err()
}
