import { untrack } from 'svelte';

export type Outcome = 'ok' | 'refused' | 'offline';

// Saves shortly after typing stops, and keeps trying while there is no signal.
export class Autosave {
  status = $state<'' | 'saving' | 'saved' | 'offline' | 'refused'>('');
  #send: () => Promise<Outcome>;
  #timer: ReturnType<typeof setTimeout> | undefined;
  #waiting = false;
  #running: Promise<void> | undefined;

  constructor(send: () => Promise<Outcome>) {
    this.#send = send;
    // Leaving the page with unsaved words asks first.
    $effect(() => {
      const ask = (e: BeforeUnloadEvent) => {
        if (this.#waiting || this.#running) e.preventDefault();
      };
      window.addEventListener('beforeunload', ask);
      return () => {
        window.removeEventListener('beforeunload', ask);
        untrack(() => this.flush());
      };
    });
  }

  touch = () => {
    this.#waiting = true;
    this.status = 'saving';
    clearTimeout(this.#timer);
    this.#timer = setTimeout(this.flush, 500);
  };

  // Resolves once everything typed so far was saved, or could not be.
  flush = async (): Promise<void> => {
    await this.#running;
    if (!this.#waiting) return;
    clearTimeout(this.#timer);
    this.#waiting = false;
    this.#running = this.#save();
    await this.#running;
  };

  async #save() {
    const got = await this.#send();
    this.#running = undefined;
    if (got === 'offline') {
      this.status = 'offline';
      this.#waiting = true;
      this.#timer = setTimeout(this.flush, 2000);
    } else if (!this.#waiting) {
      this.status = got === 'ok' ? 'saved' : 'refused';
    }
  }
}
