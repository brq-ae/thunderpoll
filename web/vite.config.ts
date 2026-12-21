import { svelte } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vite';

// Separate pages, so a phone never downloads the host's or big screen's code.
// No inlined files: the security policy only allows files served by the app.
export default defineConfig({
  plugins: [svelte()],
  build: {
    assetsInlineLimit: 0,
    target: 'es2022',
    rolldownOptions: { input: ['home.html', 'phone.html', 'host.html', 'event.html', 'screen.html', 'privacy.html', 'helper.html'] },
  },
});
