# Architecture and conventions

[Product overview](PRODUCT.md) · [Tasks](tasks.md) · [API contract](../contracts/openapi.yaml)

One command runs the complete product: `docker compose up --build`, then open http://localhost:8088.

## Services

| Service | Role | Local host port |
|---|---|---|
| `gateway` | Caddy. `/auth/v1/*` to auth (prefix stripped), `/v1/*` and WebSockets to api, `/files/*` to storage, everything else to web | 8088 |
| `web` | Next.js, TypeScript, Tailwind and PixiJS | internal |
| `api` | Go REST and WebSocket server | internal |
| `worker` | Same Go image, `alter worker`. Runs River jobs | internal |
| `migrate` | Same Go image, `alter migrate`. Runs once before api, worker and auth | — |
| `db` | `postgis/postgis:17-3.5` | 127.0.0.1:55432 |
| `auth` | `supabase/gotrue`, the same server Supabase Auth hosts. Stores only credentials, in schema `auth` | internal |
| `storage` | MinIO, standing in for Railway Buckets | internal |
| `mail` | Mailpit. Catches every local email | 127.0.0.1:8026 |

Ports 3000, 3127, 3306, 3307, 5000 and 7000 are in use on the development machine. Do not bind them. Do not touch containers outside the `alter` compose project.

In hosted environments Supabase replaces `auth`, Railway PostgreSQL replaces `db`, Railway Buckets replaces `storage` and Resend replaces `mail`. Only environment variables change.

## Repository layout and ownership

```
contracts/openapi.yaml        orchestrator
apps/api/migrations/          orchestrator
apps/api/catalog/*.json       catalog task: question bank, archetypes, personalities, avatars, categories, districts
apps/api/cmd/alter/           platform task: subcommands api, worker, migrate, seed, healthcheck
apps/api/internal/platform/   platform task: config, db, httpx, auth, realtime, storage, jobs, testkit
apps/api/internal/<domain>/   one package per domain, owned by its task
apps/web/app/                 Next.js routes, thin
apps/web/features/<domain>/   screens and hooks for one domain, owned by its task
apps/web/components/          shared UI kit, web foundation task
apps/web/lib/                 API client, auth, realtime, web foundation task
apps/web/world/               PixiJS World renderer, World task
apps/web/public/art/          shipped art, asset task
art/                          prompts, manifest, source images and build scripts, asset task
e2e/                          Playwright against the running compose stack
```

## Go conventions

- Go 1.26 or later, module `alter`. Standard `net/http` mux, `pgx/v5`, `riverqueue/river`, `coder/websocket`, `log/slog`. Ask before adding other large dependencies.
- Each domain package exposes `type Service struct`, `New(deps platform.Deps) *Service`, `Routes(mux httpx.Router)` and, if needed, `Workers(w *river.Workers)`. It owns its SQL. Cross-domain calls go through a small interface declared by the consumer.
- `platform.Deps` carries `DB *pgxpool.Pool`, `Jobs`, `Realtime`, `Files`, `Config`, `Log` and `Clock func() time.Time`. Never call `time.Now` in domain code.
- Handlers use `httpx.Handle(func(ctx, r) (any, error))`. Errors are `httpx.Error{Status, Code, Message}` and render as `{"error":{"code":"...","message":"..."}}`. Messages are plain sentences a member can act on. Someone else's resource is a 404, never a 403.
- `auth.Profile(ctx)` gives the verified caller. Profile ids never come from the client to identify the caller.
- Lists use `?cursor=&limit=` and return `{"items":[],"next_cursor":null}`. JSON is snake_case. Times are RFC 3339 UTC. Ids are UUIDs.
- Writes that enqueue work insert the River job in the same transaction. Jobs are idempotent and recheck permissions, blocks, pauses and expiry when they run.
- `realtime.Publish(ctx, tx, profileID, type, payload)` delivers through PostgreSQL `NOTIFY` on commit. Clients reconnect with the last sequence and fetch what they missed over REST.
- Tests run against a real PostgreSQL through `testkit.DB(t)`, which gives each test its own schema-migrated database. Do not mock SQL.
- Never log bodies of messages, memories, prompts or tokens.

## Language model

`internal/llm` defines one interface with two implementations. `openai` is used when `OPENAI_API_KEY` is set. `rules` is deterministic, needs no key and is the default for local use and tests. Go validates every structured result and enforces permissions, limits and disclosure regardless of implementation. A model never chooses recipients, reads undisclosed memories or triggers a side effect directly.

## Web conventions

- React Server Components only for static shells. Product screens are client components using the typed client generated from the OpenAPI contract.
- Runtime configuration comes from `/config.json`, so one image runs in every environment. No server secret reaches the browser.
- Mobile first at 390 px, correct from 320 px to wide desktop. Keyboard and screen-reader accessible. Respect reduced motion.
- No dropdowns. Every action says what happens next. Loading, empty, error and offline states are designed, not defaulted.
- Art comes only from `apps/web/public/art/manifest.json`, so images can be replaced without code changes.

## Test members

`alter seed` creates synthetic members only when `APP_ENV=development`. They carry `synthetic = true` and every surface labels them **Test member**. With `SEED_AUTOPILOT=true` they answer introductions and messages, so one person can try the whole product. The api refuses to start in production with either setting enabled.
