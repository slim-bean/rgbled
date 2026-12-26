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
	"sync/atomic"
	"syscall"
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
	firstGong  = 6
)

var noteNames = [...]string{"B3", "E4", "F#4", "G#4", "TOLL", "AIRHORN", "GONG", "TAMTAM", "RISING"}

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
	pcm, err := readStereoPad(filepath.Join(dir, "toll.wav"), 0, 14)
	if os.IsNotExist(err) {
		return readStereoPad(filepath.Join(dir, "01.wav"), 20, 14)
	}
	return pcm, err
}

func readStereoPad(path string, skipSeconds, seconds int) ([]int16, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	intro := skipSeconds * 48000 * 4
	tail := seconds * 48000 * 4
	var header [44]byte
	if _, err := io.ReadFull(f, header[:]); err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	if string(header[:4]) != "RIFF" || string(header[8:16]) != "WAVEfmt " || le.Uint16(header[20:]) != 1 || le.Uint16(header[22:]) != 2 || le.Uint32(header[24:]) != 48000 || le.Uint16(header[34:]) != 16 || string(header[36:40]) != "data" || le.Uint32(header[40:]) != uint32(intro+tail) {
		return nil, fmt.Errorf("expected rendered %ds stereo 48 kHz 16-bit %s", skipSeconds+seconds, path)
	}
	if _, err = f.Seek(int64(len(header)+intro), io.SeekStart); err != nil {
		return nil, err
	}
	pcm := make([]int16, tail/2)
	if err = binary.Read(f, le, pcm); err != nil {
		return nil, err
	}
	// Only the new 01.wav has the +3 dB show trim baked in. Undo it
	// before applying live gain; legacy tails and toll.wav peak at <=226.
	if skipSeconds == 20 {
		peak := 0
		for i := 0; i < len(pcm); i += 2 {
			peak = max(peak, int(pcm[i]), -int(pcm[i]))
		}
		if peak == 316 { // Mellow or Colossus: 224 at +3 dB
			trim := math.Pow(10, 3.0/20)
			for i := 0; i < len(pcm); i += 2 {
				pcm[i] = int16(math.Round(float64(pcm[i]) / trim))
			}
		}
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

const (
	padSubDB     = -36 // already baked into the calibrated toll file
	defaultSubDB = -33
	unity        = 1 << 14
)

type mixer struct {
	voices [4]voice
	next   int
	level  *atomic.Int32
	gain   int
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
	m.voices[m.next] = voice{pcm: bank[h.pad], velocity: h.velocity, stereo: h.pad == tollPad || h.pad >= firstGong, horn: h.pad == airhornPad}
	m.next = (m.next + 1) % len(m.voices)
}
func (m *mixer) mix(block []byte) bool {
	clear(block)
	target := unity
	if m.level != nil {
		target = int(m.level.Load())
	}
	if m.gain == 0 {
		m.gain = target
	}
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
		// Limit stacked tolls and gongs before trim. Ramp live changes over one 10 ms
		// block so the waveform doesn't jump. At +6 dB peak is at most 451.
		gain := target
		if m.gain != target {
			gain = m.gain + (target-m.gain)*(i+4)/len(block)
		}
		sub = max(-226, min(226, sub)) * gain / unity
		binary.LittleEndian.PutUint16(block[i:], uint16(int16(sub)))
		binary.LittleEndian.PutUint16(block[i+2:], uint16(int16(max(-6000, min(6000, total)))))
	}
	m.gain = target
	return active
}

// Backpressure from aplay, not Go timer ticks, clocks real playback. Keep
// the pipe at one Pi page (~21 ms) so it can't hide hundreds of ms of audio
// ahead of a new hit. ALSA gets eight 10 ms periods and starts after six.
func startKeys(ctx context.Context, device string) (*exec.Cmd, *os.File, error) {
	if device == "" {
		device = "default"
	}
	cmd := exec.CommandContext(ctx, "aplay", "-q", "-D", device, "-t", "raw", "-f", "S16_LE", "-c", "2", "-r", "48000", "-B", "80000", "-F", "10000", "-R", "60000")
	cmd.Stderr = os.Stderr
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	defer reader.Close()
	if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, writer.Fd(), syscall.F_SETPIPE_SZ, 4096); errno != 0 {
		writer.Close()
		return nil, nil, fmt.Errorf("set audio pipe size: %w", errno)
	}
	cmd.Stdin = reader
	if err := cmd.Start(); err != nil {
		writer.Close()
		return nil, nil, err
	}
	return cmd, writer, nil
}

// One short-lived PCM stream for an entire series of taps.
func playKeys(ctx context.Context, device string, bank *samples, hits <-chan hit, simulate bool, level *atomic.Int32) error {
	m := mixer{level: level}
	block := make([]byte, 480*4)
	for {
		select {
		case <-ctx.Done():
			return nil
		case h := <-hits:
			m.add(bank, h)
		}
		if simulate {
			if err := m.feed(ctx, io.Discard, block, bank, hits, true); err != nil {
				return err
			}
			continue
		}
		cmd, pipe, err := startKeys(ctx, device)
		if err != nil {
			return err
		}
		err = m.feed(ctx, pipe, block, bank, hits, device == "null")
		pipe.Close()
		waitErr := cmd.Wait()
		if ctx.Err() != nil {
			return nil // CommandContext killed the reader, unblocking any pending write.
		}
		if err != nil {
			return err
		}
		if waitErr != nil {
			return waitErr
		}
	}
}

func (m *mixer) feed(ctx context.Context, stream io.Writer, block []byte, bank *samples, hits <-chan hit, unclocked bool) error {
	// Only simulation and ALSA null lack hardware pacing.
	var tick *time.Ticker
	if unclocked {
		tick = time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
	}
	for idle := 0; idle < 400 && ctx.Err() == nil; {
		// We are the sole reader. Mix every tap queued during the last write.
		for n := len(hits); n > 0; n-- {
			m.add(bank, <-hits)
		}
		if m.mix(block) {
			idle = 0
		} else {
			idle++
		}
		if _, err := stream.Write(block); err != nil {
			return fmt.Errorf("live audio: %w", err)
		}
		if tick != nil {
			<-tick.C
		}
	}
	return nil
}
