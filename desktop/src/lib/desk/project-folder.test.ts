import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ProjectFolder } from './project-folder.svelte';
import { DeskStore } from './store.svelte';
import { DeskError, type DeskTransport } from './transport';

let store: DeskStore;
let folder: ProjectFolder;
const chooseFolder = vi.fn<(from: string) => Promise<string | null>>();
const openSession = vi.fn();

beforeEach(() => {
  vi.resetAllMocks();
  store = new DeskStore({
    kind: 'tauri', nativeFocus: false, chooseFolder, openSession,
  } as unknown as DeskTransport);
  folder = new ProjectFolder(store);
});

describe('the folder of a new session', () => {
  it('chosen: it fills the field unchanged, and no session opens', async () => {
    folder.path = ' /home/user/dev ';
    for (const path of ['/home/user/My project ', '/home/user/perché', 'C:\\', '\\\\server\\share\\My project']) {
      chooseFolder.mockResolvedValueOnce(path);
      await folder.choose();
      expect([folder.path, folder.cwd]).toEqual([path, path]);
    }
    // The window starts from what the field held.
    expect(chooseFolder.mock.calls.slice(0, 2)).toEqual([['/home/user/dev'], ['/home/user/My project ']]);
    expect(openSession).not.toHaveBeenCalled();
    folder.path += ' ';
    expect(folder.cwd).toBe('\\\\server\\share\\My project');
  });

  it('cancelled: the field stays as it was', async () => {
    folder.path = '/home/user/typed ';
    chooseFolder.mockResolvedValueOnce(null);
    await folder.choose();
    expect(folder.path).toBe('/home/user/typed ');
    expect(openSession).not.toHaveBeenCalled();
  });

  it('an error from the system reaches the panel, and the button works again', async () => {
    folder.path = '/home/user/typed';
    chooseFolder.mockRejectedValueOnce(new DeskError(0, 'no window'));
    await expect(folder.choose()).rejects.toThrow('no window');
    expect([folder.path, store.choosingFolder]).toEqual(['/home/user/typed', false]);
    chooseFolder.mockResolvedValueOnce('/home/user/other');
    await folder.choose();
    expect(folder.path).toBe('/home/user/other');
  });

  it('one window at a time, and the pill knows while it is open', async () => {
    let answer!: (path: string | null) => void;
    chooseFolder.mockReturnValueOnce(new Promise((res) => { answer = res; }));
    const first = folder.choose();
    expect(store.choosingFolder).toBe(true);
    await folder.choose();
    expect(chooseFolder).toHaveBeenCalledTimes(1);
    answer('/home/user/dev');
    await first;
    expect([folder.path, store.choosingFolder]).toEqual(['/home/user/dev', false]);
  });
});
