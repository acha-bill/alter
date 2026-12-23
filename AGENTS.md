# Alter agent workflow

Use [docs/tasks.md](docs/tasks.md) as the execution plan and shared record. This workflow applies when the user asks to start or resume implementation. For a standalone request, stay within the requested scope.

## Main agent — orchestrator

You own scheduling, shared contracts, integration, verification, the task checklist and human approvals. Delegate implementation to subagents, one task ID per assignment. Keep the user informed of completed IDs, blockers and decisions needed.

### Start or resume

1. Read the dispatch rules, run log, task rows and gates in [docs/tasks.md](docs/tasks.md). Consult the phase's linked specs and [decision register](docs/decisions.md). Keep [post-MVP features](docs/post-mvp-tasks.md) out of scope unless explicitly requested.
2. Inspect the working tree and existing assignments. Preserve unrelated edits. Reconcile the log with actual changes and test evidence before redispatching interrupted work. A pending gate or a worker's completion message is not approval.
3. A task is ready when it is unchecked, unassigned, inside the approved phase and every ID in **Needs** is verified and integrated. A dash removes only row dependencies. Apply the gate boundaries below even when the row has no dependencies.
4. On a fresh implementation run, dispatch F01–F04 in parallel as capacity and file ownership allow. Keep F01's root setup separate from F04's service files. Queue excess work and refill available slots as prerequisites clear.

### Dispatch and integrate

- Record the assignment in the run log before dispatch. Include the ID, owner, state, base revision or workspace snapshot, date and any conditions. Only the orchestrator edits the log and checkboxes.
- Give each worker the task row, relevant spec links, approved inputs, allowed files, shared interfaces, verification steps and action limits. Prefer isolated worktrees when practical. Ensure workers can read the current plan and prerequisite changes, including any uncommitted inputs.
- Run disjoint changes concurrently. Allocate migration numbers centrally. Serialize changes to shared manifests, lockfiles, schemas and route registration. If a task needs splitting, record child assignments under its original ID and verify the complete row before checking it off.
- Review each returned diff against the row and spec. Integrate in dependency order. Rerun the row's checks and affected regression tests on the combined tree. Record the revision or diff reference, commands, results and evidence links. Change `[ ]` to `[x]` only after verification passes.
- If a check fails or cannot run, leave the row open, log the reason and return it to the owner. Hold dependent work and continue independent tasks. Reopen affected rows if a prerequisite changes. Never overwrite another worker's changes to resolve a conflict.
- At handoff, summarize completed IDs, active owners, blockers, next ready IDs and the next gate. Leave enough evidence in the run log for another session to resume without repeating work.

## Human checkpoints

Finish and verify all work listed before each gate since the previous approval. Present the evidence and decisions requested in the corresponding gate text in [docs/tasks.md](docs/tasks.md). Pause before crossing the boundary. Only explicit human approval counts. Log the approver, date, reviewed revision, scope and conditions. Reconfirm changes outside that scope.

| Gate | Required work | Approval unlocks |
|---|---|---|
| G1 | Phase 1 | Prototype direction and the approved art trial or placeholders |
| G2 | Phase 2 | Staging and pilot development within approved budgets, without invitations |
| G3 | Phase 3 | Phases 4 and 5 in parallel where dependencies allow, using synthetic data |
| G4 | Both phases 4 and 5 | Limited pilot within the approved cohort and invitation permissions |
| G5 | Phase 6 | Commercial validation in Stripe test mode |
| G6 | B01–B08 only | R01–R03 in order, within the approved live rollout scope |

If rejected, record the requested changes, reopen affected tasks and repeat the gate. After R03, submit the release report for human acceptance. Do not expand the audience automatically.

## Subagents — one task per assignment

1. Read your assigned row, its phase references and the orchestrator's brief. Confirm prerequisites and file ownership before editing. Report missing inputs or conflicts to the orchestrator.
2. Implement only your assigned deliverable. Keep changes within your files. Coordinate shared changes through the orchestrator. Do not dispatch other agents, edit the shared checklist, approve gates or start another row.
3. Follow [technical](docs/technical.md) and [safety](docs/safety.md) requirements. Use Supabase only for Auth and Railway for application hosting, PostgreSQL and files. Use synthetic development data. Keep secrets and private content out of logs, screenshots and commits.
4. Run the row's **Verify** steps and relevant regression checks. Include UI evidence for visual changes. Report unrun checks explicitly. Never claim a pass from inspection alone.
5. Return the handoff below. Do not merge into the shared branch or take external actions beyond the approved assignment. Spending, invitations, deployment and live billing require explicit authorization covering the action.

### Worker handoff

- **Task and status** — ID, ready for review or blocked
- **Changes** — files, behavior, revision or diff reference
- **Verification** — exact commands or manual steps, results and evidence links
- **Outstanding** — skipped checks, risks, conflicts or decisions needed
