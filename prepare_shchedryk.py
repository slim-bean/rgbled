"""Evergreen · Shchedryk, 1922 Edition. Host-side Bellfoundry renderer.

Leontovych, Shchedryk IML 1, original Ukrainian mixed chorus (1919,
Kyiv 1921). Our own reading of that public-domain score as heard on the
Ukrainian National Choir's 1922 Brunswick disc, not a critical edition.
Phrase landmarks and dynamics measured from the public-domain transfer:
https://commons.wikimedia.org/wiki/File:Shchedryk%27s_%22Carol_of_the_Bells%22_%281922%29.oga
Inner parts, rearticulation and dynamics adapted for struck bells. No samples.
"""
import argparse
import json
from pathlib import Path
import subprocess
import tempfile

import numpy as np

from prepare_audio import RATE, read
from prepare_shows import ASSETS, save
from prepare_toll import compress, lowpass

# Four-bar boundaries in the historical performance, then the slow close.
# Drop the surface noise before the entrance; keep 250 ms for the display.
MARKS = np.array([1.18, 5, 8.78, 12.45, 16.2, 19.98, 23.8, 27.63, 31.45,
                  35.28, 39.18, 43.06, 46.76, 50.56, 54.51, 58.43, 62.1,
                  65.5, 68.92, 70.1]) - .93
# Relative phrase levels, not recording gain. The two arches peak in bar 21.
LEVEL = [38, 48, 64, 72, 86, 110, 72, 54, 35, 60, 74, 79, 91, 110, 74, 53, 44, 59, 71, 78]
# Bass through soprano. Distinct shells even where voices cross in unison.
PARTS = [('colossus', 1849, .66, 300), ('mellow', 2017, .62, 340),
         ('mellow', 2013, .51, 435), ('mellow', 2021, .45, 640)]


def score():
    events = []

    def hit(part, phrase, bar, eighth, pitch, accent=1):
        position = phrase + (bar + eighth / 6) / 4
        t = np.interp(position, range(len(MARKS)), MARKS)
        level = np.interp(position, range(len(LEVEL)), LEVEL)
        events.append((round(t * 1000), part, pitch, round(level * accent)))

    def figure(part, phrase, bar, pitches, strength=1):
        for step, note, accent in zip((0, 2, 3, 4), pitches, (1, .78, .83, .91)):
            hit(part, phrase, bar, step, note, accent * strength)

    motif = (70, 69, 70, 67)
    for verse in (0, 8):
        for bar in range(4):
            # Staggered entrances, including the descending alto line.
            for phrase in range(5):
                figure(3, verse+phrase, bar, motif)
            for phrase in (1, 2):
                hit(2, verse+phrase, bar, 0, (67, 65, 63, 62)[bar])
            hit(1, verse+2, bar, 0, (63, 62, 60, 55)[bar])
            # The pedal comes in below the answering voices. Let long notes
            # ring rather than retriggering every syllable of the text.
            for phrase in (3, 4):
                hit(0, verse+phrase, bar, 0, 43)
                hit(1, verse+phrase, bar, 0, (60, 62, 60, 62)[bar] if phrase == 3 else 62)
            hit(2, verse+3, bar, 0, (63, 62, 63, 62)[bar])
            hit(2, verse+4, bar, 0, (74, 76, 77, 79)[bar], 1.08)
            # Hand the ostinato down to the altos under the high response.
            for phrase in (5, 6):
                figure(2, verse+phrase, bar, motif, .76)
                hit(1, verse+phrase, bar, 0, 62 if phrase == 6 else (62, 62, 60, 62)[bar])
                hit(0, verse+phrase, bar, 0, 50 if phrase == 6 else 43)
            response = [(79, 79, 77, 75), (74, 74, 72, 70),
                        (75, 75, 74, 72), (70, 70, 69, 67)]
            figure(3, verse+5, bar, response[bar], 1.1)
            run = (77, 76, 77, 79, 81, 82) if bar % 2 == 0 else (77, 77, 76, 77, 79)
            for step, note in enumerate(run):
                hit(3, verse+6, bar, step, note, 1 if step % 2 == 0 else .89)
            figure(3, verse+7, bar, motif)
            hit(2, verse+7, bar, 0, 62)
            hit(1, verse+7, bar, 0, (55, 60, 53, 55)[bar])
            hit(0, verse+7, bar, 0, 43, .75)
    for bar in range(4):
        figure(3, 16, bar, motif, .85)
    for phrase, chord in enumerate([(43, 55, 62, 67), (43, 55, 70, 74),
                                   (50, 54, 69, 72), (43, 55, 70, 74)], 16):
        for part, pitch in enumerate(chord):
            if part < 3 or phrase != 16:
                hit(part, phrase, 0, 0, pitch)
    return sorted(events)


def render(engine, out, tmp):
    events = score()
    frames = (events[-1][0] + 8000) * (RATE // 1000)
    mix = np.zeros((frames, 2))
    for part, (patch, seed, decay, rms) in enumerate(PARTS):
        hits = [(ms, n, v) for ms, voice, n, v in events if voice == part]
        path = tmp / 'part.score'
        with path.open('w') as f:
            for n in sorted({n for _, n, _ in hits}):
                print('bell', n, 440 * 2**((n-69)/12), file=f)
            for ms, n, v in hits:
                print('hit', n, f'{ms/1000:.3f}:{.028*v:.4f}', file=f)
        src = tmp / 'part.wav'
        subprocess.run([engine, 'render', src, '--score', path, '--patch', ASSETS / (patch+'.bell'),
                        '--seed', str(seed), '--decay', str(decay), '--space', 'tower',
                        '--gain', '-16', '--seconds', str(frames/RATE)], check=True)
        stem = read(src, 2).mean(axis=1)
        mix[:, 1] += stem * (rms / stem.std())
        if part == 0:
            bass = lowpass(stem)
            mix[:, 0] = bass * (38 / bass.std())
    mix[:, 0] = compress(mix[:, 0], 210)
    mix[:, 1] = compress(mix[:, 1], 5600)
    mix[-2*RATE:] *= np.cos(np.linspace(0, np.pi/2, 2*RATE))[:, None]**2
    save(out / 'shchedryk.wav', mix)
    # Light by voice, not pitch: a crossing part keeps its own color.
    cues = [[ms, part, level] for ms, part, _, level in events]
    (out / 'shchedryk.json').write_text(json.dumps(cues, separators=(',', ':')) + '\n')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('output', type=Path)
    parser.add_argument('--engine', default='bellfoundry')
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as folder:
        render(args.engine, args.output, Path(folder))
