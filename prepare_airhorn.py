"""Convert a local sound effect into a calibrated, main-speaker-only pad."""
import argparse
from pathlib import Path
import subprocess

import numpy as np


RATE = 48000


def convert(path):
    raw = subprocess.check_output([
        'ffmpeg', '-v', 'error', '-nostdin', '-i', str(path), '-t', '10',
        '-vn', '-ar', str(RATE), '-ac', '1', '-f', 'f32le', 'pipe:1',
    ])
    pcm = np.frombuffer(raw, '<f4').astype(float)
    audible = np.flatnonzero(np.abs(pcm) > 0.001)
    if not len(audible) or not np.isfinite(pcm).all():
        raise ValueError('Missing or invalid sound')
    # Keep 3 ms ahead of the initial attack and retain the echo tail.
    pcm = pcm[max(0, audible[0]-144):audible[-1]+1+960]
    if len(pcm) < RATE//10:
        raise ValueError('Sound is too short')
    pcm[:96] *= np.linspace(0, 1, 96)
    pcm[-960:] *= np.linspace(1, 0, 960)
    # Match the sustained level of the louder synth, not the quiet tail.
    body = pcm[:int(1.45*RATE)]
    pcm *= 1800 / np.sqrt(np.mean(body**2))
    # Round only the strongest peaks, leaving headroom within the live mixer.
    magnitude = np.abs(pcm)
    over = magnitude > 4000
    pcm[over] = np.sign(pcm[over]) * (4000 + 1800*np.tanh((magnitude[over]-4000)/1800))
    return np.rint(pcm).astype('<i2')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('input', type=Path)
    parser.add_argument('output', type=Path)
    args = parser.parse_args()
    if args.input.resolve() == args.output.resolve():
        parser.error('Choose a separate output file')
    convert(args.input).tofile(args.output)
