# Running Say Hi For Me in production

[Product overview](PRODUCT.md) · [Architecture](architecture.md) · [Safety](safety.md) · [Tasks](tasks.md)

The production site is [Say Hi For Me](https://sayhiforme.com). Cloudflare is the public entry point. The Railway project is `sayhiforme`. Supabase handles identity. The project IDs, internal Go module, binary name and local Compose project stay stable across display name changes.

## Publish a release

Choose a tested commit on `master` that includes [the release workflow](../.github/workflows/release.yml). [Publish a GitHub release](https://github.com/acha-bill/alter/releases/new) with a tag such as `v1.0.0`. Pushes, tags alone, drafts and prereleases skip production.

[GitHub Actions](https://github.com/acha-bill/alter/actions/workflows/release.yml) checks out the tagged commit and sends each build directory to Railway. Railway builds the Dockerfiles and rolls out api, worker, web and gateway in order. Each deployment must succeed before the next starts. No Docker Hub push is needed. Postgres, the bucket and the Cloudflare tunnel stay in place. The final checks cover site health, production settings and anonymous access through Cloudflare.

If a step fails, earlier services may already be live. Check the deployment IDs in the run summary and the corresponding Railway logs before retrying. A rerun starts again with api. Run `bash scripts/test-railway-release.sh` locally to simulate the rollout without network access or credentials.

Only tags can use the GitHub `production` environment. To rotate access, create a Railway project token scoped to `sayhiforme` production, replace the environment secret `RAILWAY_TOKEN` in GitHub, then revoke the old token. Application secrets stay on Railway.

## What only the owner can do

- Manage the Railway, Supabase, Resend, Stripe and OpenAI accounts. Turn on two-step sign-in for each one.
- Keep the domain registration and Cloudflare account secure. Keep the Google ownership TXT record in DNS.
- Copy each secret from its service into Railway. Never put one in the repository, a chat or a screenshot.
- Set spending limits on OpenAI and Railway.
- Name the person who handles safety reports.
- Get the terms, the privacy text and the retention periods reviewed by a lawyer.
- Approve live payments.
- Keep the backup copies somewhere private and encrypted.

## Try these on staging first

Test destructive account operations on staging. Signed photo transfer has also been tested through the production tunnel.

1. **Bucket addresses.** New Railway buckets put the bucket name in front of the host. When the bucket's Credentials tab says virtual-hosted, set `S3_URL_STYLE=virtual`. Then upload a photo and open it.
2. **New Supabase secret keys.** The API sends an `sb_secret_` key in the `apikey` header only, as Supabase asks. Delete an account and check that its sign-in is gone in Supabase. If that fails, use the legacy `service_role` key.

## Services on Railway

| Service | Built from | Start command | Before each deployment | Health check |
|---|---|---|---|---|
| cloudflared | Cloudflare connector image | `cloudflared tunnel --no-autoupdate run` | — | Cloudflare tunnel status |
| gateway | `infra/gateway` | the image's own | — | `/healthz`, which web answers |
| web | `apps/web` | the image's own | — | `/healthz` |
| api | `apps/api` | `/alter api` | `/alter migrate` | `/readyz` |
| worker | `apps/api` | `/alter worker` | `/alter migrate` | `/readyz` |
| status, optional | `apps/api` | `/alter status`, on a schedule | — | — |
| Postgres 17 | Railway PostgreSQL, whose image includes PostGIS | — | — | — |
| bucket | Railway Bucket | — | — | — |

- Keep all services private. Do not add a Railway public domain or database TCP proxy.
- Write the full path `/alter`. A Railway start command replaces the image's own entry point, and the image has no shell.
- Check the database version with `SELECT version();`. It must be 17, because the backup tools are version 17.
- One worker is enough to start. More than one is safe.

### Gateway

The [production Caddyfile](../infra/gateway/Caddyfile.production) fronts `api.railway.internal:8080` and `web.railway.internal:3000`. Set the gateway port to 8088, `AUTH_HOST` to the Supabase project hostname and `BUCKET_HOST` to the complete virtual-hosted bucket hostname, without schemes. The private gateway trusts the tunnel connector for the client address. It forwards the client IP and HTTPS scheme to the app.

## Order of setup

1. Create a private PostGIS 17 database with persistent storage, a private Railway bucket, and web, api, worker, gateway and cloudflared services.
2. Set the service variables below. Use the API Dockerfile for api and worker. Run the pre-deployment migration on both. Deploy web with `HOSTNAME=::` and gateway with the production Caddyfile.
3. Create a remotely managed Cloudflare Tunnel and store its token only on cloudflared as `TUNNEL_TOKEN`. Route the apex and www hostnames to `http://gateway.railway.internal:8088` and end the ingress list with `http_status:404`.
4. Point both proxied CNAMEs at the tunnel. Enable strict TLS, HTTPS redirects and TLS 1.2 or higher. Bypass edge caching for `/auth/*`, `/files/*`, `/v1/*` and `/config.json`. Keep the bucket private with no browser CORS permissions. The edge limits requests to Google authorization, token exchange and verification routes to 60 requests per IP per 10 seconds, with a 10-second block.
5. Verify the tunnel has active connectors and check the canonical www redirect, signed file transfers, anonymous denial and Google login. Confirm the session persists after reload.
6. Verify the brand and domain in Google Search Console and Google Auth Platform before publishing the brand.

## Variables

`api and worker` means both need the same value. The API, worker and `migrate` refuse to start when a required value is missing, still contains `dev-only`, or uses `http` where `https` is needed. The message names the variable and never its value. `scripts/check-production.sh` proves this.

### Required on api and worker

| Variable | Where it comes from |
|---|---|
| `APP_ENV` | You type `production`, or `staging`. |
| `PUBLIC_URL` | The address members open. `https`, no path. |
| `DATABASE_URL` | Railway Postgres, as a reference to its `DATABASE_URL`, which is private. With a public address, production refuses to start unless it has `sslmode=require`, `verify-ca` or `verify-full`. |
| `HASH_KEY` | You make it: `openssl rand -hex 32`. At least 32 characters. Keep it in the password manager and do not change it. See [Changing secrets](#changing-secrets). |
| `PUBLIC_AUTH_URL` | Use the real Supabase HTTPS project origin. The API derives the issuer, signing keys and admin endpoint from it. |
| `SUPABASE_SERVICE_ROLE_KEY` | Supabase, API Keys, secret key. It can delete any sign-in. |
| `S3_ENDPOINT` | The bucket's `ENDPOINT`. |
| `S3_REGION` | The bucket's `REGION`, usually `auto`. Without it the API assumes `us-east-1`. |
| `S3_BUCKET` | The bucket's `BUCKET`. Not `RAILWAY_BUCKET_NAME`. |
| `S3_ACCESS_KEY_ID` | The bucket's `ACCESS_KEY_ID`. |
| `S3_SECRET_ACCESS_KEY` | The bucket's `SECRET_ACCESS_KEY`. |
| `EMAIL_DELIVERY` | Set `off` on api, worker and web until the sender can reach members. The inbox and Web Push work independently. |
| `S3_BROWSER_URL` | `https://sayhiforme.com/files`. Keep signing against the original virtual-hosted bucket. |
| `CLOUDFLARE_EMAIL_ACCOUNT_ID`, `CLOUDFLARE_EMAIL_API_TOKEN` | For Cloudflare Email Sending, set the account ID and a token scoped to sending mail for that account. |
| `RESEND_API_KEY` | Alternative to Cloudflare. Configure one provider only. Sending permission is enough. |
| `EMAIL_FROM` | Use an address at a verified sending domain, such as `Say Hi For Me <hello@notify.sayhiforme.com>`. |

### Session checks on API

Set `TURNSTILE_ENABLED=true` and store the managed widget secret as `TURNSTILE_SECRET` on api. The expected action is `google_login` and the hostname comes from `PUBLIC_URL`. Never put the secret in the web service. Rotate the secret through Cloudflare and Railway together.

### Optional on api and worker

| Variable | Default and meaning |
|---|---|
| `SUPABASE_JWT_SECRET` | Leave empty for hosted signing keys. A standalone legacy API may use a shared secret of at least 32 characters with explicit `SUPABASE_JWT_ISSUER` and `SUPABASE_ADMIN_URL` instead of `PUBLIC_AUTH_URL` and `SUPABASE_JWKS_URL`. |
| `SUPABASE_JWT_AUDIENCE` | `authenticated`. Do not change it. |
| `S3_PUBLIC_URL` | The address in photo links. Defaults to `S3_ENDPOINT`. |
| `S3_URL_STYLE` | `path`. Set `virtual` when the bucket's Credentials tab says virtual-hosted. Leave the bucket name out of `S3_ENDPOINT` in both cases. |
| `OPENAI_API_KEY`, `OPENAI_MODEL` | Set both or neither. Without them the built-in rules answer. |
| `LLM_MEMBER_DAILY_USD` | `0.05`. Most that one member can cost in a day. |
| `LLM_MONTHLY_USD` | `50`. Most that everyone together can cost in a month. |
| `OPENAI_INPUT_USD_PER_MTOK`, `OPENAI_OUTPUT_USD_PER_MTOK` | The model's price for a million tokens. Set both when the model is not listed in `apps/api/internal/llm/openai.go`, or when its price changed. An unlisted model is counted at a high price on purpose. |
| `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`, `STRIPE_PRICE_ID` | Set all three or none. None turns payments off. |
| `STRIPE_LIVE_ENABLED` | `false`. A live key is refused until this is `true`, and only in production. |
| `STRIPE_ALLOW_TEST` | `false`. Production refuses a test key until this is `true`. A test key takes no real money, so Premium would be free. |
| `FREE_*` and `PREMIUM_*` | Plan limits. The names and defaults are in `.env.example`. |
| `LOG_LEVEL` | `info`. Do not use `warn` or `error`: the metrics lines would stop. |
| `TRUSTED_PROXIES` | Private networks, including Railway's. Leave it alone. |
| `PORT` | `8080`. Set it on api, so the gateway finds it. |

### On web

These values are public. Never put a secret here.

| Variable | Value |
|---|---|
| `APP_ENV` | The same as the API. |
| `PUBLIC_AUTH_URL` | `https://sayhiforme.com` on web only. API and worker use the Supabase issuer as above. |
| `TURNSTILE_SITE_KEY` | Public key for the managed widget on sayhiforme.com. |
| `GOOGLE_ONLY`, `EMAIL_DELIVERY` | Use `true` for Google sign-in. Match the API's email setting. |
| `PUBLIC_AUTH_ANON_KEY` | Supabase, API Keys, publishable key. |
| `PUBLIC_FILES_URL` | The start of a real photo link, from `https://` to the first `/`. The browser blocks photos when it is wrong. |
| `BILLING_ENABLED` | `true` only when Stripe is set on the API. |
| `PORT` | `3000` |

### Never set in a hosted environment

| Variable | What happens |
|---|---|
| `SEED_MEMBERS`, `SEED_AUTOPILOT` | The process refuses to start when either is `true`. |
| `STRIPE_API_BASE` | The process refuses to start. |
| `SMTP_ADDR`, `MESSAGE_NOTICE_DELAY`, `TEST_MEMBERS` | Ignored in production. They are for local work. |
| `AUTH_DATABASE_URL` | Local sign-in server only. |

## Migrations

- `/alter migrate` runs before each deployment. When it fails, Railway keeps the old version running.
- Each file in `apps/api/migrations/` runs once, in order, in its own transaction. Two deployments cannot run them at the same time.
- An applied file must never change. The command stops when it finds a change. Add a new file instead.
- There are no undo files. See [Rollback](#rollback).
- The first migration creates the `postgis` and `pgcrypto` extensions. The database user needs permission for that.
- Take a backup before a release that has a new migration.

## Domains and CORS

- **Pages and API** share one domain through the gateway. They need no CORS settings.
- **Sign-in** uses same-origin `/auth/v1` routes. Google sends its authorization response to Supabase’s registered HTTPS callback. Supabase redirects back to `https://sayhiforme.com/auth/confirm?flow=google`.
- **Photos** use short-lived signed URLs under `/files/`. The gateway restores the signing host and removes the path prefix. Caching is disabled.
- WebSockets use `/v1/realtime` on the same domain. The API accepts them only from `PUBLIC_URL`.

## Supabase

Use separate projects for development, staging and production. For hosted Auth with the local Compose stack, the Site URL is `http://localhost:8088` and the redirect entry is `http://localhost:8088/auth/confirm**`. The browser receives only the project origin and publishable key. A server-only `SUPABASE_SERVICE_ROLE_KEY` is needed to erase the sign-in when a member deletes their account. In development, sign-in can run without it and erasure retries until it is provided. Staging and production require it at startup.

Apply these settings to each project.

1. **Email confirmation must stay on.** The API treats the address in a sign-in token as confirmed. If you turn this off, anyone can sign up with somebody else's address.
2. Keep email and password enabled. Enable Google once its OAuth client is configured. Leave phone, anonymous sign-in and unused providers off.
3. Keep the confirmation of email changes from both the old and the new address.
4. Set the shortest password to 10 characters.
5. Site URL: your `PUBLIC_URL`.
6. Allow the exact production Google callback above. The existing local development return route is also allowlisted for the hosted local stack. Prefer a separate Supabase project for isolated development.
7. Signing keys: use an ES256 key. Open `https://PROJECT.supabase.co/auth/v1/.well-known/jwks.json`. It must list at least one key.
8. Keep access tokens at one hour.
9. Set up your own email sender. The built-in one sends about 2 messages an hour, and only to your team.

### Google sign-in

1. In the [Google Auth Platform](https://console.cloud.google.com/auth/clients), create a Web application client for this environment. Set the JavaScript origin to the Say Hi For Me site origin, for example `http://localhost:8088` during development. Set the authorized redirect URI to the **Supabase** callback `https://PROJECT.supabase.co/auth/v1/callback`.
2. In Supabase Authentication → Sign In / Providers → Google, enter the client ID and client secret and enable the provider. Keep the secret in Supabase. Leave nonce verification on. Use the basic OpenID, email and profile scopes.
3. Check the Say Hi For Me return URL in the Supabase redirect list above. The app starts a PKCE flow, exchanges the code in the same browser tab and uses the Supabase session for API calls. A new member goes through onboarding. After a cancelled login the member can retry Google.
4. Check both signup and sign-in. The Google-only deployment requires a working Google provider. Confirm that Turnstile verifies the new session before the first member request. See the [Supabase Google guide](https://supabase.com/docs/guides/auth/social-sign-in/auth-google).

### Custom SMTP

| Custom SMTP field | Value |
|---|---|
| Host | `smtp.resend.com` |
| Port | `465` |
| User | `resend` |
| Password | A second Resend API key, only for this |
| Sender | An address on your verified domain |

After that, Supabase allows 30 emails an hour. Raise the limit before you invite people.

Say Hi For Me's tables are not in Supabase. A Supabase backup holds only sign-ins.

### Account email templates

The local Auth service reads the HTML in [infra/auth/templates](../infra/auth/templates) from its private template server. Run `go test infra/auth/templates_test.go` from the repo root to check links, codes and subjects. Mailpit captures local deliveries.

Hosted Supabase Auth manages its own templates separately from Railway. For a hosted rollout, check [custom SMTP requirements](https://supabase.com/changelog/46599-changes-to-email-template-customisation-on-free-tier) first. Use the [Auth email template editor](https://supabase.com/docs/guides/auth/auth-email-templates) to install the corresponding HTML files and subjects from `compose.yaml`. Confirm signup, recovery, email change, magic link, invite and reauthentication each use the matching template. Security notices for password, email and linked identity changes have separate switches. Test confirmation and password recovery with a controlled address. Keep click tracking off so it cannot rewrite single-use links.

## Background notifications

Set the same `WEB_PUSH_PUBLIC_KEY`, `WEB_PUSH_PRIVATE_KEY` and `WEB_PUSH_SUBJECT` on api and worker. Generate a P-256 VAPID pair for each environment. Use unpadded base64url, a 65-byte uncompressed public key, a 32-byte private key and an HTTPS contact URL. Keep the private key out of web, images and logs. Rotating it requires members to reconnect their browsers.

When onboarding first finishes, the worker sends one welcome email to the verified member, including members who signed in with Google or skipped their first search. It respects email opt-outs and quiet hours. Completing setup again does not send another welcome. There is no backfill. The welcome, immediate alerts and daily summaries use the same HTML and plain-text layouts. All count toward the sender quota.

At the end of onboarding, **Enable notifications** requests browser permission on supported devices. Members can also register devices from Notifications or Settings → Notifications. On iOS, first add the site to the Home Screen and launch it there. A generic alert opens the signed-in inbox. API responses and private content stay out of the offline cache. Signing out removes the corresponding device registrations.

The inbox updates immediately. Push and backup email respect quiet hours. If any push service accepts the alert, the worker skips email. Acceptance does not prove the device displayed it. When no service accepts the alert, eligible members with a verified address get an immediate backup email by default. Settings → Notifications lets members turn off backup emails or choose a daily summary at 18:00 local time. Existing preferences and email unsubscribes take precedence. An expired subscription is removed after a 404 or 410.

For [Cloudflare Email Sending](https://developers.cloudflare.com/email-service/platform/pricing/), verify the sending subdomain and check the account can send to ordinary members. The verified-address-only tier cannot do this. Set the sender and server credentials above, then enable email on all three services. Use a controlled account to verify delivery and unsubscribe. Cloudflare assigns message IDs, so a lost response followed by a retry can produce a duplicate.

## Resend

Production uses Resend Free for welcome emails and backup notifications. Its [transactional quota](https://resend.com/docs/knowledge-base/account-quotas-and-limits) is 100 emails per UTC day and 3,000 per month. Monitor usage before inviting more members. The inbox and Web Push remain available if the provider refuses mail.

1. Keep `notify.sayhiforme.com` verified. Cloudflare hosts the DKIM, return-path and DMARC records. Keep the mail CNAMEs DNS-only.
2. Leave open and click tracking off.
3. Restrict the sending key to that subdomain. Store it on api and worker only. Google sign-in needs no Resend key.
4. After rotation, verify one approved delivery and the production email setting. Use a controlled account for unsubscribe tests.

## Stripe

Work in test mode on staging first.

1. Create one product with one price: **9.99 CAD each month**. Checkout refuses any other price.
2. Copy the price id into `STRIPE_PRICE_ID`.
3. Add a webhook to `PUBLIC_URL/v1/billing/webhook`. Copy its signing secret into `STRIPE_WEBHOOK_SECRET`.
4. Select these events:
   - `checkout.session.completed`, `checkout.session.async_payment_succeeded`, `checkout.session.async_payment_failed`
   - `customer.deleted`
   - `customer.subscription.created`, `.updated`, `.deleted`, `.paused`, `.resumed`
   - `invoice.paid`, `invoice.payment_failed`, `invoice.payment_action_required`
   - `charge.refunded`
5. Turn on the Customer Portal. Members must be able to cancel, change their card and see invoices. Do not allow a switch to another price.
6. Set `BILLING_ENABLED=true` on web.
7. Buy, cancel and buy again with a Stripe test card. Then use a card that fails.

A test key and a live key have different webhooks and prices. Change all three values together. Set `STRIPE_LIVE_ENABLED=true` only after the owner approves live payments.

The API trusts Stripe, not the webhook's contents. A lost webhook is repaired within about an hour. Premium lasts 7 more days when a renewal fails. A refund alone does not end Premium: cancel the subscription too.

## OpenAI

- Use a separate project and key for production.
- Set a hard monthly limit in OpenAI, a little above `LLM_MONTHLY_USD`. Say Hi For Me's own limit is an estimate from its price table. OpenAI's limit is the real protection.
- When a limit is reached or OpenAI fails, the built-in rules answer. Members can keep using the product.
- Say Hi For Me asks OpenAI not to store its requests. Read OpenAI's own data policy too, and describe it in the privacy text.

## First moderator

There is no screen for this, on purpose. The person signs up first. Then run this in the database:

```sql
UPDATE profiles SET role = 'moderator', updated_at = now()
WHERE email = 'person@example.com' AND deleted_at IS NULL
RETURNING id, first_name, role;
```

It must return exactly one row. Set `role = 'member'` to take it back. Both work on the person's next request. Appoint two people, because nobody can act on a report about themselves.

## Watching it

Every process writes one JSON object per line. No line holds message text, memories, email addresses or tokens. Some lines hold a member's internal id.

| Line | What it says |
|---|---|
| `"msg":"request"` | One request: route, status, time in ms and request id. |
| `"msg":"metrics","kind":"http"` | Each minute with traffic, from the API: requests, 5xx errors, refusals, rate limits, `p50_ms` and `p95_ms`, and the route with most errors. |
| `"msg":"metrics","kind":"queue"` | Each minute, from the worker: jobs waiting, age of the oldest, running, stuck, retrying and given up in 24 hours. A warning when something is wrong. |
| `"msg":"metrics","kind":"llm"` | Each minute with model calls, from both: calls, fallbacks to the built-in rules with the reasons, and cost in millionths of a US dollar. |
| `"msg":"llm call"` | One model call: purpose, model, outcome, tokens and cost. |

`/healthz` says that the process runs. `/readyz` says that it also reaches the database.

`alter status` prints a summary for people. It contains counts, times and amounts only. It exits with 1 when something needs attention.

```sh
docker compose exec api /alter status      # on the local stack
```

The image has no shell. On Railway, run `/alter status` as a scheduled service with the api's variables, for example each hour. A failed run is then the alarm. The number of failed model calls in this summary covers calls that were made. Calls that a spending limit stopped are in the `llm` metrics line.

`alter report` prints success figures and hides groups smaller than five people.

### Alerts worth having

| Alert | When |
|---|---|
| The site is down | An outside monitor cannot open `PUBLIC_URL/healthz` or `PUBLIC_URL/v1/config` for 2 minutes. |
| Errors | `errors_5xx` is above 1% of `requests` for 5 minutes. |
| Slow | `p95_ms` is above 1000 for 10 minutes. |
| Worker stopped | No `queue` line for 5 minutes, or `oldest_seconds` is above 300. |
| Jobs gave up | `given_up_24h` is above 0. |
| Model trouble | `fallbacks` is more than a quarter of `calls` for 15 minutes. |
| Model spending | 80% of `LLM_MONTHLY_USD`. `alter status` checks it. |
| Safety report waiting | Longer than 24 hours. `alter status` checks it. |
| Account deletion unfinished | Longer than 24 hours. `alter status` checks it. |
| Database disk | Above 80%. Set it in Railway. |
| Backup missing | No new backup for 26 hours. |

## Backups

### What is copied

| Data | Copied by |
|---|---|
| Database and stored photos | `scripts/backup.sh` |
| Database disk | Railway volume backups, as a second copy |
| Sign-ins | Supabase. Check what your Supabase plan includes. |
| Variables and secrets | You. Keep them in a password manager. A restored database needs the same `HASH_KEY`. |

A daily job, `profile.clean_files`, deletes stored photos that no profile has used for 24 hours. It deletes nothing and fails when most files belong to nobody in its database, because then `DATABASE_URL` and `S3_BUCKET` do not belong together. `alter status` shows the failure.

Railway does not back up buckets. Only the script copies the photos.

**Keep no backup for more than 28 days.** Members are promised that a deleted account is erased within 30 days, and a backup still contains them. Railway keeps monthly volume backups for 89 days, and may turn them on by itself. Turn the monthly schedule off. Daily backups are kept 6 days and weekly ones 27 days, which is fine.

### Take a backup

You need Docker and the two local images: `docker compose build db api`. For the local stack:

```sh
scripts/backup.sh
```

For production, put the values in your shell from a password manager. Do not type them into the command, where the shell history keeps them.

- `DATABASE_URL`: the database's public address, `DATABASE_PUBLIC_URL` in Railway, with `?sslmode=require` at the end. Turn public access on for the backup and off again after it.
- `S3_ENDPOINT`, `S3_REGION`, `S3_BUCKET`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`: the bucket's read-only key is enough.
- `S3_URL_STYLE=virtual` when the bucket's Credentials tab says virtual-hosted. The API and worker need the same value.

```sh
scripts/backup.sh --keep-days 28
```

The backup goes into `backups/`, which git ignores and only you can read. `--keep-days` also deletes older backups there. A backup is not encrypted. Keep it on an encrypted disk and copy it to a second private place. Do one each day.

### Restore

```sh
scripts/restore.sh backups/alter-20260101T000000Z
```

This creates a new database and a new bucket beside the current ones. It never changes the current ones. Then it compares the number of rows in every table and the checksum of every file, and stops when anything differs.

To restore somewhere else, set `TARGET_DATABASE_URL` and `TARGET_S3_BUCKET`, and any `TARGET_S3_*` that differs, including `TARGET_S3_URL_STYLE` (`path` or `virtual`). `DATABASE_URL` still names the old database.

| Option | Use |
|---|---|
| `--database-only` | The photos are fine and only the database is damaged. |
| `--overwrite` | Replace everything in `TARGET_DATABASE_URL`. Without it a database that is not empty is refused. Stop api and worker first: the script refuses while they are connected. A bucket that holds files is always refused. |
| `--no-old-database` | The old database is lost. See below. |
| `--allow-old` | Accept a backup older than 29 days. See below. |

### Members who left must stay gone

A backup still contains members who deleted their account after it was made.

- **The old database still answers.** The restore reads its `account_deletions` table and records each deletion again. Those members are hidden at once. When the worker starts, its `account.sweep` job queues the full erasure of their data, photos, billing and sign-in. The job also runs every hour.
- **The old database is lost.** Add `--no-old-database`. Then run `alter deletions check-sign-ins` with production settings and the new `DATABASE_URL`, before you start api and worker. It finds members whose sign-in no longer exists in Supabase, because erasing an account removes the sign-in too. It prints the number and changes nothing. If the number looks right, run it again with `--apply`. If it is close to all members, stop: the Supabase settings are wrong.
- **The backup is old.** Finished deletions are remembered for 30 days only. The restore refuses a backup older than 29 days for that reason.

Deleting an account in the last moments before a crash may leave the sign-in in place. Those members can delete the account again.

### Go live on a restored database

1. Stop api and worker.
2. Restore, and check deletions as above.
3. Change `DATABASE_URL` and `S3_BUCKET` on api and worker.
4. Deploy api. It adds any newer migration. Then deploy worker.
5. Run `alter status`. Sign in and open a chat.
6. Keep the old database private until you are sure. Then delete it, within 28 days.

The restored queue may contain emails that were already sent. Resend drops a repeat only for a short time, so a few members can get a second copy.

### Restore drill

Run this every three months, and after a change to the scripts:

```sh
scripts/check.sh ops
```

It works on the local stack. It creates a member, takes a backup, deletes the member, restores, compares everything and lets a worker finish the erasure. It removes what it made. Once before launch, also restore a real staging backup into a new Railway database. Do not start a worker on a drill copy with production keys: it would send emails and delete sign-ins.

## Rollback

1. In Railway, open the last good deployment of the service and redeploy it. Do api and worker together.
2. The database stays as it is. Migrations are not undone. Old code works with a newer schema only when the migration just added things. Write migrations that way.
3. If a migration damaged data, stop api and worker and restore the backup from before the release. Everything members did since then is lost, so prefer a repair.
4. Web can roll back alone when the API contract did not change.

## Changing secrets

Change a secret at once when it may have leaked. Otherwise once a year is reasonable. api and worker must get the new value together.

| Secret | How | Effect |
|---|---|---|
| Supabase signing key | Rotate in Supabase. Wait 1 hour 15 minutes before you revoke the old one. | Members stay signed in. No change in Railway. |
| `SUPABASE_SERVICE_ROLE_KEY` | Create a new secret key, set it, deploy, then delete the old one. | Account deletions wait and retry while the key is wrong. |
| `HASH_KEY` | Change it only if it leaked. | Blocks against accounts deleted before the change no longer apply when the person signs up again. All other blocks stay. |
| `DATABASE_URL` | Change the password in Railway. Deploy api and worker. | A short interruption. |
| Bucket keys | Regenerate in the bucket's Credentials tab. Deploy api and worker. | The old key stops at once. Photo links made with it stop too. They last 10 minutes anyway. |
| `RESEND_API_KEY` | Create a new key, set it, deploy, then delete the old one. The Supabase one is separate. | Emails wait and retry. |
| `OPENAI_API_KEY` | Create a new key, set it, deploy, then delete the old one. | The built-in rules answer while the key is wrong. |
| `STRIPE_SECRET_KEY` | Roll it in Stripe with an overlap. Set it, then deploy. | None. |
| `STRIPE_WEBHOOK_SECRET` | Roll it in Stripe with an overlap. Set it, then deploy. | A webhook that is refused is sent again by Stripe. The hourly check repairs the rest. |

## Monthly costs to check

Look up the current price of each one. This guide gives none.

- Railway: plan, CPU and memory for each service, database disk, volume backups, bucket storage and outgoing traffic.
- Supabase: plan and monthly active users.
- OpenAI: tokens. Compare the bill with `alter status`.
- Resend: plan and number of emails. Sign-in emails count too.
- Stripe: a fee for each payment, refunds and disputes.
- Domain name, outside monitoring and storage for backup copies.

## Launch checklist

**Settings**

- [ ] The two checks at the top passed on staging.
- [x] `APP_ENV=production` on api, worker and web.
- [x] `PUBLIC_URL/v1/config` says `"env":"production"` and `"test_members":false`.
- [ ] `scripts/check-production.sh` passes with the image you deploy.
- [x] All six services have no public Railway domain. The Cloudflare Tunnel reaches the private gateway.
- [ ] Email confirmation is on in Supabase. An unconfirmed address cannot sign in.
- [ ] Redirect URLs contain no local address.
- [ ] Two-step sign-in is on for every service account.

**It works**

- [ ] Two real people signed up, met, chatted and made a plan.
- [ ] A photo uploads and shows. A photo link stops working after 10 minutes.
- [ ] Sign-up, recovery and notification emails arrive outside spam. Unsubscribe works.
- [ ] A deleted account disappears from the product, the bucket and Supabase.
- [ ] If payments are on: a purchase, a cancellation and a failed card behave as described.

**Ready for trouble**

- [ ] A backup runs each day. One was restored and compared.
- [ ] Monthly Railway volume backups are off.
- [ ] Alerts reach a person. You tested one.
- [ ] Spending limits are set in OpenAI and Railway.
- [ ] `alter status` says that nothing needs attention.
- [ ] Two moderators are named and know how to use the queue.

**The owner approved**

- [ ] Terms, privacy text and retention periods, after legal review.
- [ ] A contact address for support and privacy requests.
- [ ] Live payments, if they are on.
- [ ] The first invitations.
