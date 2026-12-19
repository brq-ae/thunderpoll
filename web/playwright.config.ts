import { defineConfig } from '@playwright/test';

const executablePath = process.env.CHROMIUM_PATH;

export default defineConfig({
  testDir: 'e2e',
  forbidOnly: !!process.env.CI,
  workers: 1,
  use: { baseURL: 'http://localhost:12103', launchOptions: executablePath ? { executablePath } : {} },
  webServer: {
    command: 'rm -rf test-results/data && ../bin/thunderpoll',
    env: { DEV: 'true', DATA_DIR: 'test-results/data' },
    url: 'http://localhost:12103/healthz',
    reuseExistingServer: false,
  },
});
