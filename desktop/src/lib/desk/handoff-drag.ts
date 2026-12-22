// Dragging a bird onto another one. Pointer events, not HTML5 drag and drop: in the Tauri
// window the native file-drop handler takes those on Windows. The birds are buttons, and Tauri
// never starts a window drag from a button, so this does not move the pill; a press that moves
// less than DRAG_FROM_PX stays a click. A finger keeps scrolling: «Passa a…» is there for it.

import type { Handoffs } from './handoffs.svelte';

export const DRAG_FROM_PX = 6;

const under = (e: PointerEvent): string | null =>
  document.elementFromPoint(e.clientX, e.clientY)?.closest<HTMLElement>('[data-handoff]')?.dataset.handoff ?? null;

/** Svelte action. Every element with it is a source, and a target through its `data-handoff` id. */
export function handoffDrag(el: HTMLElement, params: { handoffs: Handoffs; nodeId: string }) {
  const { handoffs, nodeId } = params;
  let from: { x: number; y: number; id: number } | null = null;
  let ghost: HTMLElement | null = null;

  function down(e: PointerEvent) {
    if (from || e.button !== 0 || e.pointerType === 'touch') return;
    // Approva/Nega inside a node of the list are not handles.
    const control = (e.target as Element).closest('button, a, input, textarea');
    if (control && control !== el) return;
    from = { x: e.clientX, y: e.clientY, id: e.pointerId };
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', up);
    window.addEventListener('pointercancel', stop);
    window.addEventListener('blur', stop);
    window.addEventListener('keydown', key, true);
  }

  function move(e: PointerEvent) {
    if (!from || e.pointerId !== from.id) return;
    if (!ghost) {
      if (Math.hypot(e.clientX - from.x, e.clientY - from.y) < DRAG_FROM_PX) return;
      if (!handoffs.startDrag(nodeId)) return stop();
      ghost = lift(el);
      // Keeps the events coming when the pointer leaves the small window.
      if (el.isConnected) el.setPointerCapture(from.id);
    }
    ghost.style.translate = `${e.clientX}px ${e.clientY}px`;
    handoffs.dragOver(under(e));
    el.style.cursor = handoffs.drag?.target ? 'copy' : 'grabbing';
  }

  function up(e: PointerEvent) {
    if (!from || e.pointerId !== from.id) return;
    if (ghost) {
      swallowClick(false);
      handoffs.drop(under(e));
    }
    stop();
  }

  function key(e: KeyboardEvent) {
    if (e.key !== 'Escape' || !ghost) return;
    // Only the drag ends: the pill stays as it is.
    e.preventDefault();
    e.stopPropagation();
    swallowClick(true);
    stop();
  }

  function stop() {
    if (ghost) handoffs.cancelDrag();
    ghost?.remove();
    ghost = from = null;
    el.style.cursor = '';
    window.removeEventListener('pointermove', move);
    window.removeEventListener('pointerup', up);
    window.removeEventListener('pointercancel', stop);
    window.removeEventListener('blur', stop);
    window.removeEventListener('keydown', key, true);
  }

  el.addEventListener('pointerdown', down);
  return {
    destroy() {
      stop();
      el.removeEventListener('pointerdown', down);
    },
  };
}

/** The release at the end of a drag is not a click on the bird. `held`: the button is still down (Esc). */
function swallowClick(held: boolean) {
  const eat = (e: MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
  };
  const done = () => {
    window.removeEventListener('click', eat, true);
    window.removeEventListener('pointerdown', done, true);
  };
  window.addEventListener('click', eat, { capture: true, once: true });
  // The click comes right after the release, or never.
  if (held) window.addEventListener('pointerup', () => setTimeout(done), { capture: true, once: true });
  else setTimeout(done);
  window.addEventListener('pointerdown', done, true);
}

/** The bird that follows the pointer: a still copy of the avatar, over everything. */
function lift(el: HTMLElement): HTMLElement {
  const copy = document.createElement('canvas');
  const bird = el.querySelector('canvas');
  copy.width = bird?.width ?? 1;
  copy.height = bird?.height ?? 1;
  if (bird) copy.getContext('2d')?.drawImage(bird, 0, 0);
  Object.assign(copy.style, {
    position: 'fixed', left: '-16px', top: '-14px', width: '32px', height: '27px', zIndex: '99', pointerEvents: 'none', imageRendering: 'pixelated',
  });
  document.body.append(copy);
  return copy;
}
