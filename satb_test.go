package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOptionalSATB(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 25, 12, 10, 0, 0, time.UTC)
	a := action{Op: "play", Kind: "satb"}
	original := simulation()
	defer original.stop()
	if original.SATB || original.handle(a, now) != 503 {
		t.Fatal("offered missing performance")
	}
	f, err := os.Create(filepath.Join(dir, "satb.wav"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(44 + 75*48000*4); err != nil {
		t.Fatal(err)
	}
	f.Close()
	put := func(text string) {
		if err := os.WriteFile(filepath.Join(dir, "satb.json"), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, cues := range []string{`{}`, `{"notes":[[0,4,100]]}`, `{"notes":[[200,2,60],[100,1,40]]}`} {
		put(cues)
		if _, err := loadSATB(dir); err == nil {
			t.Fatal("invalid cues accepted")
		}
	}
	put(`{"notes":[[250,3,80],[66483,2,60]]}`)
	s := newShow(newRemote(), original.out, TreeBells{WavDir: dir}, true)
	defer s.stop()
	if !s.SATB || len(s.performances) != 4 || len(original.performances) != 3 || s.handle(a, now) != 202 {
		t.Fatal("SATB registration")
	}
	s.advance(now)
	if s.Playing == nil || s.Playing.Strike != now.UnixMilli()+250 {
		t.Fatal("first cue")
	}
	s.draw(now.Add(250 * time.Millisecond))
	if s.pixels[135].Blue == 0 {
		t.Fatal("missing soprano")
	}
	s.stop()
	if s.handle(a, now.Add(19*time.Minute)) != 409 {
		t.Fatal("collision accepted")
	}
}
