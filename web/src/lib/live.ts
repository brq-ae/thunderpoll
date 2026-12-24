import type { Outcome } from './autosave.svelte';
import { sync } from './clock.svelte';

export type Option = { id: number; label: string; letter: string };
// A plain question has no kind.
export type Kind = 'quiz' | 'typed' | 'board' | 'podium' | 'scale' | 'cloud' | 'text';
export type Poll = {
  id: number;
  question: string;
  options: Option[] | null;
  kind?: Kind;
  low?: string;
  high?: string;
  startsAt?: number;
  seconds?: number;
  strict?: boolean;
  // Once the answer is shown:
  cancelled?: boolean;
  correct?: number;
  accepted?: string[];
  right?: number;
  total?: number;
  final?: boolean;
};
export type Line = { id?: number; name: string; score: number; place: number };
export type Me = { name: string; rename?: boolean; more?: boolean; total: number; place?: number; points: number; right?: boolean };
export type Given = { text: string; n: number };
export type Word = { text: string; n: number; hidden?: boolean; held?: boolean };
export type Asked = { id: number; text: string; name?: string; likes: number; state?: 'waiting' | 'live' | 'hidden'; held?: boolean; suggested?: boolean };
export type Phase = 'soon' | 'ended' | 'waiting' | 'reading' | 'open' | 'closing' | 'shown' | 'hidden';
export type Listed = { id: number; question: string; phase: 'ready' | 'open' | 'shown' | 'hidden'; live: boolean; options: string[]; complete: boolean; kind?: Kind; correct: number; seconds?: number; strict?: boolean; low?: string; high?: string; ver: string };
// Asks the server to do something to the event.
// got hears the id of a question added, deleted or restored, or why it was refused.
export type Reply = { id?: number; problem?: string };
export type Act = (order: object, got?: (reply: Reply) => void) => Promise<Outcome>;
export type State = {
  v: number;
  now?: number;
  title: string;
  phase: Phase;
  poll?: Poll;
  results?: number[];
  answered?: number;
  people?: number;
  code?: string;
  closed?: boolean;
  stage?: 'draft' | 'live' | 'ended';
  lang?: 'en' | 'ar';
  endedAt?: number;
  rehearsal?: boolean;
  rehearses?: number;
  polls?: Listed[];
  board?: Line[];
  me?: Me;
  top?: Line[];
  given?: Given[];
  words?: Word[];
  qa?: 'open' | 'approve';
  questions?: Asked[];
  spotlight?: Asked;
  helper?: string;
  liked?: number[];
};
export type You = { poll: number; option: number; seq: number; text?: string };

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
      sync(s.now);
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
        sync(got.state.now);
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
