"""Render the Pi's left-sub/right-speaker mix without modifying the masters."""
from pathlib import Path
import struct
import sys
import wave


def render(source, target):
    sub = 10 ** (-36 / 20)
    speaker = 10 ** (-18 / 20)
    with wave.open(str(source), 'rb') as src:
        if src.getparams()[:3] != (2, 2, 48000):
            raise ValueError(f'Expected stereo 16-bit 48 kHz: {source}')
        with wave.open(str(target), 'wb') as dst:
            dst.setparams(src.getparams())
            while data := src.readframes(48000):
                dst.writeframesraw(b''.join(
                    struct.pack('<hh', round(right * sub), round(left * speaker))
                    for left, right in struct.iter_unpack('<hh', data)
                ))


if __name__ == '__main__':
    masters = Path(__file__).resolve().parent / 'wav'
    output = Path(sys.argv[1]).resolve()
    if output == masters:
        sys.exit('Choose a different output directory from wav/')
    output.mkdir(parents=True, exist_ok=True)
    for name in [f'{hour:02}.wav' for hour in range(1, 13)] + ['compare.wav']:
        render(masters / name, output / name)
