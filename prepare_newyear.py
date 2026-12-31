"""Assemble the New Year's Eve countdown from installed, calibrated tree assets."""
import argparse
from pathlib import Path

import numpy as np

from prepare_audio import RATE, TOLL, read, wake_tone, write
from prepare_toll import compress


def countdown(folder):
    # Three seconds of pre-roll, then one minute of clockwork. Channel 0
    # is the sub. Never pass a desktop stereo mix to this adapter.
    mix = np.zeros((63 * RATE, 2))
    mellow = np.fromfile(folder / 'mellow.s16le', '<i2').reshape(4, 12 * RATE)
    for name, at, volume in [('temple', 3, .77), ('rising', 33, .68), ('temple', 53, .63)]:
        gong = read(folder / f'gong-{name}.wav', 2)
        section = mix[at * RATE:(at + 18) * RATE]
        section += gong[:len(section)] * [volume * 10**(3/20), volume]

    def chime(at, index, level, length):
        start = round(at * RATE)
        target = mix[start:start + round(length * RATE), 1]
        envelope = np.cos(np.linspace(0, np.pi/2, len(target)))**2
        target += mellow[index, :len(target)] * level * envelope

    # A dry alternating tick over the gong. Add quieter subdivisions as
    # the gold spiral fills, then leave space for ten distinct downbeats.
    t = np.arange(round(.24 * RATE)) / RATE
    for i in range(60):
        for part in range(1 if i < 20 or i >= 50 else 2 if i < 40 else 4):
            at = 3 + i + part / (2 if i < 40 else 4)
            start = round(at * RATE)
            hz = 930 if (i + part) % 2 else 1210
            tick = np.sin(2*np.pi*hz*t) + .42*np.sin(2*np.pi*hz*2.68*t)
            level = (.42 if part else 1) * (1100 + 20*i)
            mix[start:start+len(t), 1] += level*tick*np.exp(-t*39)*(1-np.exp(-t*950))
        if i < 50 and i % 10 == 0:
            chime(3+i, [0, 1, 2, 3, 1][i//10], .68, 5)
        if i >= 50:
            chime(3+i, 1, .62 + .034*(i-50), 1.2)
            if i >= 55:
                chime(3+i, 0, .32, .84)
            # A short descending mallet thump, not a sustained bass tone.
            start = (3+i)*RATE
            pulse = np.sin(2*np.pi*(64*t + .55*(1-np.exp(-t*32))))
            mix[start:start+len(t), 0] += 145*pulse*np.exp(-t*19)*(1-np.exp(-t*320))
    # Hold the last quarter second silent before the first hour impact.
    mix[-RATE:] *= np.clip(np.linspace(2, -1, RATE), 0, 1)[:, None]**2
    for channel, ceiling in enumerate((318, 5850)):
        mix[:, channel] = compress(mix[:, channel], ceiling)
    mix[RATE//4:RATE, 0] = wake_tone()
    return mix


def render(folder, output):
    pre = countdown(folder)
    # No intro, re-normalization, or extra sub gain. Reuse the persistent
    # shell's twelve successive strikes and full fourteen-second final tail.
    tolls = read(folder / '12.wav', 2)[TOLL:]
    if len(tolls) != RATE * 127 // 2:
        raise ValueError('expected 63.5 seconds of Mellow hour strikes')
    audio = np.concatenate((pre, tolls))
    peak = np.abs(audio).max(axis=0)
    if not (0 < peak[0] <= 320 and 0 < peak[1] <= 6000):
        raise ValueError(f'unexpected tree levels: {peak}')
    write(output, audio)
    print(output, len(audio)/RATE, 'seconds; peaks', peak, 'countdown RMS', pre.std(axis=0))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('folder', type=Path, help='production 12.wav, Mellow bank and gong pads')
    parser.add_argument('output', type=Path, help='newyear.wav')
    args = parser.parse_args()
    render(args.folder, args.output)
