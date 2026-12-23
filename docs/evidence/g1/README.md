# G1 foundation review

[Interactive journey](../../wireframes/index.html) · [World screenshot](../../wireframes/review.png) · [Tennis fixture](../../../fixtures/v1/tennis.json)

The web shell currently shows the [phone](phone.png) and [desktop](desktop.png) landing page. The [opening](../../wireframes/opening.png) leads into a personal reading, a companion reveal and required naming. Choose tennis, coffee or sketching, then explore the island and follow the agent home for [feedback](../../wireframes/personal.png). The tennis fixture remains a separate example.

## Local verification · 2026-12-23

- Clean source snapshot on macOS using Node 22.18 and Go 1.27.4. No hosted GitHub Actions run.
- The [workflow](../../../.github/workflows/ci.yml) passed actionlint. In an isolated copy, changing the intention state from active to invalid made [the CI script](../../../scripts/check.sh) stop at the fixture assertion before npm installation.
- Restored the original fixture and reran `./scripts/check.sh`. Exit 0. Go vet and route tests, four fixture tests, npm clean install, lint, type generation, typecheck, production build and two Chromium smoke tests passed. npm warned that ESLint 9 is deprecated.
- Live local API checks returned 200 for GET /health and 404 for GET /unknown. The original board was superseded by a full-screen demo. At 320, 390 and 1280 pixels the revised journey passed onboarding, character selection, required naming, travel, feedback and session notebook checks.

## Approved on 2026-12-23

The user approved the revised journey and ten-district World. Phase 2 uses local placeholders only.
