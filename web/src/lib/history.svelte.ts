import { t } from '../i18n';
import { toast } from './toast.svelte';

// What came of asking the server to take a step back or forward.
export type Result = 'ok' | 'changed' | 'refused' | 'offline';

// One thing the host did that can be taken back, and done again.
export type Step = {
  done: () => string; // said after doing it, and after doing it again
  undone: () => string; // said after taking it back
  undo: () => Promise<Result>;
  redo: () => Promise<Result>;
};

const MOST = 50;
let back: Step[] = [];
let forward: Step[] = [];
// Quick presses wait their turn, so three presses are three steps.
let line: Promise<void> = Promise.resolve();
const queue = (job: () => Promise<void>) => (line = line.then(job));

// A restored question may come back under a new id; older steps follow it.
const renamed = new Map<number, number>();
export function now(id: number) {
  while (renamed.has(id)) id = renamed.get(id)!;
  return id;
}
export function moved(from: number, to: number) {
  if (from !== to) renamed.set(from, to);
}

export const history = {
  // Remembers a step. Said aloud with an Undo button unless quiet.
  did(step: Step, quiet = false) {
    back.push(step);
    if (back.length > MOST) back.shift();
    forward = [];
    if (!quiet) toast.show(step.done(), history.undo);
  },
  // An action still on its way counts: Undo waits for it, then takes it back.
  wait<T>(job: Promise<T>): Promise<T> {
    queue(() => job.then(() => undefined, () => undefined));
    return job;
  },
  undo: () => queue(() => run(back, forward, 'undo')),
  redo: () => queue(() => run(forward, back, 'redo')),
  // Ctrl+Z and Ctrl+Shift+Z (⌘ on a Mac), except while typing, where they
  // keep undoing the typing.
  keys(e: KeyboardEvent) {
    if (!(e.ctrlKey || e.metaKey) || e.altKey || typing(e.target)) return;
    const key = e.key.toLowerCase();
    if (key === 'z' && !e.shiftKey) history.undo();
    else if ((key === 'z' && e.shiftKey) || (key === 'y' && !e.shiftKey)) history.redo();
    else return;
    e.preventDefault();
  },
};

async function run(from: Step[], to: Step[], way: 'undo' | 'redo') {
  const step = from.pop();
  if (!step) return toast.show(t(way === 'undo' ? 'nothingToUndo' : 'nothingToRedo'));
  const got = await step[way]().catch((): Result => 'offline');
  if (got === 'ok') {
    to.push(step);
    if (way === 'undo') toast.show(step.undone(), history.redo, t('redo'));
    else toast.show(step.done(), history.undo);
  } else if (got === 'offline') {
    from.push(step); // try again once there is a connection
    toast.show(t('noConnection'));
  } else {
    toast.show(t(got === 'changed' ? 'changedElsewhere' : 'cannotUndo'));
  }
}

function typing(el: EventTarget | null) {
  if (el instanceof HTMLTextAreaElement || (el instanceof HTMLElement && el.isContentEditable)) return true;
  return el instanceof HTMLInputElement && !['checkbox', 'radio', 'button', 'submit', 'reset', 'range', 'color', 'file'].includes(el.type);
}
