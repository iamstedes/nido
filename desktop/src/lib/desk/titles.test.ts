import { describe, expect, it } from 'vitest';
import { attentionTitle, permissionTitle } from './titles';
import { node, session, tree } from './fixtures';
import type { PermissionRequest } from '$contract/desk-api';

const req = (over: Partial<PermissionRequest>): PermissionRequest => ({
  id: 'pr_1', nodeId: 'c:1', sessionKey: 'c:1', harness: 'claude', tool: 'Bash', title: 'run this command?',
  detail: 'npm test', context: '', createdAt: '2026-12-10T14:34:24Z', expiresAt: '2026-12-10T14:35:09Z', state: 'open', ...over,
});

describe('permission titles in Italian', () => {
  it('composes the title from the tool, not from the daemon', () => {
    expect(permissionTitle('Bash')).toBe('Vuole eseguire un comando');
    expect(permissionTitle('Edit')).toBe('Vuole modificare un file');
    expect(permissionTitle('apply_patch')).toBe('Vuole modificare un file');
    expect(permissionTitle('WebFetch')).toBe('Vuole aprire una pagina web');
    expect(permissionTitle('mcp__tracker__create_issue')).toBe('Vuole usare lo strumento create_issue di tracker');
    expect(permissionTitle('SomethingNew')).toBe('Vuole usare SomethingNew');
    expect(permissionTitle(undefined)).toBe('Chiede un permesso');
  });

  it('a permission without a PermissionRequest (Notification only) keeps its text visible', () => {
    const n = node('c:1', { state: 'needs_attention', attention: { kind: 'permission', title: 'claude needs your permission to use Bash', detail: '', context: '' } });
    expect(attentionTitle(tree([session('c:1', [n])]), n)).toBe('Chiede un permesso: claude needs your permission to use Bash');
    const empty = node('c:2', { state: 'needs_attention', attention: { kind: 'permission', title: '', detail: '', context: '' } });
    expect(attentionTitle(tree([session('c:2', [empty])]), empty)).toBe('Chiede un permesso');
  });

  it('a waiting node shows the Italian title of its request; a question stays as asked', () => {
    const n = node('c:1', { state: 'needs_attention', attention: { kind: 'permission', title: 'run this command?', detail: 'npm test', context: '', requestId: 'pr_1' } });
    const t = tree([session('c:1', [n])], { permissions: [req({})] });
    expect(attentionTitle(t, n)).toBe('Vuole eseguire un comando');
    // The request is gone: an Italian title, with the daemon's text after it (it is all there is).
    expect(attentionTitle(tree([session('c:1', [n])]), n)).toBe('Chiede un permesso: run this command?');
    const q = node('c:2', { state: 'needs_attention', attention: { kind: 'question', title: 'Quale database usiamo?', detail: '', context: '' } });
    expect(attentionTitle(t, q)).toBe('Quale database usiamo?');
  });

  it('writes the daemon\'s "the turn failed" in Italian and leaves other error titles as they come', () => {
    const failed = node('c:1', { state: 'needs_attention', attention: { kind: 'error', title: 'the turn failed', detail: 'model_not_found', context: '' } });
    expect(attentionTitle(tree([session('c:1', [failed])]), failed)).toBe('Il turno non è riuscito');
    const other = node('c:2', { state: 'needs_attention', attention: { kind: 'error', title: 'disk full', detail: '', context: '' } });
    expect(attentionTitle(tree([session('c:2', [other])]), other)).toBe('disk full');
    const bare = node('c:3', { state: 'needs_attention', attention: { kind: 'error', title: '', detail: '', context: '' } });
    expect(attentionTitle(tree([session('c:3', [bare])]), bare)).toBe('Errore');
  });
});
