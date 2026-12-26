package main

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type blockSink func([]byte) (int, error)

func (write blockSink) Write(p []byte) (int, error) { return write(p) }

func TestClockedMixer(t *testing.T) {
	var bank samples
	bank[0] = make([]int16, 480*2)
	bank[0][0], bank[0][480] = 100, 80
	bank[1] = []int16{50}
	hits := make(chan hit, 8)
	hits <- hit{0, 127}
	blocks := 0
	sink := blockSink(func(b []byte) (int, error) {
		var want uint16
		switch blocks {
		case 0:
			want = 100
			// Two more hits arrive while the sink owns this block.
			hits <- hit{1, 127}
			hits <- hit{1, 127}
		case 1:
			want = 180
		}
		if got := binary.LittleEndian.Uint16(b[2:]); got != want {
			t.Fatalf("block %d: got %d, want %d", blocks, got, want)
		}
		blocks++
		return len(b), nil
	})
	var m mixer
	if err := m.feed(context.Background(), sink, make([]byte, 480*4), &bank, hits, false); err != nil || blocks != 402 {
		t.Fatalf("expected 2 active and 400 silent blocks, got %d: %v", blocks, err)
	}
}

func TestStopBlockedKeys(t *testing.T) {
	// A player that never reads fills the pipe. Stop must still release it
	// promptly so a scheduled show can take over the DAC.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "aplay"), []byte("#!/bin/sh\nexec /bin/sleep 10\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	hits := make(chan hit, 1)
	hits <- hit{0, 127}
	done := make(chan error, 1)
	go func() { done <- playKeys(ctx, "test", &samples{}, hits, false, nil) }()
	select {
	case err := <-done:
		t.Fatalf("player ended early: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked writer did not stop")
	}
}

// Optional integration test on the Pi. null exercises the real aplay command
// and the mixer lifecycle without competing for the live DAC or touching GPIO.
func TestSilentALSA(t *testing.T) {
	dir := os.Getenv("RGBLED_CHECK_WAV")
	if dir == "" {
		t.Skip("set RGBLED_CHECK_WAV to the rendered directory on an ALSA host")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	clock := TreeBells{Device: "null", WavDir: dir}
	if err := clock.Play(ctx, 3); err != nil {
		t.Fatal(err)
	}
	if err := clock.playTemple(ctx); err != nil {
		t.Fatal(err)
	}
	for _, c := range choirs {
		if err := clock.playChoir(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	if c, err := loadSATB(dir); err == nil {
		if err := clock.playChoir(ctx, c); err != nil {
			t.Fatal(err)
		}
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	bank := makeSamples()
	if err := loadMelody(dir, &bank); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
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
	if err := loadGongs(dir, &bank); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	hits := make(chan hit, 4)
	done := make(chan error, 1)
	go func() { done <- playKeys(ctx, "null", &bank, hits, false, nil) }()
	for pad := range bank[:tollPad] {
		hits <- hit{pad, 90}
		time.Sleep(80 * time.Millisecond)
	}
	hits <- hit{airhornPad, 96}
	// Wait for all remaining tails, then for the four-second stream idle timeout.
	longest := max(len(bank[airhornPad]), len(bank[1]))
	time.Sleep(time.Duration(longest)*time.Second/48000 + 4500*time.Millisecond)
	hits <- hit{tollPad, 110}
	for pad := firstGong; pad < len(bank); pad++ {
		if len(bank[pad]) > 0 {
			hits <- hit{pad, 110}
		}
	}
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
