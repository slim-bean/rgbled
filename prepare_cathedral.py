"""Cathedral Edition: a second orchestration of the project's 1921 Shchedryk variation."""
import argparse
import json
from pathlib import Path
import subprocess
import tempfile

import numpy as np

from prepare_audio import RATE, read
from prepare_shows import ASSETS, save
from prepare_toll import compress, lowpass
from render_carol import score

# MIDI upper limit, casting, mallet, decay, seed, main-channel RMS.
# Shorter decay up high keeps the moving figures clear in the long room.
CHOIRS = [
    (48, 'colossus', 'steel', .84, 1849, 310),
    (65, 'mellow', 'felt', 1.03, 2087, 350),
    (72, 'mellow', 'wood', .92, 2013, 550),
    (128, 'mellow', 'wood', .78, 2111, 400),
]


def arrange():
    notes = score()
    # Broaden the entrance and ritardando, breathe before the second swell.
    x = np.array([0, 12, 26, 30, 50, 57, 60, 67]) / 67
    times = [.25, 18, 35, 42, 65, 74, 78, 90]
    dynamics = [.44, .77, .96, .57, 1, 1.12, .82, .38]
    for t, pitch, level in notes:
        phase = (t - notes[0][0]) / (notes[-1][0] - notes[0][0])
        ms = round(1000 * np.interp(phase, x, times))
        strength = 1.18 if ms == 90000 else np.interp(phase, x, dynamics)
        yield [ms, pitch, round(100 * level * strength)]


def render(engine, out, tmp):
    cues = list(arrange())
    frames = (cues[-1][0] + 14000) * (RATE // 1000)
    mix = np.zeros((frames, 2))
    lower = 0
    for upper, patch, mallet, decay, seed, rms in CHOIRS:
        hits = [(t, n, v) for t, n, v in cues if lower <= n < upper]
        lower = upper
        path = tmp / 'register.score'
        with path.open('w') as f:
            for n in sorted({n for _, n, _ in hits}):
                print('bell', n, 440 * 2**((n-69)/12), file=f)
            for t, n, v in hits:
                print('hit', n, f'{t/1000:.3f}:{.029*v:.4f}', file=f)
        src = tmp / 'register.wav'
        subprocess.run([engine, 'render', src, '--score', path, '--patch', ASSETS / (patch+'.bell'),
                        '--mallet', mallet, '--seed', str(seed), '--decay', str(decay),
                        '--space', 'cathedral', '--sympathy', '.18', '--gain', '-18',
                        '--seconds', str(frames/RATE)], check=True)
        stem = read(src, 2).mean(axis=1)
        mix[:, 1] += stem * (rms / stem.std())
        if patch == 'colossus':
            bass = lowpass(stem)
            mix[:, 0] = bass * (38 / bass.std())
    mix[:, 0] = compress(mix[:, 0], 210)
    mix[:, 1] = compress(mix[:, 1], 5600)
    mix[-3*RATE:] *= np.cos(np.linspace(0, np.pi/2, 3*RATE))[:, None]**2
    save(out / 'cathedral.wav', mix)
    (out / 'cathedral.json').write_text(json.dumps(cues, separators=(',', ':')) + '\n')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('output', type=Path)
    parser.add_argument('--engine', default='bellfoundry')
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as folder:
        render(args.engine, args.output, Path(folder))
