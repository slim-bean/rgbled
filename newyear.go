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

const (
	yearLead = 63 * time.Second
	yearTail = 11*bellGap + 14*time.Second
)

// Local civil time, including after a restart on either side of midnight.
func yearBoundary(now time.Time) time.Time {
	if now.Month() == time.December && now.Day() == 31 && now.Hour() == 23 {
		return time.Date(now.Year()+1, 1, 1, 0, 0, 0, 0, now.Location())
	}
	if now.Month() == time.January && now.Day() == 1 && now.Hour() == 0 {
		return time.Date(now.Year(), 1, 1, 0, 0, 0, 0, now.Location())
	}
	return time.Time{}
}
func lightsOn(now time.Time) bool {
	return now.Hour() >= 6 || (now.Month() == time.January && now.Day() == 1 && now.Hour() == 0)
}
func scheduledTime(t time.Time) bool {
	m := t.Hour()*60 + t.Minute()
	return m >= 420 && m <= 1320 || m == 1380 && t.Month() == time.December && t.Day() == 31 || m == 0 && t.Month() == time.January && t.Day() == 1
}

// Emit the existing SSE signal on the minute even if audio is stopped or
// unavailable. A short grace window tolerates scheduler jitter, not backlogs.
func (s *show) yearSignal(now time.Time) {
	midnight := yearBoundary(now)
	if midnight.IsZero() || now.Second() >= 5 {
		return
	}
	mark := now.Truncate(time.Minute)
	left := int(midnight.Sub(mark) / time.Minute)
	if left < 0 || left > 5 || !mark.After(s.lastSignal) {
		return
	}
	s.lastSignal = mark
	s.publish("signal", map[string]any{"local_time": mark.Format(time.RFC3339), "at_ms": mark.UnixMilli(), "source": "newyear", "minutes_to_midnight": left, "midnight_ms": midnight.UnixMilli()})
	log.Printf("New Year signal: %d minutes to midnight", left)
	s.news = time.Time{}
}

// One continuous sample clock across zero. Seek on a late launch/restart so
// a missed countdown is never replayed. Fall back to just the calibrated
// strike section of 12.wav on installations without the special recording.
func (b TreeBells) playNewYear(ctx context.Context, strike time.Time) error {
	f, err := os.Open(filepath.Join(b.WavDir, "newyear.wav"))
	lead := yearLead
	if os.IsNotExist(err) {
		f, err = os.Open(filepath.Join(b.WavDir, "12.wav"))
		lead = bellLead
		if err == nil {
			log.Print("newyear.wav absent: midnight tolls only")
		}
	}
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() != 44+(lead+yearTail).Milliseconds()*192 {
		return fmt.Errorf("unexpected New Year recording length: %d", info.Size())
	}
	if lead == bellLead {
		timer := time.NewTimer(time.Until(strike.Add(-b.Delay)))
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	dev := b.Device
	if dev == "" {
		dev = "default"
	}
	cmd := exec.CommandContext(ctx, "aplay", "-q", "-D", dev, "-t", "raw", "-f", "S16_LE", "-r", "48000", "-c", "2")
	cmd.Stdin = f
	cmd.Stderr = os.Stderr
	offset := time.Now().Add(b.Delay).Sub(strike) + lead
	if offset >= lead+yearTail {
		return nil
	}
	if _, err = f.Seek(44+max(int64(0), offset.Milliseconds())*192, 0); err != nil {
		return err
	}
	return cmd.Run()
}
