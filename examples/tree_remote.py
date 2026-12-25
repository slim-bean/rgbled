"""Python 3 standard-library examples for a button controller or time listener.

On the Pi: python3 examples/tree_remote.py listen
LAN clients: set TREE_HOST (host:port) and TREE_KEY in the environment.
"""
import argparse
import http.client
import json
import os
import time


HOST = os.environ.get('TREE_HOST', '127.0.0.1:8080')
HEADERS = {'Content-Type': 'application/json'}
if os.environ.get('TREE_KEY'):
    HEADERS['Authorization'] = 'Bearer ' + os.environ['TREE_KEY']


class Buttons:
    """Call press once per debounced edge from a single consumer thread."""

    def __init__(self):
        self.conn = http.client.HTTPConnection(HOST, timeout=1)
        self.last = 0.0

    def press(self, note, velocity=96):
        now = time.monotonic()
        if now - self.last > 45:  # shorter than the server's idle timeout
            self.conn.close()
        self.last = now
        data = json.dumps({'note': note, 'velocity': velocity})
        try:
            self.conn.request('POST', '/api/v1/strike', data, HEADERS)
            response = self.conn.getresponse()
            response.read()  # allow reuse on the next press
            return response.status
        except (OSError, http.client.HTTPException):
            self.conn.close()  # reconnect on next press, not a duplicate strike
            raise


def listen():
    """Yield named SSE events. Don't block this loop on a BLE upload."""
    while True:
        conn = http.client.HTTPConnection(HOST, timeout=6)
        try:
            conn.request('GET', '/api/v1/events', headers=HEADERS)
            response = conn.getresponse()
            if response.status != 200:
                raise RuntimeError('Tree HTTP status %s' % response.status)
            name = None
            while True:
                line = response.readline()
                if not line:
                    break
                if line.startswith(b'event: '):
                    name = line[7:].strip().decode()
                elif line.startswith(b'data: ') and name:
                    yield name, json.loads(line[6:])
                    name = None
        except (OSError, http.client.HTTPException):
            pass
        finally:
            conn.close()
        time.sleep(2)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=['listen', 'B3', 'E4', 'F#4', 'G#4', 'TOLL', 'AIRHORN'])
    parser.add_argument('--velocity', type=int, default=96)
    args = parser.parse_args()
    if args.action == 'listen':
        for event, payload in listen():
            print(event, payload, flush=True)
    else:
        print(Buttons().press(args.action, args.velocity))
