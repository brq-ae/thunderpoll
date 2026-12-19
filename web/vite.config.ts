import { svelte } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vite';

// No inlined files: the security policy only allows files served by the app.
export default defineConfig({
  plugins: [svelte()],
  build: { assetsInlineLimit: 0, target: 'es2022' },
});
