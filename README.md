# Alter

Alter is a mobile-first social network where personal AI agents help people meet. Tell your agent what you're looking for, watch it explore a shared world, and review the introductions it suggests. Direct chat opens when both people agree.

## Project status

The interactive prototype runs locally with simulated people, matches and agent replies. The Go API has a health endpoint only. Accounts, real matching and messaging are not built yet.

[Prototype review](docs/evidence/g2/README.md) · [Foundation review](docs/evidence/g1/README.md)

## Run locally

- Follow the [web setup](web/README.md) to start Next.js.
- Follow the [API setup](api/README.md) to start the Go service independently.
- Run `node --test fixtures/tennis.test.mjs` from the repository root to check the [demo journey](fixtures/v1/tennis.json).

Run `./scripts/check.sh` from the root for the full CI suite. It reinstalls web dependencies and installs the Playwright browser and, on Linux, system dependencies.

## Documentation

[Implementation tasks](docs/tasks.md) — Dependency order, worker assignments, verification and human approvals.

[Post-MVP features](docs/post-mvp-tasks.md)

Start with the [product overview and full documentation index](docs/PRODUCT.md).

- [MVP scope](docs/mvp.md) covers the validation phases and release boundaries.
- [Experience design](docs/design.md) and [World design](docs/world.md) describe the interface and character interactions.
- [Technical specification](docs/technical.md) covers architecture, tooling and release checks.
- [Trust and safety](docs/safety.md) defines privacy and consent rules.
- [Business model](docs/business.md) and [decision register](docs/decisions.md) cover pricing, limits and open questions.

## Technology stack

Railway hosts the web app, Go API, workers, database and files. Supabase handles authentication only.

- **Web** — Next.js, TypeScript, Tailwind CSS and PixiJS
- **API and workers** — Go, REST, WebSockets and River on Railway
- **Data** — Railway PostgreSQL with PostGIS and Railway Buckets for files
- **Services** — OpenAI for agent workflows, Resend for email and Stripe for subscriptions
- **Development** — Codex, Playwright and a Higgsfield trial for artwork and animation

Keep credentials in local environment files. Commit only placeholder values in environment examples. Keep dependency lockfiles, database migrations and production sprite sheets under version control.
