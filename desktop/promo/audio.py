import numpy as np, wave
SR=48000; DUR=24.0; N=int(SR*DUR); rng=np.random.default_rng(7)
mus=np.zeros((N+SR*3,2)); fx=np.zeros((N+SR*3,2)); send=np.zeros(N+SR*3)
f=lambda m:440*2**((m-69)/12)
T=lambda d:np.arange(int(d*SR))/SR
def add(b,x,t,g=1,pan=0,rev=0):
    i=int(t*SR); 
    if i>=len(b): return
    x=x[:len(b)-i]; b[i:i+len(x),0]+=x*g*np.sqrt((1-pan)/2)*1.41; b[i:i+len(x),1]+=x*g*np.sqrt((1+pan)/2)*1.41
    send[i:i+len(x)]+=x*g*rev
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
# harmony, 1 bar = 2 s:  hook Am | (4 s) Fmaj7 G Em7 Am ... end on C
B=.5
ch={'Am':[57,60,64,67],'F':[53,57,60,64],'G':[55,59,62,64],'Em':[52,55,59,62],'C':[48,55,60,64,67]}
prog={4:'F',6:'F',8:'G',10:'Em',12:'Am',14:'F',16:'G',18:'Em',20:'C',22:'C'}
# hook: clock ticks, dark drone, heartbeat
for i in range(8):
    add(fx,tone(96 if i%2 else 91,90,.05,60),i*B,.22,(-.3,.3)[i%2],.15)
    if i<7: add(mus,lp(kick(),300),i*B,.45)
add(mus,pad(33,4)+.6*pad(45,4)+.35*pad(52,4),0,.16,rev=.2)
for i,m in enumerate([69,72,71,64,69,72,76,75]): add(mus,pluck(m,.4,.12),i*B+.25,.09,.4*(-1)**i,.3)
add(fx,noise_sweep(1.2,300,7000),2.8,.75,rev=.2)
duck=np.ones(N+SR*3); kicks=[]
def groove(a,b,clapon=True):
    t=a
    while t<b-1e-6:
        k=round((t-a)/B)
        kicks.append(t); add(mus,kick(),t,.85)
        if k%2 and clapon: add(mus,clap(),t,.62,rev=.12)
        for j in range(4): add(mus,hat(),t+j*B/4,(.05,.09,.2,.09)[j],.25*(-1)**j)
        t+=B
kicks.append(4.0); add(mus,kick(),4,1.0)
for x in(5,5.5): add(mus,kick(),x,.6)
groove(6,20); groove(20,23)
mel={6:[76,None,79,None,81,79,76,None,74,76,None,72,None,74,76,None]}
bar=[76,None,79,81,None,79,76,None,83,None,81,79,None,76,79,None]
bar2=[74,None,76,79,None,76,74,71,None,74,76,None,79,None,81,83]
for t,c in prog.items():
    notes=ch[c]
    for m in notes: add(mus,pad(m+12,2.0),t,.055 if t<20 else .075,rev=.15)
    if t>=6:
        for j in(0,.75,1.5): 
            d=.42; x=T(d); add(mus,(np.sin(2*np.pi*f(notes[0]-12)*x)+.35*lp(pulse(f(notes[0]-12),d,.5),700))*env(d,.005,.08)*np.exp(-x*2),t+j,.42)
        if t<22:
            for j in range(16): add(mus,pluck(notes[j%len(notes)]+12+(12 if j%8>3 else 0),.22,.5),t+j*B/4,.05,.55*np.sin(j*1.3),.18)
            for j,m in enumerate(bar if t%4==2 else bar2):
                if m and t<20: add(mus,pluck(m,.34,.25),t+j*B/4,.105,-.12,.22)
for j,m in enumerate([72,76,79,84,88]): add(mus,pluck(m,.6,.25),20+j*.125,.14,rev=.35)
for j,m in enumerate([84,79,76,72]): add(mus,pluck(m,.6,.25),22+j*.25,.1,rev=.35)
for m in(48,55,60,64,67,72): add(mus,bell(m+12,1.6),23,.07,rev=.4)
# duck pad/arps with the kick is skipped: gentle whole-bus pump instead
t=np.arange(len(duck))/SR
for k in kicks: 
    i=int(k*SR); n=int(.22*SR); duck[i:i+n]=np.minimum(duck[i:i+n],.72+.28*np.linspace(0,1,n)**.7)
# effects, on the picture
W=lambda a,g=.3,d=.4:add(fx,noise_sweep(d,500,3500,False),a-d/2,g,rev=.1)
for a in(2.0,2.5): add(fx,tone(79,84,.09,25),a+.06,.28,rev=.1)
add(fx,tone(58,51,.4,5)+.4*np.sign(tone(58,51,.4,5)),3.05,.3,rev=.15)
t2=T(1.1); add(fx,np.sin(2*np.pi*(38*t2+8*(1-np.exp(-9*t2))))*np.exp(-t2*3.5),4,.8); add(fx,hp(rng.normal(size=len(t2)),2500)*np.exp(-t2*4.5),4,.16,rev=.3)
add(fx,hoot(62),4.35,.62,rev=.35)
W(5.85,.45,.5); W(9.3,.25); W(17.4,.2); W(19.75,.5,.5)
for a,m in((7.25,88),(7.98,91)): add(fx,tone(m,m+4,.07,30),a,.2)
for a,m in((9.55,74),(14.05,76)):
    add(fx,bell(m),a,.24,rev=.3); add(fx,bell(m+5),a+.12,.27,rev=.3)
add(fx,hoot(66),9.75,.36,.1,.3)
for a in(12,16.5):
    add(fx,click(),a,.5); add(fx,click(),a+.07,.25)
    for j,m in enumerate((79,83,86)): add(fx,bell(m,.6),a+.1+j*.07,.17,rev=.25)
for j,m in enumerate((76,79,83,88)): add(fx,bell(m,1.1),18.02+j*.09,.2,.5-j*.3,.35)
for d,m in((.18,86),(.26,89),(0,79),(.34,84),(.42,91)): add(fx,tone(m,m+7,.09,18),20+d+.25,.16,rev=.2)
add(fx,hoot(62),21.0,.4,rev=.35)
# reverb: exponentially decaying noise
ir=np.stack([lp(rng.normal(size=int(1.3*SR)),5000)*np.exp(-T(1.3)*4.6) for _ in range(2)],1); ir/=np.sqrt((ir**2).sum(0))
L=len(send)+len(ir); wet=np.stack([np.fft.irfft(np.fft.rfft(send,L)*np.fft.rfft(ir[:,c],L),L)[:len(send)] for c in(0,1)],1)
mix=mus*duck[:,None]*.8+fx+wet*.7
mix=np.tanh(mix[:N]*.95); fade=int(.6*SR); mix[-fade:]*=np.linspace(1,0,fade)[:,None]**1.5
mix/=abs(mix).max()/.95
w=wave.open('out/audio.wav','wb'); w.setnchannels(2); w.setsampwidth(2); w.setframerate(SR); w.writeframes((mix*32767).astype('<i2').tobytes()); w.close()
