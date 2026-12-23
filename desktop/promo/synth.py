"""Instruments and effects shared by the videos, synthesised with numpy."""
import numpy as np
SR=48000; rng=np.random.default_rng(7)
f=lambda m:440*2**((m-69)/12)
T=lambda d:np.arange(int(d*SR))/SR
def lp(x,fc):   # fft low-pass, soft slope
    X=np.fft.rfft(x); w=np.fft.rfftfreq(len(x),1/SR); return np.fft.irfft(X/(1+(w/fc)**4),len(x))
def hp(x,fc):
    X=np.fft.rfft(x); w=np.fft.rfftfreq(len(x),1/SR); return np.fft.irfft(X*(w/fc)**4/(1+(w/fc)**4),len(x))
def env(d,a=.004,r=.05):
    t=T(d); return np.minimum(1,t/a)*np.minimum(1,(d-t)/r).clip(0)
def pulse(fr,d,duty=.25):
    t=T(d); s=np.zeros_like(t); k=1
    while k*fr<9000 and k<24: s+=np.sin(np.pi*k*duty)/k*np.cos(2*np.pi*k*fr*t); k+=1
    return s
def pluck(m,d=.32,duty=.25): t=T(d); return pulse(f(m),d,duty)*np.exp(-t*9)*env(d)
def pad(m,d):
    t=T(d); s=sum(np.sin(2*np.pi*f(m)*c*k*t+k)/k**1.6 for c in(.996,1,1.004) for k in range(1,7)); return s*env(d,.12,.2)/3
def kick(): t=T(.3); return np.sin(2*np.pi*(46*t+ (150/28)*(1-np.exp(-28*t))))*np.exp(-t*11)+.25*np.exp(-t*400)*rng.normal(size=len(t))
def clap(): t=T(.22); n=hp(lp(rng.normal(size=len(t)),6500),900); e=sum(np.exp(-(t-o).clip(0)*(120 if o<.02 else 24))*(t>=o) for o in(0,.011,.022)); return n*e*.55
def hat(d=.05): t=T(d); return hp(rng.normal(size=len(t)),8000)*np.exp(-t*(70 if d<.1 else 16))
def noise_sweep(d,a,b,up=True):
    n=int(d*SR); x=rng.normal(size=n+2048); o=np.zeros(n+2048); w=np.hanning(2048)
    fr=np.fft.rfftfreq(2048,1/SR)
    for i in range(0,n,512):
        q=i/n; c=a*(b/a)**q; o[i:i+2048]+=np.fft.irfft(np.fft.rfft(x[i:i+2048]*w)*np.exp(-(np.log((fr+1)/c)/.55)**2),2048)*w
    q=np.linspace(0,1,n+2048); return o*(q**2 if up else np.sin(np.pi*q)**1.5)
def tone(m0,m1,d,k=8): t=T(d); fr=f(m0)*(f(m1)/f(m0))**(t/d); return np.sin(2*np.pi*np.cumsum(fr)/SR)*np.exp(-t*k)*env(d)
def hoot(m=62):
    def h(d,g): 
        t=T(d); b=f(m)*(1+.06*np.exp(-t*30)-.05*t/d)*(1+.008*np.sin(2*np.pi*6*t)); ph=2*np.pi*np.cumsum(b)/SR
        return (np.sin(ph)+.28*np.sin(2*ph)+.1*np.sin(3*ph)+.04*lp(rng.normal(size=len(t)),900))*np.sin(np.pi*(t/d)**.7)**1.2*g
    return np.concatenate([h(.17,.7),np.zeros(int(.07*SR)),h(.36,1)])
def bell(m,d=.9): t=T(d); return (np.sin(2*np.pi*f(m)*t)+.4*np.sin(2*np.pi*f(m)*2.76*t)*np.exp(-t*9)+.25*np.sin(4*np.pi*f(m)*t))*np.exp(-t*5)*env(d)
def click(): t=T(.03); return (np.sin(2*np.pi*1900*t)+.6*rng.normal(size=len(t)))*np.exp(-t*220)
