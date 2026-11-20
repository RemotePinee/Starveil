import { defineConfig, devices } from '@playwright/test';

/**
 * E2E：跑在构建产物上（dist），API 由 e2e/serve.mjs 提供。
 * 先 `npm run build`，再 `npm run e2e`；CI 里两步都做。
 */
export default defineConfig({
  testDir: './e2e',
  timeout: 30_000,
  fullyParallel: false,
  reporter: 'list',
  use: {
    baseURL: 'http://127.0.0.1:4175',
    trace: 'retain-on-failure',
  },
  webServer: {
    command: 'node e2e/serve.mjs',
    port: 4175,
    reuseExistingServer: !process.env.CI,
    timeout: 30_000,
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
});
