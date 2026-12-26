"""Cast the four Evergreen melody pads on a desktop, never on the Pi."""
import argparse
from pathlib import Path
import subprocess
import tempfile
import wave

import numpy as np

ASSETS = Path(__file__).resolve().parent / 'assets'
RATE = 48000
SECONDS = 12
# Same bronze casting and striker as audition C. Tune each shell at cast time.
PITCHES = [('B3', 246.941651), ('E4', 329.627557), ('F#4', 369.994423), ('G#4', 415.304698)]


def attack(pcm):
    return np.sqrt(np.mean(pcm[:RATE * 2 // 5] ** 2))


def render(engine, output, previews):
    # Match the old pad's first 400 ms, not its artificially shortened tail.
    level = attack(np.fromfile(ASSETS / 'e4.s16le', '<i2').astype(float))
    if previews:
        previews.mkdir(exist_ok=True, parents=True)
    with tempfile.TemporaryDirectory() as tmp:
        wav = Path(tmp) / 'strike.wav'
        bank = bytearray()
        for name, hz in PITCHES:
            subprocess.run([engine, 'render', wav, '--patch', ASSETS / 'mellow.bell',
                            '--pitch', str(hz), '--seconds', str(SECONDS), '--engine', 'auto'], check=True)
            with wave.open(str(wav)) as src:
                if src.getparams()[:4] != (2, 2, RATE, RATE * SECONDS):
                    raise ValueError('expected 12 s, stereo 48 kHz S16_LE')
                stereo = np.frombuffer(src.readframes(RATE * SECONDS), '<i2').reshape(RATE * SECONDS, 2)
            mono = stereo.astype(float).mean(axis=1)
            if attack(mono) == 0:
                raise ValueError(f'silent {name}')
            mono *= level / attack(mono)
            pcm = np.rint(mono * 10**(-12 / 20))
            peak = np.max(np.abs(pcm))
            if not 0 < peak <= 4000:
                raise ValueError(f'unsafe {name} peak {peak}')
            bank.extend(pcm.astype('<i2').tobytes())
            print(f'{name}: {hz:.2f} Hz, peak {peak:.0f}, final second RMS {np.std(pcm[-RATE:]):.2f}')
            if previews:
                with wave.open(str(previews / f'{name}.wav'), 'wb') as dst:
                    dst.setparams((1, 2, RATE, 0, 'NONE', ''))
                    dst.writeframes(np.rint(mono).astype('<i2').tobytes())
    output.mkdir(exist_ok=True, parents=True)
    with tempfile.NamedTemporaryFile(dir=output, delete=False) as f:
        f.write(bank)
    Path(f.name).replace(output / 'mellow.s16le')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('output', type=Path, help='directory for mellow.s16le')
    parser.add_argument('--engine', default='bellfoundry')
    parser.add_argument('--previews', type=Path, help='optional mono desktop WAV directory')
    args = parser.parse_args()
    render(args.engine, args.output, args.previews)
