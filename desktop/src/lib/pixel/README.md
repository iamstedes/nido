# Pixel art

The characters and poses are Nidō's: no pixel art file is copied from upstream.
`avatar.ts` chooses the pose: whoever is using a tool works; whoever plans, keeps the to-do
list or hands a task to another agent thinks. Whoever has finished celebrates for about five seconds.

## Nidō characters

`birds.ts` draws the frames at 40 × 34 pixels with Pixelcore's timing profile.
`species.ts` has the eight species, the plumages and the chicks; `flock.svelte.ts` gives one to each project and
remembers it. `avatar.ts` maps state to pose. The strip of 30 frames is produced at first use and reused for
each combination of character and pose, up to 128 of them.
The shared component `Avatar.svelte` draws each frame on a canvas, 80 ms apart. `BirdStill.svelte` draws one still
bird, for the choice in `BirdPicker.svelte`; `still.ts` makes the Touch Bar's PNG.
With a message waiting for the end of the turn the bird holds a note in its beak (`note`).
In the strip the width is 32 px, in the cards 40 px and in the details 60 px. With Reduce Motion
the first frame stays visible.
The `loop` pose ("spinning its wheels") walks in a circle on a dashed ring. The circular arrow at the top
right is in every frame, so it is recognizable even when still and without color. The mock shows only the roles of its scenario.
