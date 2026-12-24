// The voice layer as the UI sees it: the events and commands of
// docs/desk-voice-app.md. Inside the app the Rust core
// (src-tauri/src/voice/) implements it (tauri-voice.ts); in a browser, in
// tests, or while the core has no voice commands yet, FakeVoice does
// (fake-voice.ts). The UI only sees this interface.

import type { TextResult } from '$contract/desk-api';

/** voice://speaking. `nodeId` is null for a sentence about the whole project. */
export interface SpeakingEvent {
  nodeId: string | null;
  state: 'start' | 'end';
}

/** voice://draft: the dictated draft changed (null: sent or discarded). */
export interface VoiceDraft {
  text: string;
  nodeId: string | null;
  /** The recipient as said or shown; null: the UI names it from the tree. */
  target: string | null;
  /** The recipient is gone or not unique: ask the user to pick one again. */
  needsTarget: boolean;
}

/** voice://listening: push-to-talk pressed, released, or failed. */
export interface ListeningEvent {
  state: 'start' | 'end' | 'error';
  message?: string;
}

/** voice://readback: reading an answer aloud. */
export interface ReadbackEvent {
  nodeId: string;
  state: 'start' | 'end' | 'stopped';
  /** Only a preview of the answer is known (Answer.complete false). */
  preview: boolean;
}

export type EngineState = 'ready' | 'missing' | 'off';

/** voice://status: the engines and the announcements switch. */
export interface VoiceStatus {
  tts: EngineState;
  stt: EngineState;
  announcements: boolean;
  voiceApprovals: boolean;
  /** The shortcut registered now, "" for none. */
  ptt: string;
  /** Why the shortcut is not registered (not valid, already taken). */
  pttError?: string;
  /**
   * Why dictation is not ready (no model, model hash not pinned, no
   * microphone…), or what the core is doing meanwhile (preparing the model).
   */
  sttError?: string;
  /** The model is not on this computer: `downloadModel` would fetch it. */
  sttDownload?: boolean;
}

/**
 * The result of a send through the voice core: the daemon's TextResult plus,
 * with `fallback: clipboard`, whether the core copied the text itself.
 * Without `copied` (an older core, or the fake) the UI copies.
 */
export type VoiceTextResult = TextResult & { copied?: boolean; copyError?: string };

/** voice://choose: "a che punto siamo con X?" matched several sessions. */
export interface ChooseEvent {
  nodeIds: string[];
}

/** voice://sent: the outcome of a send said aloud ("invia"), which no command returns. */
export interface SentEvent {
  nodeId: string;
  result: VoiceTextResult | null;
  error: { status: number; message: string } | null;
}

/** voice_settings. Spoken approvals stay off for the pilot. */
export interface VoiceSettings {
  announcements: boolean;
  voiceApprovals: boolean;
  /** The global push-to-talk shortcut, as a Tauri accelerator ("CommandOrControl+Shift+Space"). */
  ptt: string;
}

/** voice_snapshot: what was there before the listeners were up. */
export interface VoiceSnapshot {
  status: VoiceStatus;
  draft: VoiceDraft | null;
  ptt: string;
}

export interface VoiceHandlers {
  speaking(e: SpeakingEvent): void;
  draft(d: VoiceDraft | null): void;
  listening(e: ListeningEvent): void;
  readback(e: ReadbackEvent): void;
  status(s: VoiceStatus): void;
  choose(e: ChooseEvent): void;
  sent(e: SentEvent): void;
}

export interface VoiceApi {
  /** 'tauri': the core's voice; 'fake': no engines (browser, tests, core not ready). */
  readonly kind: 'tauri' | 'fake';
  start(h: VoiceHandlers): Promise<VoiceSnapshot>;
  settings(s: VoiceSettings): Promise<void>;
  /** Fetches the transcription model. Only when the person asks: nothing else downloads it. */
  downloadModel(): Promise<void>;
  /** The node selected in the deck: the global shortcut dictates to it, reads it, says its state. */
  select(nodeId: string | null): Promise<void>;
  ptt(down: boolean): Promise<void>;
  /** The draft's text, edited by hand, for this recipient (it never moves the draft to another one). */
  editDraft(text: string, nodeId: string): Promise<void>;
  /** The user's explicit choice of a new recipient. */
  retargetDraft(nodeId: string): Promise<void>;
  /** Explicit send. Throws DeskError (404: the recipient is gone; 409: no recipient chosen). */
  sendDraft(): Promise<VoiceTextResult>;
  discardDraft(): Promise<void>;
  readAnswer(nodeId: string): Promise<{ preview: boolean }>;
  /** Reads a text the person asked to hear (the summary). A sentence about the project, never an answer of an agent. */
  readText(text: string): Promise<void>;
  stop(): Promise<void>;
  /** Says the state of a session (or of the project) and returns the sentence, to show it too. */
  status(nodeId: string | null): Promise<string>;
}

export const DEFAULT_PTT = 'CommandOrControl+Shift+Space';
