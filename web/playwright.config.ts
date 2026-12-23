import { defineConfig } from "@playwright/test";

// Set BASE_URL to test a server that is already running, such as npm run dev.
const external = process.env.BASE_URL;
const baseURL = external ?? "http://127.0.0.1:3100";

export default defineConfig({
  testDir: "./tests",
  fullyParallel: true,
  timeout: 60_000,
  forbidOnly: !!process.env.CI,
  use: {
    baseURL,
    browserName: "chromium",
    screenshot: "only-on-failure",
    // Drawing the World in software is slow, so use the GPU where headless Chromium can.
    launchOptions: { args: process.platform === "darwin" ? ["--use-angle=metal", "--enable-gpu"] : [] },
  },
  projects: [
    {
      name: "phone",
      use: {
        viewport: { width: 390, height: 844 },
        isMobile: true,
        hasTouch: true,
      },
    },
    {
      name: "desktop",
      use: { viewport: { width: 1440, height: 900 } },
    },
  ],
  webServer: external ? undefined : {
    command: "npm start -- --hostname 127.0.0.1 --port 3100",
    url: baseURL,
    reuseExistingServer: false,
  },
});
