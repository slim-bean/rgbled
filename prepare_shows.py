"""Build Evergreen's Bellfoundry shows in a staging directory on the desktop."""
import argparse
import csv
import json
from pathlib import Path
import subprocess
import tempfile

import numpy as np

import prepare_pads
import prepare_toll
from prepare_audio import RATE, TOLL, WAKE_START, read, wake_tone, write
from prepare_toll import compress
from render_carol import score

ROOT = Path(__file__).resolve().parent
ASSETS = ROOT / 'assets'
TRIM = 10 ** (3 / 20)  # -36 dB pad calibration -> -33 dB show bus


def save(path, mix, wake=WAKE_START):
    # Wake the amplifier at its original level, never through the musical trim.
    mix[:, 0] *= TRIM
    mix[wake:wake + len(wake_tone()), 0] = wake_tone()
    peak = np.abs(mix).max(axis=0)
    if not (0 < peak[0] <= 320 and 0 < peak[1] <= 6000):
        raise ValueError(f'{path}: invalid levels {peak}')
    write(path, mix)
    print(path.name, len(mix)/RATE, 's, peaks', peak.round(), 'RMS', mix.std(axis=0).round(1))


def hours(engine, out):
    data = np.fromfile(out / 'mellow.s16le', '<i2').reshape(4, 12 * RATE)
    pads = dict(zip((p[0] for p in prepare_pads.PITCHES), data))
    with (ROOT / 'cues.csv').open() as f:
        cues = list(csv.DictReader(f))
    melody = np.zeros(TOLL)
    for cue in cues[:16]:
        i = int(cue['ms_from_start']) * RATE // 1000
        pad = pads[cue['note']]
        melody[i:i+len(pad)] += pad[:TOLL-i]
    # Keep the hourly melody at its previous RMS. Leave a clean, isolated
    # 14-second tail in 01.wav for installations missing the optional pad.
    melody *= 660 / melody.std()
    melody[-RATE:] *= np.cos(np.linspace(0, np.pi/2, RATE))**2
    # Hour audition B: re-strike the same vibrating E2 shell, not the
    # isolated Colossus pad. Apply the audition fade only after the last hit.
    hits = []
    for n, cue in enumerate(cues[16:], 1):
        offset = int(cue['ms_from_start']) / 1000 - TOLL / RATE
        hits.extend(['--hit', str(offset)])
        raw = subprocess.check_output([engine, 'render', '-', '--patch', ASSETS / 'mellow-hour.bell',
                                       '--engine', 'auto', '--seconds', str(offset + 14), *hits])
        mono = np.frombuffer(raw, '<i2', offset=44).reshape(-1, 2).mean(axis=1)
        if len(mono) != round((offset + 14) * RATE):
            raise ValueError('unexpected hourly render length')
        mono[-RATE:] *= np.cos(np.linspace(0, np.pi/2, RATE))**2
        sub = prepare_toll.lowpass(mono)
        if n == 1:
            # Match the outgoing 400 ms speaker attack and pad bass ceiling
            # once. Never renormalize the longer series as tails build up.
            main_gain = 1748 / prepare_pads.attack(mono)
            sub_gain = 224 / np.max(np.abs(sub))
        show = np.zeros((TOLL + len(mono), 2))
        show[:TOLL, 1] = melody
        show[TOLL:, 0] = compress(sub * sub_gain, 226)
        show[TOLL:, 1] = compress(mono * main_gain, 5900)
        save(out / f'{n:02}.wav', show)


def temple(engine, out, tmp):
    # Preserve the original deep 55 Hz reinforcement under the new bronze
    # shell. The 110 Hz doublet beats in time with the violet afterglow.
    mix = read(ROOT / 'wav/bonsho.wav', 2)
    src = tmp / 'temple.wav'
    subprocess.run([engine, 'render', src, '--profile', 'temple', '--pitch', '110',
                    '--split', '.893', '--mallet', 'wood', '--modes', '2048',
                    '--space', 'cathedral', '--seconds', '28'], check=True)
    main = read(src, 2).mean(axis=1)
    main *= mix[3*RATE:4*RATE, 1].std() / main[:RATE].std()
    main[-4*RATE:] *= np.cos(np.linspace(0, np.pi/2, 4*RATE))**2
    mix[3*RATE:, 1] = main
    save(out / 'bonsho.wav', mix, 0)


def carol(engine, out, tmp):
    # The same 1921 Shchedryk variation as render_carol.py. Render two
    # registers so only the low bells feed the subwoofer crossover.
    notes = score()
    frames = round((notes[-1][0] + 8.2) * RATE)
    cues = [[round(round(t*RATE)*1000/RATE), n, round(v*100)] for t, n, v in notes]
    if cues != json.loads((ASSETS / 'carol.json').read_text()):
        raise ValueError('score differs from the embedded LED cues')
    mix = np.zeros((frames, 2))
    path = tmp / 'choir.score'
    src = tmp / 'choir.wav'
    for bass in (True, False):
        hits = [(t, n, v) for t, n, v in notes if (n < 48) == bass]
        with path.open('w') as f:
            for n in sorted({n for _, n, _ in hits}):
                print('bell', n, 440 * 2**((n-69)/12), file=f)
            for t, n, v in hits:
                print('hit', n, f'{t:.10f}:{2.75*v:.6f}', file=f)
        # Keep the wood attack, shorten sustain for the rapid repeated notes.
        subprocess.run([engine, 'render', src, '--score', path, '--patch', ASSETS / 'mellow.bell',
                        '--decay', '.62' if bass else '.43', '--space', 'tower', '--gain', '-16',
                        '--seconds', str(frames/RATE)], check=True)
        stem = read(src, 2).mean(axis=1)
        if bass:
            sub = prepare_toll.lowpass(stem)
            mix[:, 0] = sub * (38 / sub.std())
        mix[:, 1] += stem * ((410 if bass else 825) / stem.std())
    for channel, limit in enumerate((180, 5500)):
        # The last sample isn't on a millisecond boundary.
        padded = np.pad(mix[:, channel], (0, -frames % (RATE//1000)))
        mix[:, channel] = compress(padded, limit)[:frames]
    mix[-RATE:] *= np.linspace(1, 0, RATE)[:, None]
    save(out / 'carol.wav', mix)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('output', type=Path)
    parser.add_argument('--engine', default='bellfoundry')
    parser.add_argument('--hours-only', action='store_true', help='only rebuild the Mellow bank and Westminster files')
    args = parser.parse_args()
    if args.output.resolve() == ROOT / 'wav':
        parser.error('Do not overwrite the original masters')
    prepare_pads.render(args.engine, args.output, None)
    hours(args.engine, args.output)
    if args.hours_only:
        raise SystemExit(0)
    prepare_toll.render(args.engine, args.output)
    with tempfile.TemporaryDirectory() as folder:
        temple(args.engine, args.output, Path(folder))
        carol(args.engine, args.output, Path(folder))
