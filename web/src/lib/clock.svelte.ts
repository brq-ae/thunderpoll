// The server's time, so a countdown is right even if this device's clock is not.
let ahead = 0;
export const sync = (now?: number) => {
  if (now) ahead = now - Date.now();
};

export class Clock {
  now = $state(Date.now() + ahead);
  constructor(needed: () => boolean) {
    $effect(() => {
      if (!needed()) return;
      const tick = () => (this.now = Date.now() + ahead);
      tick();
      const timer = setInterval(tick, 200);
      return () => clearInterval(timer);
    });
  }
}
