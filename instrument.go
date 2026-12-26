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
	"path/filepath"
	"time"
)

// The isolated first E4 of wav/03.wav (left, frames 9600..54599), before
// the next note enters. Resample once at startup, not on the Pi's audio path.
//
//go:embed assets/e4.s16le
var e4 []byte

const (
	tollPad    = 4
	airhornPad = 5
)

var noteNames = [...]string{"B3", "E4", "F#4", "G#4", "TOLL", "AIRHORN"}

func band(note string) int {
	for i, n := range noteNames {
		if note == n {
			return i
		}
	}
	return -1
}

type samples [len(noteNames)][]int16

// Keep the pad independent of scheduled recordings. If no isolated strike
// is installed, the last 14 seconds of the one o'clock mix are one toll.
func loadToll(dir string) ([]int16, error) {
	pcm, err := readToll(filepath.Join(dir, "toll.wav"), 0)
	if os.IsNotExist(err) {
		return readToll(filepath.Join(dir, "01.wav"), 20)
	}
	return pcm, err
}

func readToll(path string, skipSeconds int) ([]int16, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	intro := skipSeconds * 48000 * 4
	const tail = 14 * 48000 * 4
	var header [44]byte
	if _, err := io.ReadFull(f, header[:]); err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	if string(header[:4]) != "RIFF" || string(header[8:16]) != "WAVEfmt " || le.Uint16(header[20:]) != 1 || le.Uint16(header[22:]) != 2 || le.Uint32(header[24:]) != 48000 || le.Uint16(header[34:]) != 16 || string(header[36:40]) != "data" || le.Uint32(header[40:]) != uint32(intro+tail) {
		return nil, fmt.Errorf("expected rendered %ds stereo 48 kHz 16-bit %s", skipSeconds+14, path)
	}
	if _, err = f.Seek(int64(len(header)+intro), io.SeekStart); err != nil {
		return nil, err
	}
	pcm := make([]int16, tail/2)
	if err = binary.Read(f, le, pcm); err != nil {
		return nil, err
	}
	for i := 0; i < len(pcm); i += 2 {
		if pcm[i] < -226 || pcm[i] > 226 || pcm[i+1] < -6000 || pcm[i+1] > 6000 {
			return nil, fmt.Errorf("%s exceeds calibrated levels; check channel order and gain", path)
		}
	}
	return pcm, nil
}

const padFrames = 12 * 48000

// One bank file keeps a partial installation from mixing old and new voices.
// It contains four mono, speaker-calibrated strikes in noteNames order.
func loadMelody(dir string, bank *samples) error {
	f, err := os.Open(filepath.Join(dir, "mellow.s16le"))
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Size() != tollPad*padFrames*2 {
		return fmt.Errorf("expected four 12-second Bellfoundry pads")
	}
	var pads [tollPad][]int16
	for i := range pads {
		pcm := make([]int16, padFrames)
		if err := binary.Read(f, binary.LittleEndian, pcm); err != nil {
			return err
		}
		peak := 0
		for _, v := range pcm {
			peak = max(peak, int(v), -int(v))
		}
		if peak == 0 || peak > 4000 {
			return fmt.Errorf("invalid %s peak %d; run prepare_pads.py", noteNames[i], peak)
		}
		pads[i] = pcm
	}
	copy(bank[:tollPad], pads[:])
	return nil
}

func makeSamples() (bank samples) {
	bank[airhornPad] = airhorn()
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
	stereo   bool
	horn     bool
}
type mixer struct {
	voices [4]voice
	next   int
}

func (m *mixer) add(bank *samples, h hit) {
	// Restart the horn on tap. Fade any previous blast over 5 ms so rapid
	// stabs don't stack the long recorded tail or click at the cut.
	if h.pad == airhornPad {
		for i := range m.voices {
			v := &m.voices[i]
			if v.horn && len(v.pcm) > 240 {
				v.pcm = v.pcm[:240]
			}
		}
	}
	m.voices[m.next] = voice{pcm: bank[h.pad], velocity: h.velocity, stereo: h.pad == tollPad, horn: h.pad == airhornPad}
	m.next = (m.next + 1) % len(m.voices)
}
func (m *mixer) mix(block []byte) bool {
	clear(block)
	active := false
	for i := 0; i < len(block); i += 4 {
		total, sub := 0, 0
		for j := range m.voices {
			v := &m.voices[j]
			if len(v.pcm) == 0 {
				continue
			}
			active = true
			if v.stereo {
				sub += int(v.pcm[0]) * v.velocity / 127
				v.pcm = v.pcm[1:]
			}
			sample := int(v.pcm[0]) * v.velocity / 127
			if v.horn && len(v.pcm) <= 240 {
				sample = sample * (len(v.pcm) - 1) / 240
			}
			total += sample
			v.pcm = v.pcm[1:]
		}
		// Bound repeated strikes independently on the sub and speaker.
		binary.LittleEndian.PutUint16(block[i:], uint16(int16(max(-226, min(226, sub)))))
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
