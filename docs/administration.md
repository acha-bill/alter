# Administration

Open [the console](https://admin.sayhiforme.com). Enter the address allowed by Cloudflare Access, use the emailed code and enroll an authenticator or security key on first login. A session lasts 30 minutes. After 10 minutes, sensitive actions ask for another sign-in. The member app never links to this host.

## Who can enter

Both checks must pass on every request. Cloudflare Access must allow the exact email and complete MFA. The Go service checks the signed Access assertion, issuer, application audience, time bounds, unique verified member and active database grant. The grant is tied to both Supabase subject and verified email. An address change or account suspension stops access. A normal member token or moderator role has no console permissions.

To add another operator, grant their active verified account under Administrators and add the same email to the Access allow policy. Remove the grant to revoke console permissions, then remove the address at Cloudflare and revoke its sessions. Operators cannot change their own grant. Before deleting the last administrator’s member account, verify another administrator can sign in. Member self-deletion remains available.

For lost MFA use the Cloudflare account recovery procedure. If no grant remains, a database owner must independently verify the new owner against Supabase and an active profile. Restore a grant in a reviewed transaction using the identity binding in internal/admin/access.go and record the recovery in admin_audit. Keep the bootstrap marker intact. Re-running setup cannot promote another member.

## Daily controls

- Overview compares each period with the preceding window. It counts real members and excludes map scenery. System health checks the database, API, worker and job queue. Check backup status at the provider.
- Members supports search, pause, suspension, role changes and complimentary plans. Stripe-linked accounts are protected against plan changes and erasure here. Deletion requires the address and queues the existing erasure workflow.
- Moderation shows submitted reports and staff decisions. Private messages, agent transcripts and memories are absent. Administrators are protected from member and moderator suspension controls.
- World controls movement, rest ranges, schedules, the population limit and automatic reduction. Residents controls each appearance, route, pace and schedule. Times use UTC. The initial limit is 10. The maximum is 50. Automatic mode caps the number at 7, 4, 2 and 0 above 5, 10, 15 and 20 visible member walkers. The existing World refresh normally picks up saves within five seconds. Stale saves require a refresh.
- Notifications previews the actual email templates with synthetic data. Test sends only to the current operator. Announcements require a preview and typed confirmation. A change in draft or recipients invalidates the ten-minute preview. The transaction queues the entire audience and rolls back on failure or timeout. Welcome totals include retained completed jobs that skipped delivery. Only eligible recent notification failures can be retried.
- Audit log records successful changes in the same transaction. Keep reasons brief and avoid entering private content.

## Deployment

The proxied admin CNAME uses the existing production Cloudflare Tunnel. Its admin rule validates Access and targets http://admin.railway.internal:8080. Keep the final 404 rule. Neither admin service needs a Railway public domain. Caddy checks the host and calls the private Go API before serving static files. It forwards API calls to http://admin-api.railway.internal:8080 without browser cookies or bearer credentials. Only the internal health check at /readyz is exempt. No admin route is registered on the member router.

| Railway service | Source | Dockerfile | Required variables |
|---|---|---|---|
| admin | apps/admin | Dockerfile | PORT=8080 |
| admin-api | apps/api | Dockerfile.admin | PORT=8080, restricted DATABASE_URL, ACCESS_ISSUER, ACCESS_AUDIENCE, ADMIN_ORIGIN, PUBLIC_URL, API_HEALTH_URL, WORKER_HEALTH_URL, APP_VERSION, ADMIN_PUSH_ENABLED, ADMIN_EMAIL_ENABLED |

Use the Access application audience, the HTTPS team issuer and the exact HTTPS console origin without trailing slashes. Configure the member site as PUBLIC_URL. Health probes target each private service’s /readyz on its configured port. Only the existing worker holds delivery credentials.

For a fresh database only, run apps/api/Dockerfile.admin-setup as a temporary private job with no listener or restart. Provide ADMIN_SETUP_URL from the migration service, BOOTSTRAP_ADMIN_ID from the verified Supabase user, matching BOOTSTRAP_ADMIN_EMAIL and a randomly generated 64-character hexadecimal ADMIN_DB_PASSWORD. It applies migrations, binds the existing verified profile once and grants the restricted login the permissions in cmd/admin-setup/grants.sql. It never resets an existing password. Remove the job and variables after success. Use only the restricted login in admin-api. Update grants deliberately when adding operations. The setup job is excluded from releases.

Published releases containing this branch deploy member services first, followed by admin-api and admin. The release script checks the exact Railway deployment IDs and verifies anonymous requests redirect to the expected Access domain. For rollback, redeploy the last compatible private images and retain the tables and audit history. A member release predating this branch removes map rendering and the moderator safeguard until the changes are integrated.

## Verification

From apps/admin run npm ci, npm run build, npm test and npm run test:e2e with Playwright Chromium installed. With the local test database running, run the following from apps/api.

```sh
go vet ./...
go test ./internal/admin ./internal/adminops ./internal/safety ./internal/account ./internal/notify ./internal/analytics ./internal/world ./internal/app
ADMIN_BROWSER_TEST=1 go test -count=1 ./internal/admin
```

The combined test uses a disposable role, synthetic signed assertion, isolated database and local browser. No test login or development bypass exists in the deployed binary. From the repository root run bash scripts/test-railway-release.sh for offline rollout checks.
