"""Finds single-frame flashes: a frame unlike both neighbours, which are like each other.
   python3 flash.py out/nido-promo-en.mp4"""
import subprocess, sys
import numpy as np
W, H = 180, 320
raw = subprocess.run(['ffmpeg', '-v', 'error', '-i', sys.argv[1], '-vf', f'scale={W}:{H}', '-f', 'rawvideo', '-pix_fmt', 'gray', '-'], capture_output=True, check=True).stdout
f = np.frombuffer(raw, np.uint8).reshape(-1, H, W).astype(np.int16)
d = lambda a, b: np.abs(a - b).mean(axis=(1, 2))
near, skip = np.minimum(d(f[1:-1], f[:-2]), d(f[1:-1], f[2:])), d(f[2:], f[:-2])
bad = [(int(i) + 1, round(float(near[i]), 2)) for i in np.flatnonzero((near > .8) & (near > 2 * skip))]
print(len(f), 'frames, flashes:', bad)
sys.exit(bool(bad))
