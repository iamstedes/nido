// The voice inside the app: the core's voice://… events and voice_…
// commands (docs/desk-voice-app.md).

import { invoke } from '@tauri-apps/api/core';
import { listen } from '@tauri-apps/api/event';
import { DeskError } from '$lib/desk/transport';
import type {
  ChooseEvent, ListeningEvent, VoiceTextResult, ReadbackEvent, SentEvent, SpeakingEvent, VoiceApi, VoiceDraft, VoiceHandlers, VoiceSettings, VoiceSnapshot,
  VoiceStatus,
} from './voice';

async function call<T>(cmd: string, args?: Record<string, unknown>): Promise<T> {
  try {
    return await invoke<T>(cmd, args);
  } catch (e) {
    const err = e as { status?: number; message?: string } | string;
    if (typeof err === 'string') throw new DeskError(0, err);
    throw new DeskError(err.status ?? 0, err.message ?? String(e));
  }
}

/** The core's voice, or null when it has no voice commands (an older core). */
export async function probeTauriVoice(): Promise<TauriVoice | null> {
  try {
    await invoke('voice_snapshot');
    return new TauriVoice();
  } catch {
    return null;
  }
}

export class TauriVoice implements VoiceApi {
  readonly kind = 'tauri' as const;

  async start(h: VoiceHandlers): Promise<VoiceSnapshot> {
    await Promise.all([
      listen<SpeakingEvent>('voice://speaking', (e) => h.speaking(e.payload)),
      listen<VoiceDraft | null>('voice://draft', (e) => h.draft(e.payload)),
      listen<ListeningEvent>('voice://listening', (e) => h.listening(e.payload)),
      listen<ReadbackEvent>('voice://readback', (e) => h.readback(e.payload)),
      listen<VoiceStatus>('voice://status', (e) => h.status(e.payload)),
      listen<ChooseEvent>('voice://choose', (e) => h.choose(e.payload)),
      listen<SentEvent>('voice://sent', (e) => h.sent(e.payload)),
    ]);
    return call<VoiceSnapshot>('voice_snapshot');
  }

  settings(settings: VoiceSettings): Promise<void> {
    return call('voice_settings', { settings });
  }

  downloadModel(): Promise<void> {
    return call('voice_download_model');
  }

  select(nodeId: string | null): Promise<void> {
    return call('voice_select', { nodeId });
  }

  ptt(down: boolean): Promise<void> {
    return call('voice_ptt', { down });
  }

  editDraft(text: string, nodeId: string): Promise<void> {
    return call('voice_edit_draft', { text, nodeId });
  }

  retargetDraft(nodeId: string): Promise<void> {
    return call('voice_retarget_draft', { nodeId });
  }

  sendDraft(): Promise<VoiceTextResult> {
    return call('voice_send_draft');
  }

  discardDraft(): Promise<void> {
    return call('voice_discard_draft');
  }

  readAnswer(nodeId: string): Promise<{ preview: boolean }> {
    return call('voice_read_answer', { nodeId });
  }

  readText(text: string): Promise<void> {
    return call('voice_read_text', { text });
  }

  stop(): Promise<void> {
    return call('voice_stop');
  }

  status(nodeId: string | null): Promise<string> {
    return call<string>('voice_status', { nodeId });
  }
}
