import type { DeskStore } from './store.svelte';

/** The folder of a new session: typed, one of the recent ones, or chosen in the system's folder window. */
export class ProjectFolder {
  path = $state('');
  #chosen = $state('');

  constructor(private store: Pick<DeskStore, 'chooseFolder'>) {}

  /** What to open: the blanks around typed text go, a chosen folder stays as the system gave it. */
  get cwd(): string {
    return this.path === this.#chosen ? this.path : this.path.trim();
  }

  /** Cancelling changes nothing; throws when the window could not do its work. */
  async choose(): Promise<void> {
    const chosen = await this.store.chooseFolder(this.cwd);
    if (chosen !== null) this.path = this.#chosen = chosen;
  }
}
