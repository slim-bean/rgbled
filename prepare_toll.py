"""Render the isolated Colossus pad on the desktop, not the hourly show."""
import argparse
from pathlib import Path
import subprocess
import tempfile

import numpy as np

from prepare_audio import MAIN_GAIN, RATE, SUB_GAIN, read, write


def render(engine, output):
    output.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=output) as tmp:
        source = Path(tmp) / 'source.wav'
        recipe = Path(__file__).resolve().parent / 'assets' / 'colossus.bell'
        subprocess.run([engine, 'render', source, '--patch', recipe, '--seconds', '14',
                        '--engine', 'auto'], check=True)
        mono = read(source, 2).mean(axis=1)
        if len(mono) != 14 * RATE:
            raise ValueError('expected exactly 14 seconds')
        # Same last-second fade as audition D. Leave 1 dB of extra headroom.
        mono[-RATE:] *= np.cos(np.linspace(0, np.pi / 2, RATE))**2
        mono *= 10**(-1 / 20)
        # Bellfoundry tree adapter: two cascaded 120 Hz low-pass sections.
        # Use the natural hum; no synthesized sub-octave or wake-up delay.
        alpha = 1 - np.exp(-2 * np.pi * 120 / RATE)
        low = bass = 0.
        sub = np.empty_like(mono)
        for i, sample in enumerate(mono):
            low += alpha * (sample - low)
            bass += alpha * (low - bass)
            sub[i] = bass
        pcm = np.rint(np.column_stack((sub * SUB_GAIN, mono * MAIN_GAIN)))
        peaks = np.abs(pcm).max(axis=0)
        if not (0 < peaks[0] <= 226 and 0 < peaks[1] <= 6000):
            raise ValueError(f'unsafe or missing sub/main output: {peaks}')
        target = Path(tmp) / 'toll.wav'
        write(target, pcm)
        target.replace(output / target.name)
        print('Colossus sub/main peaks:', peaks)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('output', type=Path)
    parser.add_argument('--engine', default='bellfoundry')
    args = parser.parse_args()
    render(args.engine, args.output)
