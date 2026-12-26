"""Build the left-sub/right-speaker mix on the host, never on the Pi."""
import argparse
import shutil
from pathlib import Path
import subprocess
import tempfile
import wave

import numpy as np

RATE = 48000
TOLL = 20 * RATE
CROSSFADE = round(0.035 * RATE)
WAKE_START = round(0.250 * RATE)  # 50 ms after the first E4 attack
WAKE_LENGTH = round(0.750 * RATE)
MAIN_GAIN = 10 ** (-12 / 20)
SUB_GAIN = 10 ** (-36 / 20)


def read(path, channels):
    with wave.open(str(path), 'rb') as src:
        if src.getparams()[:3] != (channels, 2, RATE):
            raise ValueError(f'Unexpected WAV format: {path}')
        data = np.frombuffer(src.readframes(src.getnframes()), '<i2')
        return data.reshape(-1, channels).astype(float)


def write(path, audio):
    if not np.isfinite(audio).all() or np.max(np.abs(audio)) > 32767:
        raise ValueError(f'Invalid samples or clipping in {path}')
    with wave.open(str(path), 'wb') as dst:
        dst.setparams((audio.shape[1], 2, RATE, 0, 'NONE', ''))
        dst.writeframes(np.rint(audio).astype('<i2').tobytes())


def lower(main):
    # Match the auditioned mix: shift the entire track for context, but only
    # keep the tolls. Preserve the original attack times and recording length.
    with tempfile.TemporaryDirectory() as folder:
        source, shifted = Path(folder)/'main.wav', Path(folder)/'low.wav'
        write(source, main[:, None])
        subprocess.run(['rubberband', '-q', '-3', '-p-12', str(source), str(shifted)], check=True)
        low = read(shifted, 1)[:, 0]
    if len(low) != len(main):
        raise ValueError('Pitch shift changed recording length')
    gain = min(np.linalg.norm(main) / np.linalg.norm(low),
               np.max(np.abs(main)) / np.max(np.abs(low)))
    return np.rint(low * gain * MAIN_GAIN)


def wake_tone():
    t = np.arange(WAKE_LENGTH) / RATE
    edge = np.minimum(t, WAKE_LENGTH / RATE - t)
    fade = np.sin(np.pi/2 * np.clip(edge / 0.075, 0, 1)) ** 2
    return 32767 * 10 ** (-46 / 20) * np.sin(2*np.pi*200*t) * fade


def render(source, target):
    main, bass = read(source, 2).T
    out = np.column_stack((bass * SUB_GAIN, main * MAIN_GAIN))
    if source.name != 'compare.wav':
        low = lower(main)
        transition = slice(TOLL-CROSSFADE, TOLL)
        fade = np.sin(np.linspace(0, np.pi/2, CROSSFADE)) ** 2
        out[transition, 1] = out[transition, 1]*(1-fade) + low[transition]*fade
        out[TOLL:, 1] = low[TOLL:]
        out[WAKE_START:WAKE_START+WAKE_LENGTH, 0] += wake_tone()
    write(target, out)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('output', type=Path)
    output = parser.parse_args().output.resolve()
    masters = Path(__file__).resolve().parent / 'wav'
    if output == masters:
        parser.error('Choose a different output directory from wav/')
    output.mkdir(parents=True, exist_ok=True)
    for name in [f'{hour:02}.wav' for hour in range(1, 13)] + ['compare.wav']:
        render(masters / name, output / name)
    # The temple bell is already mixed for the Pi, including the wake-up pulse.
    shutil.copyfile(masters / 'bonsho.wav', output / 'bonsho.wav')
    from render_carol import render as render_carol
    render_carol(output)
