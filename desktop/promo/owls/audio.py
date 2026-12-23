# Music and effects of the second video. Times are in beats and must follow script.ts. Run from the parent folder.
import os, sys, wave
sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), '..'))
from synth import *
B = 60/132; DUR = 982/60; N = int(SR*DUR)
mus = np.zeros((N+SR*3, 2)); fx = np.zeros_like(mus); send = np.zeros(len(mus))
def add(bus, x, beat, g=1, pan=0, rev=0, s=0):
    """x at a beat, plus s seconds."""
    i = max(0, int((beat*B+s)*SR))
    if i >= len(bus): return
    x = x[:len(bus)-i]; k = slice(i, i+len(x))
    bus[k, 0] += x*g*np.sqrt((1-pan)/2)*1.41; bus[k, 1] += x*g*np.sqrt((1+pan)/2)*1.41; send[k] += x*g*rev
def pizz(m, d=.4): t = T(d); return (np.sin(2*np.pi*f(m)*t)+.5*np.sin(4*np.pi*f(m)*t)*np.exp(-t*14)+.22*np.sin(6*np.pi*f(m)*t)*np.exp(-t*24))*np.exp(-t*11)*env(d, .002)
def whistle(m, d):
    t = T(d); v = 1+.006*np.sin(2*np.pi*5.5*t)*np.minimum(1, t*6)-.05*np.exp(-t*40); ph = 2*np.pi*np.cumsum(f(m)*v)/SR
    return (np.sin(ph)+.08*np.sin(2*ph)+.03*lp(rng.normal(size=len(t)), 3500))*env(d, .02, .06)
def bass(m, d=.36): t = T(d); return (np.sin(2*np.pi*f(m)*t)+.4*lp(pulse(f(m), d, .5), 600))*np.exp(-t*3)*env(d, .004, .06)
def shaker(): t = T(.06); return hp(rng.normal(size=len(t)), 6000)*np.sin(np.pi*t/.06)**2
def key(): t = T(.035); return lp(rng.normal(size=len(t)), 4200)*np.exp(-t*170)+.5*np.sin(2*np.pi*420*t)*np.exp(-t*200)
def chirp(m): return tone(m, m+7, .07, 14)+0
kicks = []
def drums(a, z, clapping=True, hats=True):
    for k in range(int(round((z-a)))):
        t = a+k; kicks.append(t); add(mus, kick(), t, .85)
        if k % 2 and clapping: add(mus, clap(), t, .55, rev=.12)
        if hats:
            for j in range(4): add(mus, shaker(), t+j/4, (.1, .13, .26, .13)[j], .3*(-1)**j)
def comp(a, z, root, chord, g=.13):
    """Oom-pah: bass on the beat, plucked chord off it."""
    for k in range(int(round(z-a))):
        add(mus, bass(root+(7 if k % 2 else 0)), a+k, .42)
        for m in chord: add(mus, pizz(m), a+k+.5, g, .25*(1 if m % 2 else -1), .12)
def tune(notes, g=.17):
    for t, m, d in notes: add(mus, whistle(m, d*B*.92), t, g, .08, .3); add(mus, pizz(m-12), t, g*.7, -.15, .1)
G, C, D, Em, Am = (43, [67, 71, 74]), (48, [67, 72, 76]), (38, [66, 69, 74]), (40, [67, 71, 76]), (45, [69, 72, 76])
# hook, bar 1
add(fx, hoot(62), .05, .6, rev=.3); comp(0, 4, *G); drums(0, 4, clapping=False)
tune([(1.5, 79, .5), (2, 83, .75), (2.75, 81, .25), (3, 79, .5), (3.5, 86, .5)])
# the owl and its chicks, bars 2 and 3
comp(4, 8, *C); drums(4, 8); tune([(4, 84, .75), (4.75, 83, .25), (5, 81, .5), (5.5, 79, .5), (6, 76, 1), (7, 79, .5), (7.5, 81, .5)])
comp(8, 12, *D); drums(8, 12)
for (t, m) in zip((8, 8.75, 9.5, 10.25), (81, 86, 90, 93)): add(mus, pizz(m, .5), t, .24, rev=.25); add(fx, chirp(m), t+.25, .2, .3 if m % 2 else -.3, .25); add(fx, chirp(m+3), t+.42, .13, .3 if m % 2 else -.3, .25)
tune([(11, 86, .5), (11.5, 88, .5)])
# moods, two beats each. Work: the machine runs, with typing
comp(12, 14, *G); drums(12, 14); tune([(12, 83, .5), (12.5, 86, .5), (13, 83, .5), (13.5, 79, .5)])
for j in range(14): add(fx, key(), 12+j/7+.04*rng.random(), .3+.15*rng.random(), .5*rng.random()-.25)
# thinking: the drums go, a vibraphone climbs
for j, m in enumerate((64, 67, 71, 74, 78, 76)): add(mus, bell(m+12, .9), 14+j/3, .13, .5-j*.2, .45)
add(mus, pad(52, 2*B)+pad(59, 2*B)+.7*pad(66, 2*B), 14, .2, rev=.3)
for t in (14, 15): add(mus, lp(kick(), 260), t, .5)
# needs you: everything stops for two knocks and a question
for t in (16, 16.5): add(fx, tone(79, 79, .16, 16)+.5*tone(91, 91, .16, 20), t, .4, rev=.2); add(mus, clap(), t, .4)
add(fx, tone(74, 86, .32, 4), 17, .3, rev=.3); add(mus, bass(38, .8), 16, .5); add(fx, hoot(67), 17, .35, .1, .3)
add(fx, noise_sweep(.42, 500, 8000), 17.1, .4)
# party
drums(18, 20); comp(18, 20, *C, g=.2)
for j, m in enumerate((72, 76, 79, 84, 88, 91)): add(mus, pluck(m, .5, .25), 18+j/6, .15, .5-j*.2, .3)
for m in (72, 76, 79, 84): add(mus, pluck(m, .6, .4), 19, .1, rev=.3)
add(fx, hp(rng.normal(size=int(.5*SR)), 2500)*np.exp(-T(.5)*9), 18, .3, rev=.3)
# asleep: a music box and one snore
for t, m in ((20, 91), (20.5, 88), (21, 86), (21.5, 83)): add(mus, bell(m, 1), t, .12, .2, .5)
add(mus, pad(48, 2*B)+pad(55, 2*B), 20, .16, rev=.3)
n = int(.7*SR); snore = lp(rng.normal(size=n), 420)*(1+.8*np.sin(2*np.pi*27*np.arange(n)/SR))*np.sin(np.pi*np.arange(n)/n)**2; add(fx, snore, 20.2, 1.0, rev=.1)
# the pill
add(fx, noise_sweep(.5, 400, 5000, False), 21.6, .45, rev=.1)
drums(22, 28); comp(22, 24, *Am); comp(24, 26, *D); comp(26, 28, *D)
tune([(22, 84, .5), (22.5, 88, .5), (23, 86, .5), (23.5, 84, .5), (26.5, 81, .5), (27, 86, .5), (27.5, 90, .5)])
for j in range(5): add(fx, tone(84+2*j, 91+2*j, .07, 20), 23, .16, rev=.15, s=.02+j*.035)
add(fx, bell(74), 24, .26, rev=.3); add(fx, bell(79), 24.25, .28, rev=.3); add(fx, hoot(66), 24.5, .3, .1, .3)
add(fx, click(), 26.25, .5); add(fx, click(), 26.25, .25, s=.07)
for j, m in enumerate((79, 83, 86)): add(fx, bell(m, .6), 26.4, .17, rev=.25, s=j*.07)
# the name
add(fx, noise_sweep(.5, 500, 6000, False), 27.6, .45, rev=.1)
t = T(1.0); add(fx, np.sin(2*np.pi*(40*t+8*(1-np.exp(-9*t))))*np.exp(-t*4), 28, .6)
drums(28, 34); comp(28, 30, *G); comp(30, 32, *C); comp(32, 34, *D)
tune([(28, 86, .75), (28.75, 83, .25), (29, 79, .5), (29.5, 83, .5), (30, 88, .75), (30.75, 86, .25), (31, 84, .5), (31.5, 88, .5), (32, 86, .5), (32.5, 84, .5), (33, 81, .5), (33.5, 78, .5)])
for j in range(5): add(fx, tone(79+3*j, 86+3*j, .09, 18), 28, .16, rev=.2, s=.46+j*.035)
add(fx, hp(rng.normal(size=int(.5*SR)), 2500)*np.exp(-T(.5)*9), 30, .22, rev=.3)
kicks.append(34); add(mus, kick(), 34, .9); add(mus, bass(43, .9), 34, .5)
for j, m in enumerate((67, 71, 74, 79, 83)): add(mus, pluck(m, .8, .3), 34, .13, rev=.4, s=j*.02); add(mus, bell(m+12, 1.0), 34, .06, rev=.4)
add(fx, hoot(62), 34.6, .5, rev=.35)
# the music makes room for each kick; one room for all
duck = np.ones(len(mus))
for k in kicks: i = int(k*B*SR); n = min(int(.18*SR), len(duck)-i); duck[i:i+n] = np.minimum(duck[i:i+n], .78+.22*np.linspace(0, 1, n)**.7)
ir = np.stack([lp(rng.normal(size=int(1.1*SR)), 5000)*np.exp(-T(1.1)*5.5) for _ in range(2)], 1); ir /= np.sqrt((ir**2).sum(0))
L = len(send)+len(ir); wet = np.stack([np.fft.irfft(np.fft.rfft(send, L)*np.fft.rfft(ir[:, c], L), L)[:len(send)] for c in (0, 1)], 1)
mix = np.tanh((mus*duck[:, None]*.8+fx+wet*.7)[:N]*1.0); fade = int(.35*SR); mix[-fade:] *= np.linspace(1, 0, fade)[:, None]**1.5
mix /= abs(mix).max()/.95
w = wave.open('out/audio-owls.wav', 'wb'); w.setnchannels(2); w.setsampwidth(2); w.setframerate(SR); w.writeframes((mix*32767).astype('<i2').tobytes()); w.close()
# loudness of each stretch, to compare: none should jump out or vanish
for a, z in ((0, 4), (4, 8), (8, 12), (12, 14), (14, 16), (16, 18), (18, 20), (20, 22), (22, 28), (28, 34), (34, 36)): q = mix[int(a*B*SR):int(z*B*SR)]; print(f'{a:>2}-{z:<2} {20*np.log10(np.sqrt((q**2).mean())):6.1f} dB')
