# Handoff: Alter (temporary file, 23 December 2026)

Committed at the user's request. Delete it when the work below is done.

**State:** the backend and all main screens are built. All agents are stopped. The last batch of work was committed as it stood, and what it still needs is listed below. Nothing has been pushed or deployed.

## Read first

1. `AGENTS.md`: workflow and product rules.
2. `docs/tasks.md`: plan and run log. Open tasks: V01, V02, V03, V04.
3. `docs/architecture.md`, `docs/decisions.md`, `docs/operations.md`.

## What the user asked for

- Build the whole product end to end with Docker. No human approval gates. Add tasks when you find gaps.
- Act as orchestrator: use subagents in parallel and commit logical pieces locally.
- It is a general social network of agents, not a dating app. Many intentions, many personalities and avatars, a better personality check.
- Never leave anything ambiguous. No dropdowns. The World is one explorable map, never a list.
- Concise replies.
- Permanent free tier. Supabase for Auth only, Railway for the rest. Neither is connected to this project yet.
- Higgsfield for art, within existing credits: 46.5 left at the last check.
- Authorised so far: local commits, and Higgsfield within those credits. The user has not authorised pushing, deploying, invitations, spending money or live billing.
- Keep the user's email out of outside services. Synthetic data only.
- Commits made by Claude end with: `Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>`

## Running it

- App http://localhost:8088, mail http://127.0.0.1:8026, database 127.0.0.1:55432. All Alter containers were healthy when this was written.
- Rebuild with `scripts/rebuild.sh api web`. It takes a lock, but it does not protect browser tests that are running.
- Test sign-ins: `apps/api/internal/seed/README.md`.
- Containers named `pescrow-*` belong to the user. So may the process on port 3127. Leave them alone.
- The Mac is often busy. Under load, `internal/match` (100 ms limit) and `internal/chat` have failed and then passed alone.

## Last batch: committed, but not finished

### 1. Security follow-up: finished by its agent, checks reported as passing, partly reviewed

- A blocked person who deletes their account and returns with the same email stays blocked. New: `migrations/0004_former_blocks.sql`, `platform/auth/former.go`, `app/former_test.go`. **0004 is already applied to the local database, so do not edit it.**
- New required setting `HASH_KEY`. Production refuses the development default.
- Daily cleanup of unused photos, a 500-memory limit in chat, bare links refused.
- Production refuses a Stripe test key unless `STRIPE_ALLOW_TEST=true`, and a public database without TLS.
- Two launch fixes: `S3_URL_STYLE=virtual`, and `sb_secret_` keys sent only in the `apikey` header. Tested with fake local servers, never with real Railway or Supabase.
- I read `former.go` and parts of the safety and account diffs. I did not read the storage, config, photo cleanup, link or ops changes.

### 2. Agent chat: finished

- `internal/agentchat`: direct requests win over an open draft, and form errors stay out of chat.
- I changed the open-draft lookup so that it survives long chats. The race test for that package passes. **This last change is not in the running image.**
- `apply.go` uses `memory.ErrFull` from item 1.

### 3. Contract: half done

- `contracts/openapi.yaml` now has `BlockedPerson` with `deleted_account`, used by `GET /v1/blocks`, and the web types are regenerated.
- Still to do:
  - Describe the id of `DELETE /v1/blocks/{id}` as the id from `listBlocks`.
  - In `apps/web/features/settings/blocked.tsx`, give deleted accounts their own wording. Now it would read "Unblock A deleted account?". Suggested: "If this person signs up again with the same email, your agents may find each other."
  - Say that a coded form of the email is kept for up to 12 months if a member had blocked the person. Put it in `app/(legal)/privacy/page.tsx`, under "What stays" in `features/settings/delete-account.tsx`, and in the retention row of `docs/decisions.md`.

### 4. Full journey, V01: stopped part way, unreviewed

- `e2e/tests/journey.spec.ts`, `e2e/support/journey.ts` and `apps/web/app/(member)/approvals/page.tsx`. No passing run was reported. I only scanned them for suspicious content and found none.
- Real bug it found: approval notifications link to `/approvals` (`internal/network/advance.go:553`), which had no page. The new page redirects to `/agent?tab=requests`. Check that this tab link works, and check every other notification link against the web routes.
- Intended path, with real sign-ups and no stubs: Ana and Ben sign up, one fact needs approval, both accept, live chat, offline catch-up, a plan. A third person joins for a group, then is blocked and reported. Ben deletes his account. Goal: three passes in a row.

## Not started or incomplete

- **V03, accessibility, speed and wording:** stopped early. It changed nothing in the repository and gave no report. Raw notes may be in `/private/tmp/claude-501/s/878423904114/scratchpad/v03/`. Scope:
  - All wording, keyboard use, screen-reader names, 320 px, 200% text, reduced motion, and axe on every route including the World.
  - Phone speed.
  - In the World: "Send out again", Skip and Stop in the replay, the test member label, and the offline message on a phone.
- **V02:** the backend review is done: 11 problems fixed and committed in `ebe5fd3`. Finish item 1, then tick it.
- **V04:** backup, restore, `alter status`, the production guide and the gateway are committed and tested locally. In `docs/operations.md`, check that the list of launch gaps matches the code now.
- **Final run:** every Go, unit and browser suite with nothing else running.

## Suggested order

1. Finish item 3 and review the rest of item 1.
2. Run Go vet and race tests, web types, lint and unit tests, `scripts/check-production.sh` and `scripts/check-gateway.sh`. Commit the fixes.
3. Rebuild, finish and commit V01.
4. Do V03, then the final run. Update `docs/tasks.md`.

## Known limits

- Real OpenAI, Stripe, Resend, hosted Supabase and Railway have never been used. They need the user's accounts and keys: see "Needs from the user" in `docs/tasks.md`. Production also needs a `HASH_KEY`.
- Not tried: a real phone or a screen reader.
- Accessories are hidden because they have no artwork.
- A block does not catch a different address, `name+x@`, or an existing account that changes its email to the blocked one.
- `go.mod` says Go 1.27.4. The security agent reported that the image builds with 1.27.5, which fixes 5 known standard library problems.
- Many synthetic accounts remain in the local database. Some have no test label and can appear in searches, so use unique names and topics in tests.
