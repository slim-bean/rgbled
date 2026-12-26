package main

import (
	"context"
	"log"
	"math/rand"
	"os"
	"os/signal"
	"syscall"
	"time"

	led "github.com/aggronerd/rpio-apa102"
	"github.com/stianeikeland/go-rpio/v4"
	"rgbled/pkg/pattern"
)

const ledCount = 180

var random = rand.New(rand.NewSource(time.Now().UnixNano()))

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	defer cancel()
	sim := os.Getenv("RGBLED_SIMULATE") == "1"
	mode := os.Getenv("RGBLED_TEST")
	out := output{func([]led.LED) {}, func(bool) {}, func([]led.LED) {}}
	if !sim {
		if err := rpio.Open(); err != nil {
			log.Fatal(err)
		}
		defer rpio.Close()
		star := rpio.Pin(17)
		star.Mode(rpio.Output)
		if mode != "once" && mode != "temple" {
			star.Low()
		}
		controller := led.NewLEDController(rpio.Spi0)
		out = output{controller.Write, func(on bool) {
			if on {
				star.High()
			} else {
				star.Low()
			}
		}, func(frame []led.LED) { pattern.NewYear{}.Display(controller, frame) }}
		defer func() { controller.Write(make([]led.LED, ledCount)); controller.Finish() }()
	}
	remote := newRemote()
	s := newShow(remote, out, configuredClock(), sim)
	if mode == "once" || mode == "1" {
		s.preview(ctx, "hourly")
		if mode == "once" {
			return
		}
		s.Lights = false // reapply the star relay schedule after the test
	} else if mode == "temple" {
		s.preview(ctx, "temple")
		return
	}
	if addr := os.Getenv("RGBLED_HTTP"); addr != "" {
		if err := remote.serve(ctx, addr, os.Getenv("RGBLED_LAN"), os.Getenv("RGBLED_HOST"), os.Getenv("RGBLED_PROXY_IP"), os.Getenv("RGBLED_PROXY_HOST")); err != nil {
			log.Printf("remote unavailable: %v", err)
		}
	}
	s.run(ctx)
}
