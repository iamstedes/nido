// A voice layer without engines, behind the same interface as the core's.
// It keeps the draft, sends it through the desk transport (POST …/text)
// and plays "speaking" and "reading" with timers. Used in a browser, in
// tests, and inside the app while the core has no voice commands yet.
// With engines 'off' (the default) push-to-talk reports that dictation is
// not available; with 'ready' it turns the next transcript into a draft.

import type { TextRequest, TextResult } from '$contract/desk-api';
import { DeskError } from '$lib/desk/transport';
import { DEFAULT_PTT, type EngineState, type VoiceApi, type VoiceDraft, type VoiceHandlers, type VoiceSettings, type VoiceSnapshot, type VoiceStatus } from './voice';

export interface FakeVoiceOptions {
  sendText(nodeId: string, req: TextRequest): Promise<TextResult>;
  engines?: EngineState;
  /** Whether only a preview of the node's answer is known. */
  preview?(nodeId: string): boolean;
  /** What push-to-talk "hears": the text and the recipient it names (null: none, or not unique). */
  transcript?(): { text: string; nodeId: string | null; target?: string | null };
  /** The sentence for "Dimmi lo stato". */
  statusText?(nodeId: string | null): string;
  /** How long reading an answer lasts. */
  readMs?: number;
  /** Dictation's error message when there are no engines. */
  noEngineMessage?: string;
}

export class FakeVoice implements VoiceApi {
  readonly kind = 'fake' as const;
  private h: VoiceHandlers | null = null;
  private st: VoiceStatus;
  private ptt_ = DEFAULT_PTT;
  private d: VoiceDraft | null = null;
  private reading: { nodeId: string; preview: boolean; timer: ReturnType<typeof setTimeout> } | null = null;
  private listening = false;

  constructor(private o: FakeVoiceOptions) {
    const e = o.engines ?? 'off';
    this.st = { tts: e, stt: e, announcements: false, voiceApprovals: false, ptt: DEFAULT_PTT };
  }

  /** The draft as the fake core holds it (for tests). */
  get draft(): VoiceDraft | null {
    return this.d;
  }

  async start(h: VoiceHandlers): Promise<VoiceSnapshot> {
    this.h = h;
    return { status: { ...this.st }, draft: this.d && { ...this.d }, ptt: this.ptt_ };
  }

  async settings(s: VoiceSettings): Promise<void> {
    this.ptt_ = s.ptt;
    this.st = { ...this.st, announcements: s.announcements, voiceApprovals: s.voiceApprovals, ptt: s.ptt };
    this.h?.status({ ...this.st });
  }

  async downloadModel(): Promise<void> {
    this.setEngines('ready');
  }

  /** The selected node, as the core keeps it (for tests). */
  selected: string | null = null;

  async select(nodeId: string | null): Promise<void> {
    this.selected = nodeId;
  }

  async ptt(down: boolean): Promise<void> {
    if (down) {
      if (this.st.stt !== 'ready') {
        this.h?.listening({ state: 'error', message: this.o.noEngineMessage ?? 'dictation is not available' });
        return;
      }
      if (this.listening) return;
      this.listening = true;
      this.h?.listening({ state: 'start' });
      return;
    }
    if (!this.listening) return;
    this.listening = false;
    this.h?.listening({ state: 'end' });
    const heard = this.o.transcript?.();
    if (!heard || !heard.text.trim()) return;
    this.d = { text: heard.text, nodeId: heard.nodeId, target: heard.target ?? null, needsTarget: !heard.nodeId };
    this.h?.draft({ ...this.d });
  }

  async editDraft(text: string, nodeId: string): Promise<void> {
    if (this.d && this.d.nodeId && this.d.nodeId !== nodeId) throw new DeskError(409, 'the draft is for another recipient');
    this.d = text ? { text, nodeId: this.d?.nodeId ?? nodeId, target: this.d?.target ?? null, needsTarget: this.d?.needsTarget ?? false } : null;
  }

  async retargetDraft(nodeId: string): Promise<void> {
    if (this.d) this.d = { ...this.d, nodeId, target: null, needsTarget: false };
  }

  async sendDraft(): Promise<TextResult> {
    const d = this.d;
    if (!d || !d.text.trim()) throw new DeskError(409, 'no draft');
    if (!d.nodeId || d.needsTarget) throw new DeskError(409, 'choose a recipient first');
    let r: TextResult;
    try {
      r = await this.o.sendText(d.nodeId, { text: d.text, submit: true });
    } catch (e) {
      if (e instanceof DeskError && e.status === 404) {
        this.d = { ...d, needsTarget: true };
        this.h?.draft({ ...this.d });
      }
      throw e;
    }
    if (r.status === 'sent') {
      this.d = null;
      this.h?.draft(null);
    }
    return r;
  }

  /** From the UI: no echo on voice://draft, like the core. */
  async discardDraft(): Promise<void> {
    this.d = null;
  }

  async readAnswer(nodeId: string): Promise<{ preview: boolean }> {
    await this.stop();
    const preview = this.o.preview?.(nodeId) ?? false;
    const timer = setTimeout(() => {
      this.reading = null;
      this.h?.speaking({ nodeId, state: 'end' });
      this.h?.readback({ nodeId, state: 'end', preview });
    }, this.o.readMs ?? 4000);
    this.reading = { nodeId, preview, timer };
    this.h?.readback({ nodeId, state: 'start', preview });
    this.h?.speaking({ nodeId, state: 'start' });
    return { preview };
  }

  /** What was asked to be read aloud with `readText` (for tests). */
  readTexts: string[] = [];
  private textTimer: ReturnType<typeof setTimeout> | null = null;

  async readText(text: string): Promise<void> {
    await this.stop();
    this.readTexts.push(text);
    this.h?.speaking({ nodeId: null, state: 'start' });
    this.textTimer = setTimeout(() => {
      this.textTimer = null;
      this.h?.speaking({ nodeId: null, state: 'end' });
    }, this.o.readMs ?? 4000);
  }

  async stop(): Promise<void> {
    if (this.textTimer) {
      clearTimeout(this.textTimer);
      this.textTimer = null;
      this.h?.speaking({ nodeId: null, state: 'end' });
    }
    const r = this.reading;
    if (!r) return;
    clearTimeout(r.timer);
    this.reading = null;
    this.h?.speaking({ nodeId: r.nodeId, state: 'end' });
    this.h?.readback({ nodeId: r.nodeId, state: 'stopped', preview: r.preview });
  }

  async status(nodeId: string | null): Promise<string> {
    this.h?.speaking({ nodeId, state: 'start' });
    setTimeout(() => this.h?.speaking({ nodeId, state: 'end' }), 1500);
    return this.o.statusText?.(nodeId) ?? '';
  }

  /** Development aid: "say" something for a node (the avatar animation). */
  speak(nodeId: string | null, ms = 3000): void {
    this.h?.speaking({ nodeId, state: 'start' });
    setTimeout(() => this.h?.speaking({ nodeId, state: 'end' }), ms);
  }

  /** Development aid: a dictated draft arrives, as from the core. */
  dictate(d: VoiceDraft | null): void {
    this.d = d && { ...d };
    this.h?.draft(d && { ...d });
  }

  /** Development aid: several sessions match what was asked. */
  choose(nodeIds: string[]): void {
    this.h?.choose({ nodeIds });
  }

  /** Development aid: a send said aloud, with its outcome. */
  sentAloud(nodeId: string, result: TextResult | null, error: { status: number; message: string } | null = null): void {
    if (result?.status === 'sent') this.d = null;
    this.h?.sent({ nodeId, result, error });
    if (result?.status === 'sent') this.h?.draft(null);
  }

  /** Development aid: engines become ready, missing or off, with the reason the core gives. */
  setEngines(e: EngineState, sttError?: string, sttDownload = false): void {
    this.st = { ...this.st, tts: e, stt: e, sttError, sttDownload };
    this.h?.status({ ...this.st });
  }
}
