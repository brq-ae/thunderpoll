import { mount, type Component } from 'svelte';

// Draws the page from the data the server put inside it, replacing the plain
// version that was usable while this code was loading.
export function start(page: Component<any>): void {
  const props = JSON.parse(document.getElementById('boot')?.textContent || '{}');
  document.getElementById('first')?.remove();
  mount(page, { target: document.body, props });
}
