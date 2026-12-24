# Say Hi For Me web

Next.js App Router, React, strict TypeScript and Tailwind 4. The local gateway serves this app, the API (`/v1`), Supabase Auth (`/auth/v1`) and files from one origin. With a hosted project the browser talks directly to Supabase for authentication.

## Run it

| Command | What it does |
|---|---|
| `docker compose up -d --build web` (repo root) | Runs it behind the gateway at http://localhost:8088. Use this for anything that needs sign-in or the API. |
| `npm run dev` | Pages only, at http://localhost:3210. Nothing answers `/v1` or `/auth/v1` there. |
| `npm run lint`, `npm run typecheck`, `npm test`, `npm run build` | Checks. All four must pass. |
| `npm run generate` | Rebuilds `lib/api/schema.d.ts` from `contracts/openapi.yaml`. Dev, build and typecheck run it for you. Commit the result: the Docker build has no access to the contract. |

`/kitchen-sink` shows every component. It answers 404 when `APP_ENV` is `production`.

## Settings

Read when the server runs, never at build time, so one image serves every environment. The browser gets them from `/config.json`. **Everything in that file is public.** Do not use `NEXT_PUBLIC_*`.

| Variable | Meaning |
|---|---|
| `APP_ENV` | `development`, `staging` or `production`. Anything else counts as production. |
| `PUBLIC_AUTH_URL` | HTTPS project origin such as `https://PROJECT.supabase.co`. In development, leave empty for local Auth. |
| `PUBLIC_AUTH_ANON_KEY` | Supabase publishable key or legacy `anon` key. Required with a hosted project. Never use a secret or service role key. |
| `TURNSTILE_SITE_KEY` | Managed widget public key. The API verifies the resulting token before allowing member access. |
| `GOOGLE_ONLY` | Set to `true` to offer only Google sign-in. |
| `EMAIL_DELIVERY` | Set to `off` to hide email preferences on an in-app-only deployment. |
| `PUBLIC_FILES_URL` | Origin of member photos, added to the content security policy. Empty means this origin. |
| `BILLING_ENABLED` | `true` shows billing. |
| `TEST_MEMBERS` | `true` marks simulated members. Ignored in production. |

Staging and production require both Auth settings. If hosted credentials are missing or invalid, `/config.json` returns 503. The browser stores each hosted project’s session separately. Switching to a new project requires signing in again. See [Supabase setup](../../docs/operations.md#supabase) for email callbacks and server configuration.

Both account screens offer Google through Supabase. The browser checks the project’s public Auth settings when the member chooses Google. If Google is unavailable, email remains available only where configured. Google returns to Supabase at `https://PROJECT.supabase.co/auth/v1/callback`. Supabase then redirects to Say Hi For Me at `/auth/confirm?flow=google`. The tab that started the flow exchanges the one-time code using PKCE. Where email sign-in is enabled, confirmation and password reset can be completed on another device.

In production the web service points both public origins to `https://sayhiforme.com`. Browser requests pass through Cloudflare and the private gateway. Only the API and worker use the hosted Supabase origin directly. See [operations](../../docs/operations.md).

## Add a feature

Each route in `app/(member)` is a thin file that sets the title and renders a screen from `features/<name>`. The placeholders are in place, so most features only touch their own folder.

1. **Screen.** Replace the placeholder in `features/<name>`. Wrap it in `<Page title>`. The member guard, navigation and realtime connection are already around it.
2. **Read.** Start the query key with one from `lib/api/keys.ts`. Realtime events refetch by that first segment, so the screen stays live with no further code.

   ```tsx
   const discoveries = useQuery({
     queryKey: [...keys.discoveries, { status }],
     queryFn: ({ signal }) => call(api.GET('/v1/discoveries', { signal })),
   })
   ```

3. **Write.** Use `useMutation`, then invalidate the same key. `call()` throws an `ApiError`; `errorMessage(error)` turns it into words for the member.
4. **Every state.** `<Loading>` or `<Skeleton>`, `<ErrorState>` with a retry, `<EmptyState>` that says why it is empty and what fills it.
5. **Test.** Unit tests sit beside the code. Flows go in `e2e/tests`.

Useful hooks: `useMe()` (profile, onboarding step, unread counts), `useSession()`, `useRealtimeEvent(type, listener)` for effects such as movement, `useRealtimeStatus()`, `useArt()`, `useToast()`, `useOnline()`.

Realtime events carry ids only. Read the content again over REST.

## Rules for the interface

- Say exactly what will happen. A button names its action; a choice states its consequence.
- No dropdowns. ESLint rejects `<select>`. Use `ChoiceGroup`, `Segmented`, `Tabs` or a `Sheet`.
- Use `ConfirmAction` for anything that cannot be undone, and name what is lost.
- Import components from `@/components` and colours from the tokens in `app/globals.css`.
- Keep content clear of `--shell-top`, `--shell-bottom` and `--shell-left` on full-screen pages.
- A sheet that has its own address should open and close with `router.replace`, so Back leaves the page.
- Motion must have a reduced-motion version. Test at 320 px and with only a keyboard.

## Art

`/art/manifest.json` lists all art, and any entry may be missing. `<Avatar avatar accent crop size>` picks the right file and falls back to the default look. `<Scene scene focus>` covers its parent with a painting; place children on it with `style={at(x, y)}`. `at` lives in its own file because server components call it.

## Content security policy

`proxy.ts` sends a policy with a new nonce for each page, so pages render on request. Inline scripts, `eval` and other origins are blocked. PixiJS compiles shaders with `eval` by default: import `pixi.js/unsafe-eval` before creating a renderer. Despite its name, that module removes the need for `eval`.

## Sign-in links

Every email link lands on `/auth/confirm`, with `flow=signup` or `flow=recovery`. The page handles expired and used links, and offers a new one. Email templates and redirect settings belong to the auth server.
