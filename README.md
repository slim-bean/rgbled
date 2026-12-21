This is a simple project I made to take some Adafruit Dotstar LED's I had lying around and turn them into entertaining lights on our Christmas tree.a

There is nothing particularly elegant about this code, this was just meant to be a quick and dirty project to make some fun patterns.a

I was running it on a Raspberry Pi Zero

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

Build with the command above, not `make build` (which also deploys and restarts the lights without audio settings). Run `python3 prepare_audio.py /tmp/tree-mix` on the build host (Python 3.8+). Copy the binary and the resulting `tree-mix/` directory to the Pi. Install `alsa-utils` for `aplay`. Check local time with `date`.

The PCM5102A is wired left to the powered sub (−36 dB), right to the speaker amp (−18 dB). Use the rendered files, not the full-level `wav/` masters, which have opposite channel order. Start at low volume with the sub awake. The second comparison strike adds bass.

```sh
aplay -L
DEV='plughw:CARD=sndrpihifiberry,DEV=0'
aplay -D "$DEV" tree-mix/compare.wav
# Stop the old LED service before running this:
sudo env RGBLED_WAV="$PWD/tree-mix" RGBLED_PCM="$DEV" RGBLED_TEST=once ./rgbled
```

`once` plays the melody and three tolls, then exits. Restart the old LED service afterward. `RGBLED_TEST=1` continues normal operation after the test. For regular service set `RGBLED_WAV` to the absolute audio directory and `RGBLED_PCM` to the device, omitting `RGBLED_TEST`. Unset `RGBLED_WAV` for lights only.

From 7 am through 10 pm inclusive, local time, the melody starts 20 seconds before the hour so the first toll lands on the hour. Four groups of 45 LEDs follow the melody; the whole string pulses gold for each toll. If the lights lead the audio by 60 ms, set `RGBLED_DELAY=60ms` to compensate. `cues.csv` lists the recording timings.