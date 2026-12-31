package main

import (
	"context"
	"fmt"
	"log"
	"maps"
	"math"
	"os"
	"sync/atomic"
	"time"

	led "github.com/aggronerd/rpio-apa102"
	"rgbled/pkg/pattern"
)

var ids = map[string]string{"Northern Lights": "aurora", "First Snow": "snow", "Peppermint": "peppermint", "Hearth": "hearth", "Starburst": "starburst", "Fireflies": "fireflies", "Solstice": "solstice", "Stained Glass": "glass"}

func planned(target time.Time) *performance {
	kind, lead, count := "hourly", bellLead, bellCount(target)
	if target.Equal(yearBoundary(target)) {
		kind, lead = "newyear", yearLead
	} else if target.Minute() == 30 {
		kind, lead, count = "temple", templeLead, 1
	}
	return &performance{kind, count, target.Add(-lead).UnixMilli(), target.UnixMilli(), "schedule"}
}

// Publish absolute times far enough ahead for Pixel64 to stage its BLE upload.
func upcoming(now time.Time) (next, hour *performance) {
	target := bellNext(now).Add(-30 * time.Minute)
	for ; hour == nil; target = target.Add(30 * time.Minute) {
		if !scheduledTime(target) {
			continue
		}
		p := planned(target)
		if p.Start <= now.UnixMilli() {
			continue
		}
		if next == nil {
			next = p
		}
		if p.Kind == "hourly" {
			hour = p
		}
	}
	return
}

type output struct {
	write func([]led.LED)
	star  func(bool)
}
type show struct {
	recordedHorn bool
	performances map[string]*choir
	subGain      atomic.Int32
	state
	*remote
	out                                 output
	clock                               TreeBells
	sim                                 bool
	scenes                              map[string]pattern.Scene
	rot                                 *rotation
	pixels                              []led.LED
	began, lastPreview, news, scheduled time.Time
	dark                                bool
	lastSignal                          time.Time
	hits                                chan hit
	bank                                samples
	flashes                             [len(noteNames)]time.Time
	strength                            [len(noteNames)]int
	done                                chan error
	cancel                              context.CancelFunc
	keyMode                             bool
	cues                                []BellCue
}

func newShow(r *remote, out output, clock TreeBells, sim bool) *show {
	s := &show{remote: r, out: out, clock: clock, sim: sim, scenes: map[string]pattern.Scene{}, rot: newRotation(), pixels: make([]led.LED, ledCount), bank: makeSamples()}
	s.setSub(defaultSubDB)
	s.performances = maps.Clone(choirs)
	if clock.WavDir != "" {
		s.Concerts = make(map[string]int)
		for id := range concerts {
			if c, err := loadConcert(clock.WavDir, id); err == nil {
				s.performances[id] = c
				s.Concerts[id] = int(c.duration / time.Second)
				log.Printf("Loaded %s (%d cues)", id, len(c.notes))
			} else if !os.IsNotExist(err) {
				log.Printf("%s unavailable: %v", id, err)
			}
		}
		if c, err := loadSATB(clock.WavDir); err == nil {
			s.performances["satb"] = c
			s.SATB = true
			log.Printf("Loaded SATB performance (%d cues)", len(c.notes))
		} else if !os.IsNotExist(err) {
			log.Printf("SATB unavailable: %v", err)
		}
	}
	s.Gongs = sim
	if clock.WavDir != "" && !sim {
		if e := loadGongs(clock.WavDir, &s.bank); e == nil {
			s.Gongs = true
			log.Print("Loaded Bellfoundry gongs (3 x 18s)")
		} else if !os.IsNotExist(e) {
			log.Printf("Gongs unavailable: %v", e)
		}
		var err error
		if e := loadMelody(clock.WavDir, &s.bank); e == nil {
			log.Print("Loaded Bellfoundry Mellow pads (4 x 12s)")
		} else if !os.IsNotExist(e) {
			log.Printf("Falling back to original melody pads: %v", e)
		}
		if horn, e := loadAirhorn(clock.WavDir); e == nil {
			s.bank[airhornPad] = horn
			s.recordedHorn = true
			log.Printf("Loaded recorded DJ airhorn (%d frames)", len(horn))
		} else if !os.IsNotExist(e) {
			log.Printf("Falling back to synthesized horn: %v", e)
		}
		s.bank[tollPad], err = loadToll(clock.WavDir)
		if err != nil {
			log.Printf("hour toll pad unavailable: %v", err)
		} else {
			log.Printf("Loaded hour toll pad (%d stereo frames)", len(s.bank[tollPad])/2)
		}
	}
	for _, p := range s.rot.items {
		scene := p.(pattern.Scene)
		name := scene.Name()
		id := ids[name]
		s.scenes[id] = scene
		s.Effects = append(s.Effects, effectInfo{id, name})
	}
	return s
}
func (s *show) setSub(db int) {
	s.SubDB = db
	s.subGain.Store(int32(math.Round(unity * math.Pow(10, float64(db-padSubDB)/20))))
}

func (s *show) announce(now time.Time) {
	s.Now = now.UnixMilli()
	s.Local = now.Format(time.RFC3339)
	s.Next, s.Hour = upcoming(now)
	s.NewYear = 0
	if midnight := yearBoundary(now); !midnight.IsZero() {
		s.NewYear = midnight.UnixMilli()
	}
	s.news = now
	s.publish("state", s.state)
}
func (s *show) finish(err error) {
	s.cancel()
	s.done = nil
	s.keyMode = false
	s.Playing = nil
	s.cues = nil
	if err != nil {
		s.Error = err.Error()
		log.Print(err)
	}
	s.news = time.Time{}
}
func (s *show) stop() {
	if s.done != nil {
		s.cancel()
		<-s.done
		s.finish(nil)
	}
	s.flashes = [len(noteNames)]time.Time{}
	s.Pending = nil
}
func (s *show) start(p *performance) {
	s.stop()
	s.Playing = p
	s.Error = ""
	start := time.UnixMilli(p.Start)
	if p.Kind == "hourly" {
		s.cues = bellPlan(start, p.Count)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	done := make(chan error, 1)
	s.done = done
	go func() {
		if s.sim {
			duration := 31 * time.Second
			if c := s.performances[p.Kind]; c != nil {
				duration = c.duration
			}
			if p.Kind == "newyear" {
				duration = yearLead + yearTail
			} else if p.Kind == "hourly" {
				duration = 34*time.Second + time.Duration(p.Count-1)*bellGap
			}
			select {
			case <-time.After(duration):
			case <-ctx.Done():
			}
			done <- nil
		} else if p.Kind == "newyear" {
			done <- s.clock.playNewYear(ctx, time.UnixMilli(p.Strike))
		} else if c := s.performances[p.Kind]; c != nil {
			done <- s.clock.playChoir(ctx, c)
		} else if p.Kind == "temple" {
			done <- s.clock.playTemple(ctx)
		} else {
			done <- s.clock.Play(ctx, p.Count)
		}
	}()
}
func (s *show) strike(h hit, now time.Time) int {
	if !s.sim && len(s.bank[h.pad]) == 0 {
		return 503
	}
	if now.Sub(s.flashes[h.pad]) < 25*time.Millisecond {
		return 429
	}
	if !s.keyMode {
		ctx, cancel := context.WithCancel(context.Background())
		s.cancel = cancel
		s.keyMode = true
		s.Error = ""
		done, hits := make(chan error, 1), make(chan hit, 8)
		s.hits = hits
		s.done = done
		go func() { done <- playKeys(ctx, s.clock.Device, &s.bank, hits, s.sim, &s.subGain) }()
	}
	select {
	case s.hits <- h:
	default:
		return 429
	}
	s.flashes[h.pad] = now
	s.strength[h.pad] = h.velocity
	return 202
}
func (s *show) handle(a action, now time.Time) int {
	switch a.Op {
	case "effect":
		if a.Seconds < 0 || a.Seconds > 86400 {
			return 400
		}
		if a.Effect == "shuffle" {
			s.Hold = ""
		} else if s.scenes[a.Effect] != nil {
			s.Hold = a.Effect
		} else {
			return 400
		}
		s.Until = 0
		if s.Hold != "" && a.Seconds > 0 {
			s.Until = now.Add(time.Duration(a.Seconds) * time.Second).UnixMilli()
		}
		s.choose(now)
	case "play":
		if !s.sim && s.clock.WavDir == "" {
			return 503
		}
		if a.Delay < 0 || a.Delay > 120000 {
			return 400
		}
		lead := bellLead
		c := s.performances[a.Kind]
		if _, concert := concerts[a.Kind]; (concert || a.Kind == "satb") && c == nil {
			return 503
		}
		switch {
		case c != nil:
			lead = time.Duration(c.notes[0][0]) * time.Millisecond
			a.Count = 1
		case a.Kind == "temple":
			lead = templeLead
			a.Count = 1
		case a.Kind == "hourly":
			if a.Count < 1 || a.Count > 12 {
				return 400
			}
		default:
			return 400
		}
		if s.Playing != nil || s.Pending != nil {
			return 409
		}
		start := now.Add(time.Duration(a.Delay)*time.Millisecond + s.clock.Delay)
		next, _ := upcoming(now)
		if next.Kind == "newyear" && c == nil {
			duration := 31 * time.Second
			if a.Kind == "hourly" {
				duration = 34*time.Second + time.Duration(a.Count-1)*bellGap
			}
			if start.Add(duration+time.Second).UnixMilli() >= next.Start {
				return 409
			}
		}
		if c != nil && start.Add(c.duration+time.Second).UnixMilli() >= next.Start {
			return 409
		}
		if start.UnixMilli()+1000 >= next.Start {
			return 409
		}
		s.Pending = &performance{a.Kind, a.Count, start.UnixMilli(), start.Add(lead).UnixMilli(), "manual"}
	case "sub":
		if a.SubDB == nil || *a.SubDB < -48 || *a.SubDB > -30 {
			return 400
		}
		s.setSub(*a.SubDB)
	case "stop":
		s.stop()
		s.Error = ""
	case "strike":
		i := band(a.Note)
		v := 96
		if a.Velocity != nil {
			v = *a.Velocity
		}
		if i < 0 || v < 1 || v > 127 {
			return 400
		}
		if s.Playing != nil {
			return 409
		}
		if status := s.strike(hit{i, v}, now); status != 202 {
			return status
		}
		s.publish("strike", map[string]any{"note": a.Note, "velocity": v, "at_ms": now.UnixMilli()})
	case "signal":
		local, err := time.Parse(time.RFC3339, a.Local)
		if err != nil {
			return 400
		}
		s.publish("signal", map[string]any{"local_time": local.Format(time.RFC3339), "at_ms": now.UnixMilli()})
	default:
		return 404
	}
	return 202
}
func (s *show) choose(now time.Time) {
	s.Effect = s.Hold
	if s.Effect == "" {
		s.Effect = ids[s.rot.next().(pattern.Scene).Name()]
	}
	s.began = now
	s.news = time.Time{}
}
func (s *show) advance(now time.Time) {
	s.yearSignal(now)
	if s.Until > 0 && now.UnixMilli() >= s.Until {
		s.Hold = ""
		s.Until = 0
		s.choose(now)
	}
	if s.Effect == "" || now.Sub(s.began) >= s.scenes[s.Effect].Duration() {
		s.choose(now)
	}
	if target, due := chimeDue(now, s.scheduled, s.clock.Delay); due && (s.clock.WavDir != "" || s.sim) {
		s.scheduled = target
		s.start(planned(target))
		s.news = time.Time{}
	} else if s.Pending != nil && now.Add(s.clock.Delay).UnixMilli() >= s.Pending.Start {
		s.start(s.Pending)
		s.news = time.Time{}
	}
}
func (s *show) draw(now time.Time) {
	lights := lightsOn(now)
	if lights != s.Lights {
		s.out.star(lights)
		s.Lights = lights
		s.news = time.Time{}
	}
	if s.Playing != nil {
		if s.Playing.Kind == "newyear" {
			yearFrame(s.pixels, now.Sub(time.UnixMilli(s.Playing.Strike)).Seconds())
		} else if c := s.performances[s.Playing.Kind]; c != nil {
			c.frame(s.pixels, now.Sub(time.UnixMilli(s.Playing.Start)), c.notes)
		} else if s.Playing.Kind == "temple" {
			t := now.Sub(time.UnixMilli(s.Playing.Strike)).Seconds()
			if t < 0 {
				return
			}
			templeFrame(s.pixels, t)
		} else {
			if len(s.cues) == 0 || now.Before(s.cues[0].At) {
				return
			}
			for len(s.cues) > 1 && !now.Before(s.cues[1].At) {
				s.cues = s.cues[1:]
			}
			hourFrame(s.pixels, s.cues[0], now)
		}
	} else {
		if mid := yearBoundary(now); !mid.IsZero() && now.Before(mid) && mid.Sub(now) <= 5*time.Minute && !mid.Equal(s.scheduled) {
			yearFrame(s.pixels, now.Sub(mid).Seconds())
		} else if lights {
			s.scenes[s.Effect].Frame(s.pixels, now.Sub(s.began))
		} else {
			clear(s.pixels)
		}
		// The deep pad washes the entire tree gold, then reveals the scene again.
		if age := now.Sub(s.flashes[tollPad]).Seconds(); age >= 0 && age < 6 {
			v := float64(s.strength[tollPad]) / 127 * math.Exp(-age/1.35)
			for i := range s.pixels {
				p := &s.pixels[i]
				p.Red = byte(220*v + float64(p.Red)*(1-v))
				p.Green = byte(124*v + float64(p.Green)*(1-v))
				p.Blue = byte(32*v + float64(p.Blue)*(1-v))
				p.Brightness = 12
			}
		}
		for i, at := range s.flashes[firstGong:] {
			if age := now.Sub(at).Seconds(); age >= 0 && age < 6 {
				gongWave(s.pixels, i, age, s.strength[firstGong+i])
			}
		}
		age := now.Sub(s.flashes[airhornPad]).Seconds()
		if s.recordedHorn {
			recordedHornWave(s.pixels, s.bank[airhornPad], age, s.strength[airhornPad])
		} else {
			airhornWave(s.pixels, age, s.strength[airhornPad])
		}
		for i, at := range s.flashes[:tollPad] {
			t := now.Sub(at).Seconds()
			if t < 0 || t > 1 {
				continue
			}
			v := float64(s.strength[i]) / 127 * (1 - t) * (1 - t)
			for j := i * len(s.pixels) / 4; j < (i+1)*len(s.pixels)/4; j++ {
				p := &s.pixels[j]
				p.Red = max(p.Red, byte(255*v))
				p.Green = max(p.Green, byte(164*v))
				p.Blue = max(p.Blue, byte(48*v))
				p.Brightness = 12
			}
		}
	}
	dark := !lights && s.Playing == nil
	if dark {
		for i, at := range s.flashes {
			if now.Sub(at) < 6*time.Second || (i == airhornPad && s.recordedHorn && now.Sub(at) < 10*time.Second) {
				dark = false
				break
			}
		}
	}
	if !dark || !s.dark {
		s.out.write(s.pixels)
	}
	s.dark = dark
	if now.Sub(s.lastPreview) >= 120*time.Millisecond && s.watching() {
		s.lastPreview = now
		buf := make([]byte, 0, 3*len(s.pixels))
		for _, p := range s.pixels {
			buf = append(buf, p.Red, p.Green, p.Blue)
		}
		s.publish("pixels", buf)
	}
}
func (s *show) run(ctx context.Context) {
	defer s.stop()
	tick := time.NewTicker(time.Second / 30)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case q := <-s.commands:
			if q.ctx.Err() != nil {
				continue
			}
			now := time.Now()
			s.advance(now)
			status := s.handle(q.action, now)
			q.reply <- status
			if status == 202 {
				s.advance(now)
				s.announce(now)
			}
		case err := <-s.done:
			s.finish(err)
		case <-tick.C:
			now := time.Now()
			s.advance(now)
			s.draw(now)
			if now.Sub(s.news) >= time.Second || now.Before(s.news) || (s.NewYear != 0 && now.Unix() != s.news.Unix()) {
				s.announce(now)
			}
		}
	}
}

func configuredClock() TreeBells {
	delay, _ := time.ParseDuration(os.Getenv("RGBLED_DELAY"))
	if delay < 0 || delay > time.Second {
		delay = 0
	}
	return TreeBells{WavDir: os.Getenv("RGBLED_WAV"), Device: os.Getenv("RGBLED_PCM"), Delay: delay}
}
func (s *show) preview(ctx context.Context, kind string) {
	start := time.Now().Add(s.clock.Delay)
	p := &performance{Kind: kind, Count: 3, Start: start.UnixMilli(), Strike: start.Add(bellLead).UnixMilli()}
	if kind == "temple" {
		p.Strike = start.Add(templeLead).UnixMilli()
	}
	s.start(p)
	defer s.stop()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	s.Lights = lightsOn(time.Now())
	for {
		select {
		case <-ctx.Done():
			return
		case err := <-s.done:
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
			return
		case now := <-tick.C:
			s.draw(now)
		}
	}
}
