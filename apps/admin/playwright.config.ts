import { defineConfig } from '@playwright/test'
export default defineConfig({
  testDir: 'tests',
  use: { baseURL: 'http://127.0.0.1:4318', trace: 'off', screenshot: 'off', video: 'off' },
  webServer: {
    command: 'npm run preview -- --strictPort',
    url: 'http://127.0.0.1:4318',
    reuseExistingServer: false,
  },
  projects: [
    { name: 'desktop', use: { viewport: { width: 1400, height: 900 } } },
    { name: 'phone', use: { viewport: { width: 375, height: 810 }, isMobile: true, hasTouch: true } },
  ],
  workers: 2,
})
