# Promo video

A 24-second vertical video (1080 × 1920, 60 fps). The pill is the real interface, mounted from `../src`
and fed with made-up sessions; the clicks press its real buttons. The rest of the scene is drawn here.

```sh
cd desktop && npm ci && cd promo && mkdir -p out
python3 audio.py                       # music and effects, synthesised (needs numpy)
node render.mjs en 0,3.4,12,16.5       # stills, tiled in out/sheet-en.jpg
bash enc.sh en                         # every frame, then out/nido-promo-en.mp4
```

It also needs Playwright with Chromium, ffmpeg with libx264, and the Inter fonts installed.

- `script.ts`: words and times. `stage.ts`: the scene, as a function of time.
- `app.ts`: the real app with a scripted transport.
- `clock.js`: virtual time, so every frame is exact however long it takes to draw. It slows animations
  down with `playbackRate = 0`; pausing them would stop Svelte's transitions.
- `flash.py`: finds single-frame flashes in the finished video. Run it after every render.
- `audio.py`: its times are written by hand and must follow `script.ts`.

Captions never overlap (`cap()` refuses it), and text in terminals and in the editor doesn't scroll:
moving text is unreadable on a phone. The sessions are invented: say so in the text of the post.
