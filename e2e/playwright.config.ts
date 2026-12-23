import { defineConfig, devices } from '@playwright/test'

const baseURL = process.env.BASE_URL ?? 'http://localhost:8088'
// Software rendering of the World would otherwise keep every core busy.
const args = process.platform === 'darwin' ? ['--use-angle=metal', '--enable-gpu'] : []

// Two runs at once would otherwise delete each other's traces. Workers inherit this name.
process.env.RUN_NAME ??= String(process.pid)

export default defineConfig({
  outputDir: `test-results/${process.env.RUN_NAME}`,
  testDir: './tests',
  // The suite shares one machine and one stack. Raise it with --workers.
  workers: 2,
  fullyParallel: true,
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 1 : 0,
  timeout: 45_000,
  expect: { timeout: 10_000 },
  reporter: process.env.CI ? [['github'], ['html', { open: 'never' }]] : 'list',
  use: { baseURL, trace: 'retain-on-failure', screenshot: 'only-on-failure', launchOptions: { args } },
  projects: [
    { name: 'phone', use: { ...devices['Desktop Chrome'], viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true } },
    { name: 'desktop', use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 900 } } },
  ],
})
