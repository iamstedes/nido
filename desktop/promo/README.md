# Promo videos

Two vertical videos. The first is described here, the second at the end.

The first is a 24-second video (1080 × 1920, 60 fps). The pill is the real interface, mounted from `../src`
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
- `scene.ts`, `synth.py`: what the two videos share: sky, birds, captions, pointer; instruments.
- `flash.py`: finds single-frame flashes in the finished video. Run it after every render.
- `audio.py`: its times are written by hand and must follow `script.ts`.

Captions never overlap (`cap()` refuses it), and text in terminals and in the editor doesn't scroll:
moving text is unreadable on a phone. The sessions are invented: say so in the text of the post.

## The second: `owls/`

"I gave every coding agent an owl", 16.4 seconds (36 beats at 132 bpm), in English only. The characters lead: the owl is a
Claude Code session, the chicks its subagents, and each state has its own light. Poses come from
`birds.ts`, in the app's steps of 80 ms. Then the birds fly into the real pill and one permission is approved in it.

```sh
python3 owls/audio.py                  # also prints the level of each stretch
node render.mjs owls 0,3,5.2,7.8       # stills, tiled in out/sheet-owls.jpg
bash enc.sh owls                       # every frame, then out/nido-owls.mp4
```

Times are in beats: `owls/script.ts` and `owls/audio.py` must agree. Codex's blue bird isn't shown: only its detection is tried.
