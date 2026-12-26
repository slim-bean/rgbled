"""Convert Bellfoundry gong-study stereo renders for the tree's split DAC."""
import argparse
from pathlib import Path

import numpy as np

from prepare_audio import MAIN_GAIN, RATE, SUB_GAIN, read, write
from prepare_toll import compress, lowpass


def render(source, out):
    out.mkdir(parents=True, exist_ok=True)
    for name in ('temple', 'tam-tam', 'rising'):
        mono = read(source / (name + '.wav'), 2).mean(axis=1)
        if len(mono) != 18 * RATE or not np.any(mono):
            raise ValueError(f'expected 18-second {name} strike')
        # Keep the listening study's relative levels. Don't normalize away
        # the rising gong's naturally weaker bass. Live trim follows mixing.
        sub = compress(lowpass(mono) * SUB_GAIN, 224)
        main = compress(mono * MAIN_GAIN, 5600)
        mix = np.column_stack((sub, main))
        write(out / f'gong-{name}.wav', mix)
        print(name, 'sub/main peaks', np.abs(mix).max(axis=0).round())


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('source', type=Path)
    parser.add_argument('output', type=Path)
    args = parser.parse_args()
    render(args.source, args.output)
