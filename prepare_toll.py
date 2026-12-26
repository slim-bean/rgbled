"""Render the isolated Colossus pad on the desktop, not the hourly show."""
import argparse
from pathlib import Path
import subprocess
import tempfile

import numpy as np

from prepare_audio import MAIN_GAIN, RATE, SUB_GAIN, read, write


def compress(signal, ceiling):
    """Smooth look-ahead gain reduction without clipping bass waveforms."""
    # Work in 1 ms bins. Hold the required attenuation from 12 ms before
    # each peak until 60 ms after, then smooth over 10 ms. Each bin still
    # sees at least its own required reduction, including between knots.
    peaks = np.abs(signal).reshape(-1, RATE // 1000).max(axis=1)
    held = np.pad(peaks, (60, 12))
    peak = np.maximum.reduce([held[i:i+len(peaks)] for i in range(73)])
    gain = ceiling / np.maximum(peak, ceiling)
    gain = np.convolve(np.pad(gain, 5, mode='edge'), np.ones(11) / 11, mode='valid')
    return signal * np.interp(np.arange(len(signal)) / (RATE // 1000), np.arange(len(gain)), gain)


def reinforce(sub, t, envelope, pitch):
    # Anchor the thump to the actual filtered bell. Match phase over the
    # attack rather than risk cancelling either partial with a fixed sine.
    start = t < 0.4
    attack = np.sin(np.minimum(t / .012, 1) * np.pi / 2)**2
    for hz, amplitude in [(pitch, 140), (pitch / 2, 36)]:
        angle = 2 * np.pi * hz * t
        phase = np.angle(np.sum(sub[start] * np.exp(-1j * angle[start])))
        sub += amplitude * attack * envelope * np.exp(-t / .85) * np.cos(angle + phase)


def render(engine, output):
    output.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=output) as tmp:
        source = Path(tmp) / 'source.wav'
        recipe = Path(__file__).resolve().parent / 'assets' / 'colossus.bell'
        pitch = float(next(line.split('=')[1] for line in recipe.read_text().splitlines()
                           if line.startswith('pitch=')))
        cmd = [engine, 'render', source, '--patch', recipe, '--seconds', '14', '--engine', 'auto']
        subprocess.run(cmd, check=True)
        mono = read(source, 2).mean(axis=1)
        if len(mono) != 14 * RATE:
            raise ValueError('expected exactly 14 seconds')
        # Blend a harder steel impact back into the original ringing shell.
        t = np.arange(round(1.5 * RATE)) / RATE
        envelope = 0.5 + 0.5 * np.cos(np.pi * np.clip((t - 0.4) / 1.1, 0, 1))
        subprocess.run(cmd + ['--velocity', '3.45'], check=True)
        hard = read(source, 2)[:len(t)].mean(axis=1)
        mono[:len(t)] += envelope * (hard - mono[:len(t)])
        # Same last-second fade as audition D. Leave 1 dB of extra headroom.
        mono[-RATE:] *= np.cos(np.linspace(0, np.pi / 2, RATE))**2
        mono *= 10**(-1 / 20)
        # Bellfoundry tree adapter: two cascaded 120 Hz low-pass sections.
        # Reinforcement is applied on the sub channel only, after filtering.
        alpha = 1 - np.exp(-2 * np.pi * 120 / RATE)
        low = bass = 0.
        sub = np.empty_like(mono)
        for i, sample in enumerate(mono):
            low += alpha * (sample - low)
            bass += alpha * (low - bass)
            sub[i] = bass
        mix = np.column_stack((sub * SUB_GAIN, mono * MAIN_GAIN))
        # Hold the attack boost for 400 ms, then ease back in dB over 1.1 s.
        mix[:len(t)] *= 10**(envelope[:, None] * [5.0, 1.2] / 20)  # sub, main
        reinforce(mix[:len(t), 0], t, envelope, pitch)
        mix[:, 0] = compress(mix[:, 0], 224)
        mix[:, 1] = compress(mix[:, 1], 5600)
        pcm = np.rint(mix)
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
