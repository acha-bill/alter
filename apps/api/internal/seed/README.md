# Test members

`alter seed` (or `alter migrate` with `SEED_MEMBERS=true`, the Compose default) creates 46 synthetic members, so one person can try the whole product alone. They exist only when `APP_ENV=development`, carry `synthetic = true`, and every screen labels them **Test member**. Repeating the command adds the missing ones and changes nothing else.

Most live around the Greater Toronto Area. A few are in Montréal, Vancouver, Lisbon, Douala and London. Together they cover all 16 categories. These built-in test members are never matched with each other.

## Manual test groups

In development a local operator can assign the same non-null `profiles.test_cohort` UUID to a group of synthetic members with individual sign-ins. They remain labelled as test members. They can start searches and island conversations with each other and with eligible members, subject to the usual limits, permissions and pauses. They cannot approach other test groups or ordinary seed accounts. Their owners sign in to answer requests and decide on introductions. The seed autopilot only acts for its original roster.

## Try it

1. Open <http://localhost:8088>, sign up and confirm the address in the mail viewer at <http://127.0.0.1:8026>.
2. Give a location in or near Toronto.
3. Start an intention that somebody below is waiting for.

| Try | Who may be found |
| --- | --- |
| Find a tennis partner on weekends | Priya, who has one fact to ask permission for |
| Find a product management mentor | Helen |
| Find a co-founder with sales experience for a SaaS product, after telling your agent you are a software engineer | Kwame |
| Visit Portugal and meet a local | Inês |
| Find someone to go to a pottery class with | Wes, who always says no |
| Dating, after turning it on | Sofia, Daniel or Robin |

## Autopilot

With `SEED_AUTOPILOT=true` the worker answers for them every few seconds. It signs in as the test member and uses the same routes as the app, so every permission, limit and block applies.

- Introductions: accepted after about 20 seconds. Wes passes after you accept, and like any pass it shows after 10 minutes as "not going ahead".
- Ask-first requests: a stored fact is approved. Another question is answered from facts the member shares, or declined.
- Group invitations and plans: joined and agreed after about 20 seconds.
- Chat: a short reply after a few seconds. In a group only one test member replies.

## Signing in as a test member

These three have no search running and are never answered for, so you can play the other side of a conversation in a second browser. The worker creates their sign-ins within a minute of starting, only on the local auth server.

| Email | Lives in |
| --- | --- |
| `alex@alter.test` | Toronto |
| `bailey@alter.test` | Mississauga |
| `casey@alter.test` | London |

The password for all three is `try-alter-locally`. They are test members too, so they can be matched with your own account but not with other test members.
