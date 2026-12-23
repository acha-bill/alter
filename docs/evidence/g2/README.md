# G2 prototype review

**Status: P01 to P11 are verified. Experience approved by the user on 2026-12-23. Decisions 2 to 10 are open.**

This is a prototype. People, matches and agent replies are simulated. Nothing is sent to a server and choices stay in the browser.

## Try it

```sh
cd web && npm ci && npm run dev
```

Open http://localhost:3000. Animation loops are at http://localhost:3000/preview.html.

Screens: [privacy review](privacy-phone.png), [agent talking in the World](world-phone.png), [discovery on phone](discovery-phone.png), [discovery on desktop](discovery-desktop.png).

## Verification · 2026-12-23

Run on macOS from a clean copy of the source, with `npm ci` and a production build.

- Go vet and tests, four fixture tests, lint, types and build passed.
- Browser tests in Chromium: 108 passed, 0 failed, 10 skipped. Skipped tests are for sizes or touch input covered by the other device. This includes a fresh session reaching a discovery on phone and desktop with no requests to other hosts.
- Animations: 12 loops, 96 frames, drawn in code. The atlas rebuilds to identical files.

## Known gaps

- The demo screens are plain JavaScript joined into one script, not React components. They need converting before real accounts and live data. The plan has no task for this. See decision 2.
- Character and island art are placeholders drawn in code. Cost so far: $0.
- Chat replies follow a script and understand tennis, coffee and sketching only.
- Privacy levels change the demo only. Real enforcement belongs in the Go API (I08).
- Browser Back during onboarding leaves the site. Answers are kept.
- On phones, the end of the discovery explanation needs a short scroll.
- After a reload the World opens at Home and the chat history is gone.
- Not tested on a physical phone, with a screen reader, or on hosted GitHub Actions.

## Estimated staging cost per month

Prices checked 2026-12-23. The usage figures are assumptions for an idle-to-light staging site, not measurements.

| Item | Assumption | USD |
|---|---|---|
| Railway | Web, Go API, worker and PostgreSQL together: about 0.7 GB memory at $10/GB, 0.1 vCPU at $20/vCPU, under 5 GB storage at $0.15/GB. The $5 Hobby fee counts towards usage | about $10 |
| Supabase Auth | Free plan. Projects pause after a week of low activity | $0 |
| Resend | Free plan, 3,000 emails a month and 100 a day | $0 |
| AI model usage | Not needed in Phase 3. Phase 4 needs its own test budget | $0 in Phase 3 |
| **Phase 3 total** | | **about $10** |

For the pilot, a paid Supabase plan ($25) avoids pausing. Railway Pro ($20 minimum) may be needed for larger volumes.

Sources: [Railway plans](https://docs.railway.com/pricing/plans), [Supabase pricing](https://supabase.com/pricing), [Resend pricing](https://resend.com/pricing).

## Decisions needed

Each proposal is a recommendation, not a settled decision.

| # | Decision | Proposal |
|---|---|---|
| 1 | Is the prototype experience approved? | **Approved 2026-12-23** |
| 2 | Add a task to convert the demo screens to React and TypeScript? | Yes, at the start of Phase 3, before I03 and I07. The browser tests stay as the check that nothing changed |
| 3 | Pilot art: keep placeholders, or trial Higgsfield? | Trial one character, Sprout, with four animations, within a credit limit you set. If it beats the placeholder, add a task for the other characters and the island. Needs Higgsfield connected |
| 4 | Pilot categories | Tennis, coffee and sketching. Dating stays off |
| 5 | Minimum age and verification | 18 or older. Verified email, a self-declared birth date and a phone check. Phone checks need an SMS provider, which is an extra cost not included above |
| 6 | How long data is kept | Delete account data within 30 days of a deletion request. Keep safety reports for 12 months. Needs legal review before real users |
| 7 | Who handles safety reports | A named person. Nobody has been named |
| 8 | Who the pilot is for | 200 to 500 adults in one part of the GTA, as proposed in the [MVP scope](../../mvp.md) |
| 9 | What counts as success | Not set. [Metrics](../../metrics.md) lists the candidates. Targets needed before invitations at G4 |
| 10 | Staging budget | Up to $25 a month on Railway, Supabase and Resend free plans. No AI spend until Phase 4 |

Approval of G2 allows staging resources and Phase 3 work within these limits. It does not allow inviting anyone.
