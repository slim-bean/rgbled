package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestMelodyBank(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mellow.s16le")
	bank := makeSamples()
	original := bank
	if err := loadMelody(dir, &bank); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	raw := make([]byte, tollPad*padFrames*2)
	install := func(data []byte) error {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return loadMelody(dir, &bank)
	}
	if install(raw[:len(raw)-2]) == nil || install(raw) == nil {
		t.Fatal("accepted truncated or empty bank")
	}
	for i := 0; i < tollPad; i++ {
		binary.LittleEndian.PutUint16(raw[2*(i*padFrames+48000):], uint16(500+i))
	}
	last := raw[len(raw)-2:]
	binary.LittleEndian.PutUint16(last, 0x8000)
	if install(raw) == nil {
		t.Fatal("accepted unsafe last pad")
	}
	for i := range bank[:tollPad] {
		if &bank[i][0] != &original[i][0] {
			t.Fatal("partial bank replaced fallback")
		}
	}
	binary.LittleEndian.PutUint16(last, 0)
	if err := install(raw); err != nil {
		t.Fatal(err)
	}
	if &bank[airhornPad][0] != &original[airhornPad][0] {
		t.Fatal("replaced horn")
	}
	var m mixer
	for i, pcm := range bank[:tollPad] {
		if len(pcm) != padFrames || pcm[48000] != int16(500+i) {
			t.Fatal("incorrect note order or duration")
		}
		m.add(&bank, hit{i, 127})
	}
	m.mix(make([]byte, 48000*4))
	var frame [4]byte
	if !m.mix(frame[:]) || binary.LittleEndian.Uint16(frame[:]) != 0 || binary.LittleEndian.Uint16(frame[2:]) != 2006 {
		t.Fatal("expected all four tails on main only after a second")
	}
}
