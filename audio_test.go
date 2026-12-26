package main

import (
	"context"
	"os"
	"testing"
	"time"
)

// Optional integration test on the Pi. null exercises the real aplay command
// and the mixer lifecycle without competing for the live DAC or touching GPIO.
func TestSilentALSA(t *testing.T) {
	dir := os.Getenv("RGBLED_CHECK_WAV")
	if dir == "" {
		t.Skip("set RGBLED_CHECK_WAV to the rendered directory on an ALSA host")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	clock := TreeBells{Device: "null", WavDir: dir}
	if err := clock.Play(ctx, 3); err != nil {
		t.Fatal(err)
	}
	if err := clock.playTemple(ctx); err != nil {
		t.Fatal(err)
	}
	if err := clock.playCarol(ctx); err != nil {
		t.Fatal(err)
	}
	bank := makeSamples()
	toll, err := loadToll(dir)
	if err != nil {
		t.Fatal(err)
	}
	bank[tollPad] = toll
	if horn, err := loadAirhorn(dir); err == nil {
		bank[airhornPad] = horn
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	hits := make(chan hit, 4)
	done := make(chan error, 1)
	go func() { done <- playKeys(ctx, "null", &bank, hits, false) }()
	for pad := range bank[:tollPad] {
		hits <- hit{pad, 90}
		time.Sleep(80 * time.Millisecond)
	}
	hits <- hit{airhornPad, 96}
	// Include a second press after the four-second stream idle timeout.
	time.Sleep(time.Duration(len(bank[airhornPad]))*time.Second/48000 + 4500*time.Millisecond)
	hits <- hit{tollPad, 110}
	time.Sleep(250 * time.Millisecond)
	select {
	case err := <-done:
		t.Fatalf("unexpected early audio exit: %v", err)
	default:
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("audio cancellation stalled")
	}
}
