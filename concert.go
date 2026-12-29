package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"

	led "github.com/aggronerd/rpio-apa102"
)

// Only these local pairs can become manual shows. Never build paths from requests.
type palette [4][3]float64

var concerts = map[string]palette{
	"virtuoso": {{255, 238, 70}, {255, 118, 0}},
	"chaos":    {{255, 245, 110}, {255, 84, 0}},
	"mountain": {{0, 115, 68}, {26, 231, 96}, {185, 254, 73}, {255, 172, 12}},
	"bach":     {{95, 51, 255}, {30, 136, 255}, {59, 253, 223}, {255, 234, 163}},
	"prelude":  {{135, 7, 49}, {243, 37, 91}, {181, 74, 249}, {255, 180, 200}},
	"kyiv":     {{21, 66, 204}, {25, 158, 255}, {255, 170, 8}, {255, 228, 117}},
	"mars":     {{168, 9, 0}, {246, 42, 5}, {255, 103, 11}, {255, 216, 127}},
}

func loadConcert(dir, id string) (*choir, error) {
	colors, ok := concerts[id]
	if !ok {
		return nil, fmt.Errorf("unknown concert")
	}
	data, err := os.ReadFile(filepath.Join(dir, id+".json"))
	if err != nil {
		return nil, err
	}
	var score struct {
		Seconds int
		Notes   [][3]int
	}
	if err = json.Unmarshal(data, &score); err != nil {
		return nil, err
	}
	if score.Seconds < 2 || score.Seconds > 600 || len(score.Notes) == 0 || len(score.Notes) > 30000 {
		return nil, fmt.Errorf("invalid concert length")
	}
	// Flight cues carry a single sounding melody pitch rather than a voice ID.
	low, high := 0, 3
	switch id {
	case "virtuoso":
		low, high = 39, 86
	case "chaos":
		low, high = 30, 77
	}
	last := -1
	for _, n := range score.Notes {
		if n[0] < 0 || n[0] < last || (low > 0 && n[0] == last) || n[0] >= score.Seconds*1000 || n[1] < low || n[1] > high || n[2] < 1 || n[2] > 127 {
			return nil, fmt.Errorf("invalid cue %v", n)
		}
		last = n[0]
	}
	file := id + ".wav"
	f, err := os.Open(filepath.Join(dir, file))
	if err != nil {
		return nil, fmt.Errorf("audio: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	var h [44]byte
	if _, err = io.ReadFull(f, h[:]); err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	size := uint32(score.Seconds * 48000 * 4)
	if !info.Mode().IsRegular() || info.Size() != 44+int64(size) || string(h[:4]) != "RIFF" || le.Uint32(h[4:]) != size+36 || string(h[8:16]) != "WAVEfmt " || le.Uint32(h[16:]) != 16 || le.Uint16(h[20:]) != 1 || le.Uint16(h[22:]) != 2 || le.Uint32(h[24:]) != 48000 || le.Uint32(h[28:]) != 192000 || le.Uint16(h[32:]) != 4 || le.Uint16(h[34:]) != 16 || string(h[36:40]) != "data" || le.Uint32(h[40:]) != size {
		return nil, fmt.Errorf("invalid stereo concert recording")
	}
	return &choir{file: file, notes: score.Notes, duration: time.Duration(score.Seconds) * time.Second, frame: func(frame []led.LED, elapsed time.Duration, notes [][3]int) {
		if low > 0 {
			flightFrame(frame, int(elapsed.Milliseconds()), notes, low, high, colors, score.Seconds*1000, id == "chaos")
			return
		}
		concertFrame(frame, int(elapsed.Milliseconds()), notes, id, colors, score.Seconds*1000)
	}}, nil
}

// Reduce the recent attacks to four envelopes before visiting the pixels.
func concertFrame(frame []led.LED, ms int, notes [][3]int, id string, colors palette, end int) {
	clear(frame)
	if ms >= end || ms < notes[0][0] {
		return
	}
	var glow, age [4]float64
	last := notes[len(notes)-1][0]
	fade := min(1, float64(end-ms)/2400)
	top := sort.Search(len(notes), func(i int) bool { return notes[i][0] > ms })
	for j := top - 1; j >= 0; j-- {
		n := notes[j]
		v := n[1]
		dt := float64(ms-n[0]) / 1000
		life := .39
		if n[0] == last {
			life = 3.7
		} else if dt > 3 {
			break
		} else if id == "prelude" || id == "kyiv" {
			life = .95
		}
		if glow[v] == 0 {
			age[v] = dt
		}
		glow[v] += float64(n[2]) / 127 * math.Exp(-dt/life)
	}
	progress := min(1, float64(ms)/float64(max(1, last)))
	for i := range frame {
		x := (float64(i) + .5) / float64(len(frame))
		v := int(4 * x)
		pos := 4*x - float64(v)
		switch id {
		case "mars":
			pos = 1 - pos // descending ranks
		case "bach":
			v = i % 4
			pos = x // four interwoven lines
		case "prelude":
			pos = math.Abs(2*pos - 1) // expand from each centre
		case "kyiv":
			pos = math.Abs(2*x - 1)
			v = int(pos * 4) // paired arches
		case "mountain":
			pos += progress * progress * 18
			pos -= math.Floor(pos)
		}
		c := colors[v]
		front := max(0, 1-3*math.Abs(pos-2*age[v]))
		a := min(1, glow[v]) * (.48 + .52*front)
		if id == "mountain" {
			heat := max(0, progress*4-3)
			c[0] += (255 - c[0]) * heat
			c[1] *= 1 - .78*heat
		}
		if ms >= last {
			a = max(a, .65*float64(end-ms)/float64(end-last))
		}
		a *= fade
		frame[i] = led.LED{Red: byte(c[0] * a), Green: byte(c[1] * a), Blue: byte(c[2] * a), Brightness: 12}
	}
}
