package main

import (
	"context"
	_ "embed"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"time"
)

// The isolated first E4 of wav/03.wav (left, frames 9600..54599), before
// the next note enters. Resample once at startup, not on the Pi's audio path.
//
//go:embed assets/e4.s16le
var e4 []byte
var noteNames = [...]string{"B3", "E4", "F#4", "G#4"}

func band(note string) int {
	for i, n := range noteNames {
		if note == n {
			return i
		}
	}
	return -1
}

type samples [4][]int16

func makeSamples() (bank samples) {
	gain := math.Pow(10, -12.0/20)
	for i, steps := range []int{-5, 0, 2, 4} {
		rate := math.Exp2(float64(steps) / 12)
		n := int(float64(len(e4)/2-1) / rate)
		bank[i] = make([]int16, n)
		for j := range bank[i] {
			x := float64(j) * rate
			off := int(x) * 2
			frac := x - float64(int(x))
			a := float64(int16(binary.LittleEndian.Uint16(e4[off:])))
			b := float64(int16(binary.LittleEndian.Uint16(e4[off+2:])))
			fade := math.Min(1, float64(n-1-j)/12000)
			bank[i][j] = int16((a + (b-a)*frac) * fade * gain)
		}
	}
	return
}

type hit struct{ pad, velocity int }
type voice struct {
	pcm      []int16
	velocity int
}
type mixer struct {
	voices [4]voice
	next   int
}

func (m *mixer) add(bank *samples, h hit) {
	m.voices[m.next] = voice{bank[h.pad], h.velocity}
	m.next = (m.next + 1) % len(m.voices)
}
func (m *mixer) mix(block []byte) bool {
	clear(block)
	active := false
	for i := 0; i < len(block); i += 4 {
		total := 0
		for j := range m.voices {
			v := &m.voices[j]
			if len(v.pcm) == 0 {
				continue
			}
			active = true
			total += int(v.pcm[0]) * v.velocity / 127
			v.pcm = v.pcm[1:]
		}
		// Leave the left/sub channel silent. Limit overlapping attacks.
		binary.LittleEndian.PutUint16(block[i+2:], uint16(int16(max(-6000, min(6000, total)))))
	}
	return active
}

// One short-lived PCM stream for an entire series of taps, never one process
// per hit. Pace writes so Linux's pipe buffer can't queue hundreds of ms.
func playKeys(ctx context.Context, device string, bank *samples, hits <-chan hit, simulate bool) error {
	var m mixer
	var stream io.WriteCloser
	var cmd *exec.Cmd
	defer func() {
		if stream != nil {
			stream.Close()
			cmd.Wait()
		}
	}()
	block := make([]byte, 480*4)
	for {
		select {
		case <-ctx.Done():
			return nil
		case h := <-hits:
			m.add(bank, h)
		}
		if !simulate {
			if device == "" {
				device = "default"
			}
			cmd = exec.CommandContext(ctx, "aplay", "-q", "-D", device, "-t", "raw", "-f", "S16_LE", "-c", "2", "-r", "48000", "-B", "60000", "-F", "10000", "-R", "20000")
			cmd.Stderr = os.Stderr
			pipe, err := cmd.StdinPipe()
			if err != nil {
				return err
			}
			if err = cmd.Start(); err != nil {
				pipe.Close()
				return err
			}
			stream = pipe
		}
		tick := time.NewTicker(10 * time.Millisecond)
		idle := 0
		for idle < 400 {
			if m.mix(block) {
				idle = 0
			} else {
				idle++
			}
			if stream != nil {
				if _, err := stream.Write(block); err != nil {
					tick.Stop()
					return fmt.Errorf("live audio: %w", err)
				}
			}
		wait:
			for {
				select {
				case <-ctx.Done():
					tick.Stop()
					return nil
				case h := <-hits:
					idle = 0
					m.add(bank, h)
				case <-tick.C:
					break wait
				}
			}
		}
		tick.Stop()
		if stream != nil {
			stream.Close()
			stream = nil
			if err := cmd.Wait(); err != nil {
				return err
			}
		}
	}
}
