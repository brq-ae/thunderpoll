// A short message at the bottom of the page, with an optional way back.
type Toast = { text: string; undo?: () => void };

let shown = $state<Toast>();
let timer: ReturnType<typeof setTimeout>;

export const toast = {
  get now() {
    return shown;
  },
  show(text: string, undo?: () => void) {
    shown = { text, undo };
    clearTimeout(timer);
    timer = setTimeout(() => (shown = undefined), undo ? 10_000 : 4000);
  },
  clear() {
    clearTimeout(timer);
    shown = undefined;
  },
};
