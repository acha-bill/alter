# Alter web

Next.js App Router, React, strict TypeScript and Tailwind 4. The gateway serves this app, the API (`/v1`), the auth server (`/auth/v1`) and files from one origin.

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
| `PUBLIC_AUTH_URL` | Origin that serves `/auth/v1`. Empty means this origin. |
| `PUBLIC_AUTH_ANON_KEY` | Supabase publishable key. |
| `PUBLIC_FILES_URL` | Origin of member photos, added to the content security policy. Empty means this origin. |
| `BILLING_ENABLED` | `true` shows billing. |
| `TEST_MEMBERS` | `true` marks simulated members. Ignored in production. |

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
