# Christmas tree lights

A Raspberry Pi Zero W drives 180 Adafruit DotStars wrapped in a spiral around the tree trunk, a relay for the star, and optional hourly Westminster chimes and a half-hour temple bell.

## Animation guide

Only the eight spiral scenes are in the rotation. Each plays once per 100-second shuffle, without back-to-back repeats. The original chases, Collide and Breath are still in `pkg/pattern/pattern.go` but disabled. The New Year's countdown is separate. The first LED is at the bottom of the diagrams. Colors are illustrative; the outer tree lights aren't shown.

![Eight time plots of the spiral animations](docs/spiral.png)

| Scene | What to watch for |
|---|---|
| Northern Lights | Green and violet curtains drifting through one another |
| First Snow | Icy trails gathering and spreading out over deep blue |
| Peppermint | Curving red and cream bands with narrow green stripes |
| Hearth | Orange flicker and rising embers |
| Starburst | Four gold fuses opening into different colored sparks |
| Fireflies | Little gold lights pulsing independently against evergreen |
| Solstice | Blue and gold comets crossing with a violet ripple |
| Stained Glass | Jewel tones with moving white glints |

To add a scene, register it in `pkg/pattern/spiral.go`. The painter takes a position along the wire (0 to 1) and elapsed seconds, and returns RGB intensities (0 to 1). The shared renderer handles fades, 30 fps pacing and chime interruptions. Run `go test ./...` and `go test -bench=Spiral -benchmem ./pkg/pattern` to check the changes.

## Build for Raspberry Pi Zero

```
GOARM=6 GOARCH=arm GOOS=linux go build -o rgbled .
```

I used a 74HCT245 level shifter/driver to convert from the Pi's 3.3V output to the LED's 5V

## Deployed Pi Zero W

`rgbled.service` uses `deploy/bells.conf` installed as `/etc/systemd/system/rgbled.service.d/bells.conf`. The tested release is `/opt/rgbled/bells-v1/` (`rgbled` and rendered `wav/`). The base unit still points at `/home/pi/rgbled`, the 180-LED lights-only fallback. Do not use `make build` on this setup: it overwrites that fallback and launches another process outside systemd.

To revert to lights only on the Pi:

```sh
sudo mv /etc/systemd/system/rgbled.service.d/bells.conf /etc/systemd/system/rgbled.service.d/bells.conf.disabled
sudo systemctl daemon-reload
sudo systemctl restart rgbled
```

To re-enable, reverse the rename and repeat the last two commands.

## Optional hourly bells

Build with the command above, not `make build` (which also deploys and restarts the lights without audio settings). Run `python3 prepare_audio.py /tmp/tree-mix` on the build host (Python 3.8+, NumPy and the `rubberband` CLI with the R3 engine). Copy the binary and the resulting `tree-mix/` directory to the Pi. Install `alsa-utils` for `aplay`. Check local time with `date`.

The PCM5102A is wired left to the powered sub (−36 dB), right to the speaker amp (−12 dB). Use the rendered files, not the full-level `wav/` masters, which have opposite channel order. Start at low volume with the sub awake. The second comparison strike adds bass.

```sh
aplay -L
DEV='plughw:CARD=sndrpihifiberry,DEV=0'
aplay -D "$DEV" tree-mix/compare.wav
# Stop the old LED service before running this:
sudo env RGBLED_WAV="$PWD/tree-mix" RGBLED_PCM="$DEV" RGBLED_TEST=once ./rgbled
```

`once` plays the melody and three tolls, then exits. Use `RGBLED_TEST=temple` instead to preview the violet wave and single temple strike. Restart the old LED service afterward. `RGBLED_TEST=1` continues normal operation after the test. For regular service set `RGBLED_WAV` to the absolute audio directory and `RGBLED_PCM` to the device, omitting `RGBLED_TEST`. Unset `RGBLED_WAV` for lights only.

At half past each hour from 7:30 am through 9:30 pm, a single bonshō sounds. `wav/bonsho.wav` is already mixed for the Pi and copied as-is. Its three-second lead includes the sub wake pulse. At the strike a violet wave expands from the center of the spiral over 2.4 seconds. The afterglow follows the bell's 0.34 Hz beating and fades out over the 28-second decay.

The hourly mix keeps the original melody and bass reinforcement. The speaker track crossfades over 35 ms into octave-lower tolls at 20 s. A 750 ms, 200 Hz sub-only wake pulse (−46 dBFS peak, 75 ms fades) starts at 250 ms, just behind the first melody note. No lead time is added. The comparison file doesn't include the pulse or pitch shift.

From 7 am through 10 pm inclusive, local time, the melody starts 20 seconds before the hour so the first toll lands on the hour. Four groups of 45 LEDs follow the melody; the whole string pulses gold for each toll. If the lights lead the audio by 60 ms, set `RGBLED_DELAY=60ms` to compensate. `cues.csv` lists the recording timings.