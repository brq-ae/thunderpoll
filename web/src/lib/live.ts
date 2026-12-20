import type { Outcome } from './autosave.svelte';

export type Option = { id: number; label: string; letter: string };
export type Poll = { id: number; question: string; options: Option[] };
export type Phase = 'soon' | 'ended' | 'waiting' | 'open' | 'closing' | 'shown' | 'hidden';
export type Listed = { id: number; question: string; phase: 'ready' | 'open' | 'shown' | 'hidden'; live: boolean; options: string[]; complete: boolean };
// Asks the server to do something to the event.
export type Act = (order: object) => Promise<Outcome>;
export type State = {
  v: number;
  title: string;
  phase: Phase;
  poll?: Poll;
  results?: number[];
  answered?: number;
  people?: number;
  code?: string;
  stage?: 'draft' | 'live' | 'ended';
  lang?: 'en' | 'ar';
  endedAt?: number;
  rehearsal?: boolean;
  rehearses?: number;
  polls?: Listed[];
};
export type You = { poll: number; option: number; seq: number };

type Handlers = { state: (s: State) => void; you?: (y: You) => void; online?: (ok: boolean) => void };

export const pause = (ms: number) => new Promise((done) => setTimeout(done, ms));

const SILENT = 35_000; // the server sends something at least every 15 seconds

// Follows an event through the live channel. If that brings nothing for five
// seconds, it also asks every two seconds until the channel works again.
export function follow(base: string, on: Handlers): () => void {
  let source: EventSource | undefined;
  let opened = 0;
  let heard = 0; // last time the live channel said anything
  let version = 0;
  let asking = false;
  let stopped = false;

  function open() {
    source?.close();
    if (stopped) return;
    opened = Date.now();
    heard = 0;
    const mine = new EventSource(`${base}/live`);
    source = mine;
    const alive = () => {
      heard = Date.now();
      on.online?.(true);
    };
    mine.addEventListener('beat', alive);
    mine.addEventListener('you', (e) => {
      alive();
      on.you?.(JSON.parse(e.data));
    });
    mine.addEventListener('state', (e) => {
      alive();
      const s: State = JSON.parse(e.data);
      version = s.v;
      on.state(s);
    });
    mine.onerror = () => {
      if (source !== mine) return;
      heard = 0;
      // The browser retries by itself unless it got an error page instead.
      if (mine.readyState === EventSource.CLOSED) setTimeout(() => source === mine && open(), 1000 + Math.random() * 3000);
    };
  }

  async function ask() {
    if (asking) return;
    asking = true;
    try {
      const res = await fetch(`${base}/state`, { signal: AbortSignal.timeout(8000) });
      if (!res.ok) throw new Error(res.statusText);
      const got: { state: State; you?: You } = await res.json();
      on.online?.(true);
      // An answer that took the slow road must not replace something newer.
      if (got.state.v >= version) {
        version = got.state.v;
        if (got.you) on.you?.(got.you);
        on.state(got.state);
      }
    } catch {
      if (!heard) on.online?.(false);
    }
    await pause(1500 + Math.random() * 1000);
    asking = false;
  }

  const watch = setInterval(() => {
    const now = Date.now();
    if (heard ? now - heard > SILENT : now - opened > SILENT) open();
    if (!heard && now - opened > 5000) ask();
  }, 500);

  // Phones freeze the page while locked, so catch up the moment they wake.
  const wake = () => {
    if (document.visibilityState === 'visible' && (!heard || Date.now() - heard > 16_000)) {
      open();
      ask();
    }
  };
  document.addEventListener('visibilitychange', wake);
  window.addEventListener('pageshow', wake);
  window.addEventListener('online', wake);
  open();

  return () => {
    stopped = true;
    source?.close();
    clearInterval(watch);
    document.removeEventListener('visibilitychange', wake);
    window.removeEventListener('pageshow', wake);
    window.removeEventListener('online', wake);
  };
}
