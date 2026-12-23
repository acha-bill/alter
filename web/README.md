# Alter web

The foundation is a static landing page served by the Next.js App Router. It uses TypeScript and Tailwind CSS. No API, account or environment variables are required.

Use Node.js 22.18 or later in the 22.x series and npm 10. From this directory, run

```sh
npm ci
npm run dev
```

Open [localhost:3000](http://localhost:3000). Edit [app/page.tsx](app/page.tsx) to change the landing page.

## Verify

Stop the development server before running the production build.

```sh
npm run lint
npm run typecheck
npm run build
npm start
```

The production server uses the same URL. Check that the page shows the Alter heading and a brief description.

## Browser smoke tests

From a fresh checkout, enter the web directory and run

```sh
npm ci
npx playwright install chromium --only-shell
npm run build
npm run test:smoke
```

On a fresh Linux runner, use `npx playwright install --with-deps chromium --only-shell` for the browser installation step to include system libraries.

Playwright starts and stops the production server on port 3100. Leave that port free and rebuild after source changes. Tests run at phone (390 × 844) and desktop (1440 × 900) sizes. Failures save screenshots under `test-results/`.

To test a server that is already running, set its address:

```sh
BASE_URL=http://127.0.0.1:3000 npx playwright test chat
```
