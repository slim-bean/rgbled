package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// The optional fourth performance is installed locally, not embedded in Go.
// Its 75-second, 48 kHz stereo PCM file has a canonical 44-byte WAV header.
func loadSATB(dir string) (*choir, error) {
	data, err := os.ReadFile(filepath.Join(dir, "satb.json"))
	if err != nil {
		return nil, err
	}
	var score struct {
		Notes [][3]int `json:"notes"`
	}
	if err := json.Unmarshal(data, &score); err != nil {
		return nil, err
	}
	if len(score.Notes) == 0 {
		return nil, fmt.Errorf("empty SATB score")
	}
	last := 0
	for _, n := range score.Notes {
		if n[0] < last || n[0] > 67000 || n[1] < 0 || n[1] > 3 || n[2] < 1 || n[2] > 127 {
			return nil, fmt.Errorf("invalid SATB cue %v", n)
		}
		last = n[0]
	}
	info, err := os.Stat(filepath.Join(dir, "satb.wav"))
	if err != nil {
		return nil, fmt.Errorf("SATB audio: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() != 44+75*48000*4 {
		return nil, fmt.Errorf("expected 75-second SATB recording")
	}
	return &choir{file: "satb.wav", notes: score.Notes, duration: 75 * time.Second, frame: shchedrykFrame}, nil
}
