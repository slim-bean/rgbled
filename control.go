package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var web embed.FS

const api = "/api/v1/"

type effectInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type performance struct {
	Kind   string `json:"kind"`
	Count  int    `json:"count"`
	Start  int64  `json:"start_ms"`
	Strike int64  `json:"strike_ms"`
	Source string `json:"source"`
}
type state struct {
	Now      int64          `json:"now_ms"`
	Local    string         `json:"local_time"`
	NewYear  int64          `json:"new_year_ms,omitempty"`
	Effects  []effectInfo   `json:"effects"`
	Effect   string         `json:"effect"`
	Hold     string         `json:"hold"`
	Until    int64          `json:"until_ms"`
	Lights   bool           `json:"lights"`
	SubDB    int            `json:"sub_db"`
	SATB     bool           `json:"satb"`
	Concerts map[string]int `json:"concerts,omitempty"` // Available manual selections, seconds.
	Gongs    bool           `json:"gongs"`
	Playing  *performance   `json:"playing"`
	Pending  *performance   `json:"pending"`
	Next     *performance   `json:"next"`
	Hour     *performance   `json:"next_hourly"`
	Error    string         `json:"error"`
}
type action struct {
	Op       string `json:"-"`
	Effect   string `json:"effect,omitempty"`
	Seconds  int    `json:"seconds,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Count    int    `json:"count,omitempty"`
	Delay    int    `json:"delay_ms,omitempty"`
	Note     string `json:"note,omitempty"`
	Velocity *int   `json:"velocity,omitempty"`
	SubDB    *int   `json:"sub_db,omitempty"`
	Local    string `json:"local_time,omitempty"`
}
type request struct {
	action
	reply chan int
	ctx   context.Context
}

// The display loop is the sole command consumer. A slow SSE reader must never
// stall SPI or audio: disconnect it and let EventSource reconnect for a snapshot.
type remote struct {
	proxyHost string
	proxyNet  netip.Prefix
	commands  chan request
	mu        sync.Mutex
	snapshot  []byte
	listeners map[chan []byte]bool
}

func newRemote() *remote {
	return &remote{commands: make(chan request, 16), listeners: make(map[chan []byte]bool)}
}
func (r *remote) publish(name string, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		log.Print(err)
		return
	}
	msg := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", name, data))
	r.mu.Lock()
	defer r.mu.Unlock()
	if name == "state" {
		r.snapshot = data
	}
	for ch, preview := range r.listeners {
		if name == "pixels" && !preview {
			continue
		}
		select {
		case ch <- msg:
		default:
			delete(r.listeners, ch)
			close(ch)
		}
	}
}
func (r *remote) watching() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, preview := range r.listeners {
		if preview {
			return true
		}
	}
	return false
}
func (r *remote) events(w http.ResponseWriter, req *http.Request) {
	ch := make(chan []byte, 16)
	r.mu.Lock()
	if len(r.listeners) >= 12 {
		r.mu.Unlock()
		http.Error(w, "subscriber limit", 503)
		return
	}
	r.listeners[ch] = req.URL.Query().Get("pixels") == "1"
	if r.snapshot != nil {
		ch <- []byte(fmt.Sprintf("event: state\ndata: %s\n\n", r.snapshot))
	}
	r.mu.Unlock()
	defer func() { r.mu.Lock(); delete(r.listeners, ch); r.mu.Unlock() }()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	rc := http.NewResponseController(w)
	for {
		select {
		case <-req.Context().Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			rc.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if _, err := w.Write(msg); err != nil {
				return
			}
			if rc.Flush() != nil {
				return
			}
		}
	}
}
func (r *remote) post(w http.ResponseWriter, req *http.Request) {
	typ, _, _ := mime.ParseMediaType(req.Header.Get("Content-Type"))
	if typ != "application/json" {
		http.Error(w, "use application/json", 415)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, req.Body, 1024))
	if err != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	var a action
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) || d.Decode(&a) != nil || d.Decode(new(any)) != io.EOF {
		http.Error(w, "invalid JSON", 400)
		return
	}
	a.Op = req.PathValue("op")
	ctx, cancel := context.WithTimeout(req.Context(), 500*time.Millisecond)
	defer cancel()
	q := request{a, make(chan int, 1), ctx}
	select {
	case r.commands <- q:
	default:
		http.Error(w, "queue full", 429)
		return
	}
	select {
	case status := <-q.reply:
		if status != 202 {
			http.Error(w, http.StatusText(status), status)
			return
		}
		w.WriteHeader(status)
	case <-ctx.Done():
		http.Error(w, "display unavailable", 503)
	}
}
func (r *remote) handler(lan netip.Prefix, host string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, q *http.Request) {
		data, _ := web.ReadFile("web/index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(data)
	})
	mux.Handle("GET /web/", http.FileServer(http.FS(web)))
	mux.HandleFunc("GET "+api+"state", func(w http.ResponseWriter, q *http.Request) {
		r.mu.Lock()
		s := r.snapshot
		r.mu.Unlock()
		if s == nil {
			http.Error(w, "starting", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(s)
	})
	mux.HandleFunc("GET "+api+"events", r.events)
	mux.HandleFunc("POST "+api+"{op}", r.post)
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		peer, _, _ := net.SplitHostPort(q.RemoteAddr)
		ip, _ := netip.ParseAddr(peer)
		h, _, err := net.SplitHostPort(q.Host)
		if err != nil {
			h = q.Host
		}
		addr, _ := netip.ParseAddr(h)
		allowed := ip.IsLoopback() || lan.Contains(ip)
		validHost := h == "localhost" || addr.IsLoopback() || lan.Contains(addr) || (host != "" && strings.EqualFold(h, host))
		scheme := "http"
		forwarded := q.Header.Values("X-Forwarded-For")
		if r.proxyNet.Contains(ip) && strings.EqualFold(h, r.proxyHost) {
			// Trust only the last hop added by this proxy. Kubernetes may
			// masquerade the client as a private cluster IP, so the proxy
			// itself must restrict ingress to the home network.
			if len(forwarded) != 0 {
				chain := forwarded[len(forwarded)-1]
				client, err := netip.ParseAddr(strings.TrimSpace(chain[strings.LastIndexByte(chain, ',')+1:]))
				scheme = q.Header.Get("X-Forwarded-Proto")
				validHost = err == nil && client.Unmap().IsPrivate() && (scheme == "http" || scheme == "https")
			}
		} else if len(forwarded) != 0 || q.Header.Get("Forwarded") != "" {
			validHost = false
		}
		if !allowed || !validHost {
			http.Error(w, "private network only", 403)
			return
		}
		if origin := q.Header.Get("Origin"); origin != "" && !strings.EqualFold(origin, scheme+"://"+q.Host) {
			http.Error(w, "origin rejected", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, q)
	})
}
func (r *remote) serve(ctx context.Context, addr, network, host, proxyIP, proxyHost string) error {
	var lan netip.Prefix
	if network != "" {
		var err error
		lan, err = netip.ParsePrefix(network)
		if err != nil || !lan.Addr().Is4() || !lan.Masked().Addr().IsPrivate() || lan.Bits() < 16 {
			return fmt.Errorf("invalid private RGBLED_LAN %q", network)
		}
	}
	if proxyIP != "" || proxyHost != "" {
		// Preserve the original single-address configuration as a /32.
		if !strings.Contains(proxyIP, "/") {
			proxyIP += "/32"
		}
		prefix, err := netip.ParsePrefix(proxyIP)
		if err != nil || prefix.Bits() < lan.Bits() || !lan.Contains(prefix.Addr()) || proxyHost == "" {
			return fmt.Errorf("invalid proxy IP, subnet or host")
		}
		r.proxyNet, r.proxyHost = prefix.Masked(), proxyHost
	}
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: r.handler(lan, host), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 6 * time.Second, WriteTimeout: 8 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 8192}
	go func() { <-ctx.Done(); srv.Close() }()
	go func() {
		if err := srv.Serve(ln); err != http.ErrServerClosed {
			log.Print(err)
		}
	}()
	log.Printf("tree remote: %s", ln.Addr())
	return nil
}
