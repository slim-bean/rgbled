"""Instrumental bell variation on Mykola Leontovych's Shchedryk, IML 1.

Source: original Ukrainian SATB score, Kyiv, 1921, Vybrani khorovi tvory.
No text, later English arrangement, samples or third-party recordings used.
Render on the build host. The WAV and lighting cues share one sample clock.
"""
import argparse
import json
import wave
from functools import lru_cache
from pathlib import Path

import numpy as np

RATE = 48000


def score():
    # G minor, 3/4. Each event is (seconds, MIDI pitch, intensity).
    start = .2
    events = []
    for bar in range(60):
        b = bar % 28
        tempo = np.interp(bar, [0, 12, 24, 28, 48, 55, 59], [150, 163, 173, 157, 176, 164, 110])
        beat = 60 / tempo

        def ring(note, offset=0, gain=1):
            events.append((start + offset * beat, note, gain))

        # The original four-note figure passes from the high bells to the
        # lower handbells when the upper voice climbs above it.
        shift = -12 if 12 <= b < 26 else 0
        strength = .54 if shift else .86
        if bar >= 56:
            strength = .82 - .16 * (bar-56)
        for n, off, vel in zip([70, 69, 70, 67], [0, 1, 1.5, 2], [1, .7, .65, .88]):
            ring(n+shift, off, strength*vel)
        if bar >= 56:
            if bar == 56:
                ring(43, gain=.8)
            start += 3*beat
            continue

        # Descending countervoice. Introduce the tower bells a layer at a time.
        root = [55, 53, 51, 50][b % 4]
        if 4 <= b < 12 or bar >= 28:
            ring(root, gain=.68)
        if b >= 8 or bar >= 28:
            if b < 24 or b == 27:
                ring(root-12, gain=.9 if b >= 12 else .64)
        if 8 <= b < 12:
            ring(62, 1, .52)
            ring(62, 2, .44)
        if 12 <= b < 20:
            high = [74, 75, 77, 79][(b-12)//2]
            neighbor = {74:72, 75:74, 77:75, 79:77}[high]
            for n, off, vel in zip([high, high, high, neighbor], [0, 1, 1.5, 2], [1, .68, .66, .8]):
                ring(n, off, vel)
        if 20 <= b < 24:
            run = [67, 69, 70, 72, 74, 75] if b % 2 == 0 else [77, 79, 77, 75, 74, 72]
            for i, n in enumerate(run):
                ring(n, i/2, .83 if i % 2 else 1)
        if 24 <= b < 28:
            ring([75, 74, 72, 67][b-24], gain=1.1)
        if bar >= 28 and b < 24:
            # Silver bells pick out alternating offbeats on the second pass.
            ring([82, 81, 79, 81][b%4], 1.5, .36)
            if b >= 12:
                ring(62, 2, .5)
        start += 3*beat
    for note, level in [(31, .84), (43, .76), (55, .56), (62, .52), (67, .78), (79, .34)]:
        events.append((start, note, level))
    return sorted(events)


@lru_cache(None)
def bell(note):
    # Pairs of slightly split bronze modes, with shorter damping on the rapid
    # treble notes. Low bells alone get a separate tuned hum on the left.
    bass = note < 48
    freq = 440 * 2**((note-69)/12)
    decay = 1.62 if bass else (.55 if note < 65 else .31)
    t = np.arange(round(5*decay*RATE)) / RATE
    sound = np.zeros_like(t)
    for ratio, strength, life in [(1, 1, 1), (2.003, .47, .72), (2.407, .13, .25),
                                  (3.015, .28, .34), (4.18, .12, .18), (5.43, .085, .105)]:
        phase = 2*np.pi*freq*ratio*t
        sound += strength*np.exp(-t/(life*decay))*(np.sin(phase)+.32*np.sin(phase+4.7*t))
    sound *= (1-np.exp(-t/.0016)) * np.clip((t[-1]-t)/.04, 0, 1)
    sub = None
    if bass:
        f = freq/2 if freq > 80 else freq
        sub = np.sin(2*np.pi*f*t)*np.exp(-t/1.15)*(1-np.exp(-t/.025))
    return sound, sub


def render(output):
    notes = score()
    length = round((notes[-1][0]+8.2)*RATE)
    mix = np.zeros((length, 2))
    cues = []
    for sec, note, level in notes:
        audio, sub = bell(note)
        i = round(RATE*sec)
        mix[i:i+len(audio), 1] += audio*level
        if sub is not None:
            mix[i:i+len(sub), 0] += sub*level
        cues.append([round(i*1000/RATE), note, round(level*100)])
    # A little hall ambience, no drums or other backing instruments.
    dry = mix[:, 1].copy()
    for delay, gain in [(.057,.12),(.097,.09),(.143,.08),(.202,.055),(.31,.035)]:
        d = round(delay*RATE)
        mix[d:, 1] += dry[:-d]*gain
    mix[:, 1] = 5500*np.tanh(mix[:, 1]*1150/5500)
    mix[:, 0] *= 160 / np.abs(mix[:, 0]).max()
    # Wake the sub under the opening notes as in the hourly recordings.
    t = np.arange(36000)/RATE
    mix[12000:48000, 0] = 164*np.sin(2*np.pi*200*t)*np.sin(np.pi/2*np.clip(np.minimum(t,.75-t)/.075,0,1))**2
    mix[-RATE:] *= np.linspace(1,0,RATE)[:, None]
    with wave.open(str(output/'carol.wav'), 'wb') as f:
        f.setparams((2, 2, RATE, 0, 'NONE', ''))
        f.writeframes(np.rint(mix).astype('<i2').tobytes())
    (output/'carol.json').write_text(json.dumps(cues,separators=(',',':'))+'\n')
    print(f'{len(notes)} strikes, {length/RATE:.2f} s, peaks {np.abs(mix).max(axis=0)}')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('output', type=Path)
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)
    render(args.output)
