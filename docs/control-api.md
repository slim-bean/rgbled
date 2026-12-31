# Tree remote · v1

Base URL on the shared Pi: `http://127.0.0.1:8080/api/v1`. On the trusted home LAN replace `127.0.0.1` with `rgbled.edjusted.com`. HTTP/1.1, JSON, keep-alive. No BLE or GPIO ownership required. No credentials required for loopback or configured LAN clients. Anyone on the allowed subnet can control playback. HTTP is cleartext; use only on trusted networks, never forward this port to the Internet. No cross-origin browser access. The configured home reverse proxy also serves `https://tree.edjusted.com/api/v1` with the same API, including SSE. Keep the proxy internal: the server sees the proxy's private upstream hop rather than the original client.

The [Python example](../examples/tree_remote.py) has no dependencies. Run `python3 examples/tree_remote.py listen` for a read-only subscriber, or `python3 examples/tree_remote.py E4 --velocity 80` to ring one note. HTTP and event handlers live in `control.go`; the single display/audio owner in `show.go` serializes commands.

## Buttons

```sh
curl -H 'Content-Type: application/json' -d '{"note":"E4","velocity":96}' http://127.0.0.1:8080/api/v1/strike
```

`POST /sub` with `{"sub_db":-33}` adjusts the **manual Hour toll and gong** subwoofer level, including active tails. Integer −48 to −30 dB; −33 is the startup and Reset value. The Bellfoundry shows are rendered separately at −33 dB. Shared by all remotes and physical strikes; read `sub_db` from state or SSE. No change to the main speaker, scheduled recordings or other performances. The setting is a nominal digital gain, not a measured acoustic level. Increase one step at a time.

`POST /strike` once on press (no release). Four melody pads in ascending order: `B3`, `E4`, `F#4`, `G#4` (MIDI 59, 64, 66, 68; send the **string**, not the MIDI number). Optional integer `velocity` 1–127 defaults to 96; 127 is full calibrated level. A momentary switch with ~25 ms debounce is sufficient. For dynamics, map a sensor's peak to velocity; do not connect a raw piezo directly to a GPIO. For the fifth pad send `{"note":"TOLL","velocity":127}` to `/strike` for one full-level deep hourly strike with sub and whole-tree gold lighting. It skips the intro and wake pulse; the sub may need to wake on the first hit. For the sixth pad, `{"note":"AIRHORN","velocity":96}` triggers one DJ airhorn sample (main speaker only; tap again to restart) with synchronized color sweeps. With `gongs:true` in state, the three additional stereo pads are `GONG` (Temple), `TAMTAM` and `RISING`. They ring for 18 seconds without a wake delay. All pads share four overlapping voices; oldest voice slot is replaced. The four melody notes play on the main speaker only. The server rejects repeats of the same note within 25 ms. Start with normally-open switches to ground, internal pull-ups and one GPIO per switch on the controller. The button client should debounce locally, reconnect on error and ignore release. No Note Off required. Use persistent HTTP (60 s idle timeout), no retries for missed strikes. No external clock required.

## Controls

POST with `Content-Type: application/json`. `202` accepted, `400` invalid, `409` busy (scheduled shows take priority), `429` too fast, `503` unavailable. Don't replay stale commands.

- `/effect` `{"effect":"aurora","seconds":600}`. ID from state; 1–86400 seconds, 0/omitted until changed. `{"effect":"shuffle"}` resumes rotation. Holds survive chimes but not restart. The overnight lights-off schedule still applies.
- Optional manual concert selections: `concerts` in state maps available IDs (`virtuoso`, `chaos`, `mars`, `mountain`, `bach`, `prelude`, `kyiv`) to recording lengths in seconds. POST `/play` e.g. `{"kind":"mars"}`; same delay and collision rules as carols. Uninstalled selections return 503. Each local `wav/ID.json` contains `seconds` and sorted `notes` tuples `[ms, voice 0–3, velocity 1–127]` alongside matching `ID.wav` (canonical 48 kHz 16-bit stereo PCM, tree-calibrated, not a desktop stereo mix). Restart to discover pairs. For Flight of the Bumblebee only, use strictly increasing melody onsets and sounding MIDI pitch instead of voice (`virtuoso` 39–86, `chaos` 30–77). The first cue sets `strike_ms` timing.
- `/play` `{"kind":"hourly","count":3}` (1–12), `{"kind":"temple"}`, `{"kind":"carol"}`, `{"kind":"cathedral"}` or `{"kind":"shchedryk"}`. When state reports `satb:true`, `{"kind":"satb"}` plays the optional local SATB edition (75 s, first note +250 ms); otherwise it returns 503. All carols are manual only. The original lasts 75.25 s (first note +200 ms); Cathedral Edition lasts 104 s and Shchedryk 1922 Edition lasts 77.17 s (both +250 ms). Each returns 409 if its duration plus 1 s margin would overlap the next scheduled start. Retry after the scheduled show; it does not queue automatically. Optional `delay_ms` 0–120000, e.g. 60000 for BLE upload lead. Delay targets **file start**, not first toll.
- `/stop` `{}` cancels pending/active audio including live voices, not future scheduled shows.

## New Year's Eve (tree local time)

Use `GET /api/v1/events`. At 23:55, 23:56, 23:57, 23:58, 23:59 and 00:00 the tree automatically sends `signal` with `minutes_to_midnight` = 5, 4, 3, 2, 1, 0. Distinguish these from manual previews by `source`. Example:

```text
event: signal
data: {"source":"newyear","minutes_to_midnight":1,"local_time":"2026-12-31T23:59:00-05:00","at_ms":1798779540000,"midnight_ms":1798779600000}
```

`at_ms` is the exact minute boundary, not packet arrival. Deduplicate on `at_ms`. For a live seconds display, use `max(0, ceil((midnight_ms - now_ms)/1000))` with the synchronized Pi clock. Zero is a valid cue. No replay: from 23:00 until 01:00, `state.new_year_ms` carries the same midnight target for advance staging and recovery. Time signals are independent of playback and Stop.

The extra 23:00 Westminster uses `hourly`. Midnight is schedule-only `kind:newyear`, `count:12`, `start_ms` = 23:58:57, `strike_ms` = midnight. Look in `next` then `playing`, **not** `next_hourly` (reserved for Westminster). No intro melody. Twelve strikes 4500 ms apart; file ends 00:01:03.500.

## Pixel64 and clock subscribers

`GET /state` or `curl -N http://127.0.0.1:8080/api/v1/events`. Server-sent events, JSON on each `data:` line. Named `state` on connect, on changes and once per second; `strike` for live pads (`note`, `velocity`, `at_ms`). Reconnect on EOF; no replay. Times are integer Unix milliseconds. Use `local_time` (RFC3339 with offset) for time of day. Never schedule BLE from packet arrival times.

```json
{"now_ms":1798203600000,"local_time":"2026-12-25T08:00:00-05:00","next":{"kind":"temple","count":1,"start_ms":1798205397000,"strike_ms":1798205400000,"source":"schedule"},"next_hourly":{"kind":"hourly","count":9,"start_ms":1798207180000,"strike_ms":1798207200000,"source":"schedule"},"pending":null,"playing":null}
```

State also includes `effects` (id/name), `effect` (current ID), `hold` (ID or empty), `until_ms` (0 if indefinite or shuffled), `lights` (bool), `error` (last playback failure). `next` and `next_hourly` describe future scheduled starts. `pending` is a delayed manual show, `playing` is the active show; same fields, `source` is `manual` or `schedule`. Deduplicate by source/kind/start_ms. If pending disappears without playback, cancel preparation. Treat an immediate manual start as best effort: if a BLE upload cannot finish, skip it rather than play late. Retain Pixel64's measured display offset and standalone clock fallback. The tree does not control the BLE connection.

Hourly first toll = start + 20000 ms, then every 4500 ms. Intro cue offsets are in `cues.csv`. Temple strike = start + 3000 ms. `GET /events?pixels=1` additionally emits `pixels` events (~7 Hz, JSON base64 of 180 packed RGB triples in wire order, before brightness). Omit for clocks/buttons. No changes to system time; for a synthetic time-of-day preview use `POST /signal` `{"local_time":"2026-12-25T18:00:00-05:00"}`. Emits one named `signal` SSE event with `local_time` and `at_ms` (real send time); subscribers decide whether/how long to display it. Does not play audio or alter scheduled events.
