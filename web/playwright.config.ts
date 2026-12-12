import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: 'tests',
  timeout: 20_000,
  use: {
    baseURL: 'http://127.0.0.1:18081',
    channel: process.env.BROWSER_CHANNEL ?? 'chrome',
  },
  projects: [
    { name: 'desktop', use: { viewport: { width: 1366, height: 900 } } },
    { name: 'mobile', use: { viewport: { width: 375, height: 812 }, isMobile: true, hasTouch: true } },
  ],
  webServer: {
    command: 'go run ./cmd/laundry -schools configs/demo -db :memory: -demo-history -addr 127.0.0.1:18081',
    cwd: '..',
    url: 'http://127.0.0.1:18081/healthz',
    timeout: 90_000,
  },
})
