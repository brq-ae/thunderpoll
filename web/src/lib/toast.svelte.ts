// A short message at the bottom of the page, with an optional way back. It
// waits while the pointer or the keyboard is on it, so nobody loses the button
// on the way to it.
type Toast = { text: string; undo?: () => void; label?: string };

let shown = $state<Toast>();
let timer: ReturnType<typeof setTimeout>;
let held = false;

function later() {
  clearTimeout(timer);
  if (!held && shown) timer = setTimeout(() => (shown = undefined), shown.undo ? 10_000 : 4000);
}

export const toast = {
  get now() {
    return shown;
  },
  // label names the button; it says Undo unless told otherwise.
  show(text: string, undo?: () => void, label?: string) {
    shown = { text, undo, label };
    later();
  },
  clear() {
    clearTimeout(timer);
    held = false;
    shown = undefined;
  },
  // While held, the message stays; let go, and it waits its full time again.
  hold(on: boolean) {
    held = on;
    if (on) clearTimeout(timer);
    else later();
  },
};
