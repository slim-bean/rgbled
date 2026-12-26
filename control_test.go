package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	led "github.com/aggronerd/rpio-apa102"
)

func simulation() *show {
	return newShow(newRemote(), output{func([]led.LED) {}, func(bool) {}, func([]led.LED) {}}, TreeBells{}, true)
}
func TestHoldAndPriority(t *testing.T) {
	s := simulation()
	defer s.stop()
	now := time.Date(2026, 12, 25, 8, 59, 10, 0, time.UTC)
	next, hour := upcoming(now)
	if next != hour || hour.Count != 9 || hour.Start != now.Add(30*time.Second).UnixMilli() {
		t.Fatal(hour)
	}
	if s.handle(action{Op: "effect", Effect: "aurora", Seconds: 60}, now) != 202 {
		t.Fatal("hold")
	}
	if s.handle(action{Op: "play", Kind: "temple", Delay: 5000}, now) != 202 || s.Pending == nil {
		t.Fatal("pending")
	}
	s.advance(now.Add(5 * time.Second))
	if s.Playing.Kind != "temple" || s.Pending != nil {
		t.Fatal("manual start")
	}
	if s.handle(action{Op: "strike", Note: "B3"}, now) != 409 {
		t.Fatal("overlap")
	}
	s.advance(now.Add(30 * time.Second))
	if s.Playing.Kind != "hourly" || s.Playing.Source != "schedule" || s.Playing.Count != 9 {
		t.Fatal("priority")
	}
	s.draw(now.Add(31 * time.Second))
	s.stop()
	s.advance(now.Add(30 * time.Second))
	if s.Playing != nil || s.Effect != "aurora" {
		t.Fatal("replayed or lost hold")
	}
	s.advance(now.Add(time.Minute))
	if s.Hold != "" || s.Until != 0 {
		t.Fatal("timer")
	}
	next, hour = upcoming(now.Add(time.Minute))
	if next.Kind != "temple" || hour.Count != 10 || next.Strike-next.Start != 3000 {
		t.Fatal(next, hour)
	}
	next, _ = upcoming(now.Add(14 * time.Hour))
	if next.Count != 7 || time.UnixMilli(next.Strike).UTC().Day() != 26 {
		t.Fatal(next)
	}
}
func TestKeys(t *testing.T) {
	bank := makeSamples()
	var m mixer
	var block [1920]byte
	for i := range bank[:tollPad] {
		m.add(&bank, hit{i, 127})
	}
	if !m.mix(block[:]) {
		t.Fatal("silent")
	}
	peak := 0
	for i := 0; i < len(block); i += 4 {
		if binary.LittleEndian.Uint16(block[i:]) != 0 {
			t.Fatal("sub leakage")
		}
		peak = max(peak, int(int16(binary.LittleEndian.Uint16(block[i+2:]))))
	}
	if peak == 0 || peak > 6000 {
		t.Fatal(peak)
	}
	s := simulation()
	defer s.stop()
	now := time.Now()
	if s.handle(action{Op: "strike", Note: "F#4"}, now) != 202 || s.handle(action{Op: "strike", Note: "F#4"}, now) != 429 || s.handle(action{Op: "strike", Note: "E4"}, now) != 202 {
		t.Fatal("debounce must be per pad")
	}
}
func TestAPIBoundaries(t *testing.T) {
	s := simulation()
	h := s.handler(netip.MustParsePrefix("172.20.0.0/16"), "tree.test")
	for _, tc := range []struct {
		ip, host, origin string
		want             int
	}{
		{"127.0.0.1", "localhost", "", 200}, {"127.0.0.1", "other.test", "", 403}, {"127.0.0.1", "localhost", "http://other.test", 403}, {"172.20.1.2", "tree.test", "", 200}, {"172.20.1.2", "tree.test", "http://tree.test", 200}, {"192.0.2.1", "tree.test", "", 403},
	} {
		q := httptest.NewRequest("GET", "http://"+tc.host+"/", nil)
		q.RemoteAddr = tc.ip + ":443"
		q.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		if w.Code != tc.want {
			t.Errorf("%v: %d", tc, w.Code)
		}
	}
}
func TestProxy(t *testing.T) {
	r := newRemote()
	r.proxyHost = "tree.test"
	r.proxyNet = netip.MustParsePrefix("172.20.1.0/24")
	h := r.handler(netip.MustParsePrefix("172.20.0.0/16"), "pi.test")
	for _, tc := range []struct {
		peer, host, xff, origin string
		want                    int
	}{
		{"172.20.1.1", "tree.test", "172.20.3.5", "https://tree.test", 200},
		{"172.20.1.1", "tree.test", "10.42.9.0", "https://tree.test", 200},
		{"172.20.1.1", "tree.test", "172.20.3.5", "https://other.test", 403},
		{"172.20.1.1", "tree.test", "172.20.3.5, 192.0.2.1", "", 403},
		{"172.20.1.1", "tree.test", "", "", 403},
		{"172.20.1.1", "pi.test", "172.20.3.5", "", 403},
		{"172.20.1.254", "tree.test", "172.20.3.5", "", 200},
		{"172.20.2.1", "tree.test", "172.20.3.5", "", 403},
	} {
		q := httptest.NewRequest("GET", "http://"+tc.host+"/", nil)
		q.RemoteAddr = tc.peer + ":1234"
		q.Header.Set("Origin", tc.origin)
		q.Header.Set("X-Forwarded-For", tc.xff)
		q.Header.Set("X-Forwarded-Proto", "https")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		if w.Code != tc.want {
			t.Errorf("%v: %d", tc, w.Code)
		}
	}
}

func TestSignalStream(t *testing.T) {
	s := simulation()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.announce(time.Now())
	go s.run(ctx)
	server := httptest.NewServer(s.handler(netip.Prefix{}, ""))
	defer server.Close()
	client := server.Client()
	client.Timeout = 3 * time.Second
	resp, err := client.Get(server.URL + api + "events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	scanner := bufio.NewScanner(resp.Body)
	if !scanner.Scan() || scanner.Text() != "event: state" || !scanner.Scan() || !json.Valid([]byte(strings.TrimPrefix(scanner.Text(), "data: "))) {
		t.Fatal("missing initial snapshot")
	}
	for _, tc := range []struct {
		path, body string
		want       int
	}{
		{"sub", `{}`, 400}, {"sub", `{"sub_db":-29}`, 400}, {"sub", `{"sub_db":-49}`, 400},
		{"sub", `{"sub_db":-34.5}`, 400}, {"sub", `{"sub_db":-30}`, 202},
		{"effect", `{"effect":"hearth","seconds":90}`, 202}, {"effect", `{"effect":"invalid"}`, 400}, {"play", `{"kind":"hourly","count":13}`, 400}, {"strike", `{"note":"G#4","velocity":128}`, 400}, {"stop", "null", 400}, {"stop", `{} {}`, 400}, {"signal", `{"local_time":"2026-12-25T18:00:00-05:00"}`, 202},
	} {
		r, err := client.Post(server.URL+api+tc.path, "application/json", strings.NewReader(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != tc.want {
			t.Fatalf("%v: %d", tc, r.StatusCode)
		}
	}
	for scanner.Scan() {
		if scanner.Text() == "event: signal" {
			if scanner.Scan() && strings.Contains(scanner.Text(), "18:00:00-05:00") {
				return
			}
			break
		}
	}
	t.Fatal("no time signal")
}
