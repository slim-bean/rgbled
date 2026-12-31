# Christmas tree lights

A Raspberry Pi Zero W drives 180 Adafruit DotStars wrapped in a spiral around the tree trunk, a relay for the star, and optional hourly Westminster chimes and a half-hour temple bell.

## Evergreen · phone remote

Open `https://tree.edjusted.com/` on home Wi-Fi (or `http://rgbled.edjusted.com:8080/` directly). No username or password is required. Anyone on the configured LAN can operate the lights and audio. The picture is driven by live RGB frames, not a camera. Tap a tile after choosing a hold duration; **Shuffle** releases it. **Bells** has four melody pads, a deep **Hour toll** pad, a **DJ airhorn** pad, three optional gongs, velocity, manual performances and an optional 60-second lead for listeners. **Clock** broadcasts a time of day without changing the system clock. All tabs control the same tree.

For physical button and Pixel64 integrations see the [v1 wire protocol](docs/control-api.md). The event stream is a publisher, not a BLE driver. Pixel64 must subscribe to react to manual signals. Scheduled chimes take priority over live play; the New Year's countdown owns the display exclusively during its finale. The four melody pads use separate 12-second Bellfoundry strikes on the main speaker only. If the optional bank is missing or invalid, all four revert to the original short E4 from `wav/03.wav`, resampled at startup. The fifth pad plays the isolated 14-second Colossus `toll.wav`, including its subwoofer channel and a whole-tree gold flash. If absent, the last 14 seconds of the rendered `01.wav` are used instead. It skips the melody and wake-up pulse for immediate response, so a sleeping sub may miss the first attack. The manual DJ airhorn uses the main speaker only. Repeated taps restart the blast. For a custom recording, run `python3 prepare_airhorn.py input.mp3 /tmp/airhorn.s16le` on the host (FFmpeg and NumPy), copy the resulting file into the Pi's `RGBLED_WAV` directory and restart `rgbled`. The pink and orange sweeps follow the recording's energy. Keep this local asset when replacing the audio directory; it isn't in Git. Without it the synth plays two short blasts and a longer one.

Pad audio plays from memory on the Pi; Wi-Fi carries commands, not audio. ALSA clocks the mixer through a one-page pipe. The player requests an 80 ms buffer, 10 ms periods and a 60 ms prefill. This trades some response time on overlapping taps for scheduling headroom. Only simulation and the silent `null` device need a software timer.

Local development, no hardware, sound or LAN access required (Go 1.22+):

```sh
RGBLED_SIMULATE=1 RGBLED_HTTP=127.0.0.1:8080 go run .
# Open http://127.0.0.1:8080/ and use the local API.
```

HTTP is off unless `RGBLED_HTTP` is set. For LAN use, adapt `deploy/remote.conf` (trusted IPv4 CIDR and DNS name). Install the drop-in alongside `bells.conf`, `sudo systemctl daemon-reload` and `sudo systemctl restart rgbled`. To turn off only the remote, disable `remote.conf` the same way as `bells.conf` below. Do not port-forward this unauthenticated service. For an optional reverse proxy set both `RGBLED_PROXY_HOST` and `RGBLED_PROXY_IP` (a single IPv4 address or CIDR within `RGBLED_LAN`). The deployed configuration template trusts proxy nodes in `172.20.46.0/24`, not the frontend VIP. Preserve Host, set X-Forwarded-Proto, append the client to X-Forwarded-For and disable buffering on `/api/v1/events`. Restrict clients at the proxy: the Pi sees private cluster addresses, not necessarily the original IP.

## Bellfoundry · Mellow pads

Build [Bellfoundry](https://github.com/slim-bean/bellfoundry) on the desktop (tested at `09b56a5`). Use Python 3 and NumPy to render the audition C recipe in `assets/mellow.bell` at each of the four pitches, not by changing the playback speed of E4:

```sh
python3 prepare_pads.py /tmp/tree-mix --engine ../bellfoundry/build/bellfoundry --previews /tmp/pad-previews
```

Install `mellow.s16le` in `RGBLED_WAV` with mode 0644 and restart `rgbled`. The file is four concatenated mono 48 kHz signed little-endian 16-bit strikes in B3, E4, F#4, G#4 order. The first 400 ms RMS matches the original E4 before the −12 dB speaker trim. Keep this file alongside the custom airhorn when rebuilding the audio directory. The optional preview WAVs are **desktop only**, not calibrated for the Pi. Remove the bank and restart to restore the original pads. The four-voice limit, LED flashes and scheduled recordings are independent of the new samples.

## Bellfoundry · Colossus hour pad

On **Bells**, the **Subwoofer** slider adjusts manual Hour toll and gong bass, including a ringing tail. It is shared between remotes and resets to −33 dB on service restart or **Reset**. Range: −48 to −30 dB, in 1 dB steps. The pad WAV stays at −36 dB; the default adds 3 dB once. The gain follows the mixer’s overlap limiter. It does not change the main speaker or any performance recordings.

Run `python3 prepare_toll.py /tmp/tree-mix --engine ../bellfoundry/build/bellfoundry` to render `assets/colossus.bell` (Minster B1, steel, Cathedral). Install only `toll.wav` in `RGBLED_WAV` and restart `rgbled`. This is a split-channel DAC mix, not a desktop preview. The sub receives the low-passed bell plus phase-matched reinforcement at the 61.7 Hz prime and 30.9 Hz hum. The attack blends in a harder steel strike, adds 5 dB on the sub and 1.2 dB on the main speaker for 400 ms, and eases back to the original Colossus levels by 1.5 seconds. Independent look-ahead gain reduction keeps both outputs under the hardware mix limits. Without `toll.wav`, the pad uses the 01.wav tail with the show trim removed. Preserve both optional pad files and the local airhorn when refreshing scheduled recordings. The hourly shows still use `01.wav` through `12.wav`.

## Bellfoundry · three gong pads

Build Bellfoundry at `0a74eb8` or later with `cmake --build ../bellfoundry/build --target gongs`. Convert the desktop previews with `python3 prepare_gongs.py ../bellfoundry/build/previews/gongs /tmp/tree-mix`. Only install the converted `gong-temple.wav`, `gong-tam-tam.wav` and `gong-rising.wav` in `RGBLED_WAV`. Restart to load all three together. Each 18-second strike uses the shared four-voice mixer, 120 Hz subwoofer filtering and live sub trim. Temple sends amber waves outward, Tam-tam blooms inward in blue and Rising climbs in violet. None is scheduled; the half-hour Temple bell is separate.

## Carol of the Bells · manual only

Bells → Performances → Carol of the Bells plays a 75-second bell choir with register-mapped lighting. The musical source is Mykola Leontovych's public-domain Ukrainian *Shchedryk*, IML 1, Kyiv, 1921, *Vybrani khorovi tvory* ([catalogue](https://imslp.org/wiki/Carol_of_the_Bells_(Leontovych,_Mykola))). This instrumental variation uses synthesized bell timbres, not the later English adaptation or any existing recording.

`prepare_shows.py` renders 22 pitched Mellow shells with shorter sustain for rapid passages. Only the low register feeds the 120 Hz crossover. The renderer checks all 497 strikes against the embedded cues. `python3 render_carol.py /tmp/tree-mix` produces the legacy additive version. If editing the music, also copy the generated `carol.json` to `assets/carol.json` before rebuilding Go to keep the LED cues synchronized.

### Cathedral Edition · manual only

The second Play button in the same card starts a separate 1:44 orchestration of the same public-domain variation. Four registers enter in layers: wood-struck alto and soprano, felt tenor and steel-struck Colossus bass. Only the bass choir feeds the sub at the −33 dB show setting. Each choir has its own band of light, merging into a gold afterglow over the last 14 seconds.

Run `python3 prepare_cathedral.py /tmp/tree-mix --engine ../bellfoundry/build/bellfoundry` separately on the build host. Install `cathedral.wav` alongside (not instead of) `carol.wav`. Compare `/tmp/tree-mix/cathedral.json` with `assets/cathedral.json`; if the cues change, replace the embedded file and rebuild the binary with the matching audio. Preserve both performances when refreshing the audio directory.

### Shchedryk · 1922 Edition · manual only

The third button plays a new 77.17-second bell interpretation of Leontovych’s Ukrainian SATB work. It uses an independent score, not the 497-hit variation. The [1922 Ukrainian National Choir recording](https://commons.wikimedia.org/wiki/File:Shchedryk%27s_%22Carol_of_the_Bells%22_%281922%29.oga) provided the phrase timings, pitches and two dynamic peaks. Inner voices are approximate where the recording obscures them. This is not a verified note-for-note transcription. Only synthesized bells are used. Four bands of amber, gold, blue and silver follow the voices, not the pitch ranges.

Run `python3 prepare_shchedryk.py /tmp/tree-mix --engine ../bellfoundry/build/bellfoundry`. Compare the generated `shchedryk.json` with `assets/shchedryk.json` (milliseconds, voice 0–3, strength). Install `shchedryk.wav` alongside `carol.wav` and `cathedral.wav`, rebuilding with matching embedded cues if they change.

### Shchedryk · SATB Edition · local only

The fourth button appears when `satb.wav` and `satb.json` are installed together in `RGBLED_WAV` at startup. Preserve both files on refresh. This 75-second bell adaptation uses the supplied Ben Kwong SATB edition of Mykola Leontovych's Shchedryk (IMSLP #818766, revised 2022-10-30), with interpreted tempo and dynamics. Credit and [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/) apply to the local adaptation. Neither score nor rendering is included here. The JSON `notes` array contains `[milliseconds, voice (0 bass to 3 soprano), strength]` for each attack. The audio uses the same split DAC routing as the other performances.

## Concert selections · manual only

Bells → Performances lists installed selections. Preserve each local `ID.wav` / `ID.json` pair when refreshing `RGBLED_WAV`. Restart to load them. The [control API](docs/control-api.md) describes the cue format, availability and scheduling guard. These are bell reductions, not full orchestral recordings. No sheet music, local cues or concert audio are embedded.

| ID | Selection and historical source | Lighting |
| --- | --- | --- |
| `virtuoso` | Rimsky-Korsakov, Flight of the Bumblebee, A. Short-decay carillon, dry. [The Tale of Tsar Saltan, Act III](https://imslp.org/wiki/The_Tale_of_Tsar_Saltan_(opera)_(Rimsky-Korsakov,_Nikolay)), Bessel c. 1901, plate 4849 pp. 159–162 (IMSLP 29126) | Yellow comet tracing the melody |
| `chaos` | Flight of the Bumblebee, B. Same source, accelerating steel-struck Minster bells with octave doublings and cathedral acoustics | Growing swarm with amber trails |
| `mars` | Holst, Mars: opening and coda fantasia with tam-tam. Goodwin & Tabb 1921 pp. 1–6, 31 (IMSLP 1014402) and RCM MS 4558 | Descending ember bands |
| `mountain` | Grieg, In the Hall of the Mountain King. Peters plate 7190, c. 1890 pp. 12–15 (IMSLP 36764) | Accelerating green spiral turning red |
| `bach` | Bach, Little Fugue in G minor, through the first beat of bar 22. Bach-Gesellschaft vol. 38, 1891 pp. 116–117 (IMSLP 4395) | Four interwoven voices |
| `prelude` | Rachmaninoff, Prelude in C♯ minor, Lento. [Whaley, Royce c. 1909](https://archive.org/details/CSM_001681), plate 1214-5 | Expanding rose and violet pulses |
| `kyiv` | Mussorgsky, The Great Gate of Kyiv, opening. [Bessel 1886, reprinted 1918](https://hdl.handle.net/1802/13415) pp. 33–34 | Blue and gold arches |

## New Year's Eve · automatic

Pi local time, every December 31: one extra Westminster at 23:00, no extra half-hours. At 23:55 violet comets count off the minutes. The final minute has a gold fuse, gongs, ticking and ten Mellow downbeats. At midnight, twelve Mellow E2 strikes with multicolour fireworks replace the usual intro. Scenes resume after the last decay. The star relay and lights stay on until 01:00 January 1, even after a restart. See [six display signals](docs/control-api.md#new-years-eve-tree-local-time).

Run `python3 prepare_newyear.py /path/to/production-wav /tmp/newyear.wav` against the calibrated `12.wav`, `mellow.s16le`, `gong-temple.wav` and `gong-rising.wav`. Install `newyear.wav` alongside them and preserve it during refreshes. This is split-DAC audio, not a desktop stereo preview. The show seeks to wall time on late launch; without this file, lights and signals still run and the tree plays just the toll section of `12.wav`. Stop cancels the active performance but not minute signals. Test with `go test -run TestNewYear` (set `RGBLED_CHECK_NEWYEAR` to the WAV directory for ALSA `null`).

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

To add a scene, register it in `pkg/pattern/spiral.go` and add its API ID in `show.go` and colors in `web/art.js`. The painter takes a position along the wire (0 to 1) and elapsed seconds, and returns RGB intensities (0 to 1). The shared show loop handles 30 fps pacing and chime interruptions. Run `go test ./...` and `go test -bench=Spiral -benchmem ./pkg/pattern` to check the changes.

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

Build with the command above, not `make build` (which also deploys and restarts the lights without audio settings). Run `python3 prepare_shows.py /tmp/tree-mix --engine ../bellfoundry/build/bellfoundry` on the build host (Python 3, NumPy). This builds all 12 hours, `bonsho.wav`, `carol.wav`, `toll.wav` and `mellow.s16le`. Install these as readable files alongside the existing custom `airhorn.s16le` and optional `compare.wav`. Keep the previous binary and audio together for rollback. `prepare_audio.py` is the legacy renderer (requires Rubber Band R3) and supplies the optional comparison file. Install `alsa-utils` for `aplay`. Check local time with `date`.

The PCM5102A is wired left to the powered sub (−33 dB for shows, independent of the live slider), right to the speaker amp (−12 dB). Use the rendered files, not the full-level `wav/` masters, which have opposite channel order. Start at low volume with the sub awake. The second comparison strike adds bass.

```sh
aplay -L
DEV='plughw:CARD=sndrpihifiberry,DEV=0'
aplay -D "$DEV" tree-mix/compare.wav
# Stop the old LED service before running this:
sudo env RGBLED_WAV="$PWD/tree-mix" RGBLED_PCM="$DEV" RGBLED_TEST=once ./rgbled
```

`once` plays the melody and three tolls, then exits. Use `RGBLED_TEST=temple` instead to preview the violet wave and single temple strike. Restart the old LED service afterward. `RGBLED_TEST=1` continues normal operation after the test. For regular service set `RGBLED_WAV` to the absolute audio directory and `RGBLED_PCM` to the device, omitting `RGBLED_TEST`. Unset `RGBLED_WAV` for lights only.

At half past each hour from 7:30 am through 9:30 pm, a single bonshō sounds. The wood-struck 110 Hz Bellfoundry Temple shell retains the 55 Hz sub reinforcement from `wav/bonsho.wav` with the same +3 dB show trim. Its three-second lead includes the sub wake pulse. At the strike a violet wave expands from the center of the spiral over 2.4 seconds. The afterglow follows the bell's 0.34 Hz beating and fades out over the 28-second decay.

The hourly mix uses the Mellow pads for the original 16 chimes. The count is **B · Mellow** from the hour audition (`assets/mellow-hour.bell`): E2 (82.406889 Hz), bronze Carillon, wood mallet at 2.75 m/s, dry, seed 2013. This is the E2 version of melody audition C, not the gong study. Both scheduled and manual Westminster strike the same ringing shell at 20 s and every 4.5 s thereafter, with 14 s after the final strike. The speaker gain matches the previous first 400 ms RMS; the 120 Hz low-pass bass is calibrated once on the single strike, limited before applying the +3 dB show trim. The separate Hour toll pad stays on D · Colossus.

To rebuild just Westminster, run `python3 prepare_shows.py /tmp/hour-mix --engine ../bellfoundry/build/bellfoundry --hours-only` and install only `01.wav` through `12.wav`. Preserve the other recordings and their cues. A 750 ms, 200 Hz sub-only wake pulse (−46 dBFS peak, 75 ms fades) starts at 250 ms, just behind the first melody note. No lead time is added. The comparison file doesn't include the pulse or pitch shift.

From 7 am through 10 pm inclusive, local time, the melody starts 20 seconds before the hour so the first toll lands on the hour. Four groups of 45 LEDs follow the melody; the whole string pulses gold for each toll. If the lights lead the audio by 60 ms, set `RGBLED_DELAY=60ms` to compensate. `cues.csv` lists the recording timings.