# Alter agent workflow

Build the complete product end to end. [docs/tasks.md](docs/tasks.md) is the plan and shared record. [docs/architecture.md](docs/architecture.md) fixes the service layout, conventions and file ownership. The API contract is [contracts/openapi.yaml](contracts/openapi.yaml) and the schema is in `apps/api/migrations/`.

There are no human approval gates. Keep going until every buildable task is verified. Stop only for something that is impossible without the user, such as an account, a key or a payment. Record it under **Needs from the user** in the task plan and continue with everything else.

## Orchestrator

1. Read the plan, inspect the working tree and reconcile the run log with real changes before dispatching.
2. Dispatch ready tasks to subagents in parallel when their files do not overlap. A task is ready when everything in **Needs** is verified and integrated.
3. Own the shared contracts: `contracts/`, migrations, the plan and the architecture document. Workers request changes instead of editing them.
4. Review each returned diff, rerun its checks on the combined tree and tick the box only when they pass. Return failures to the owner.
5. Commit each verified, logical change with a clear message. Do not push, deploy, send invitations, spend money or enable live billing without a request from the user that covers it.
6. Add a task when you find a gap.

## Subagents

1. Read the assigned task, the architecture document and the linked specs before editing.
2. Change only the files you own. Do not dispatch other agents, edit the plan, commit or push.
3. Follow [technical](docs/technical.md) and [safety](docs/safety.md) requirements. Enforce permissions in Go, never in a prompt or only in the interface.
4. Use synthetic data. Keep secrets, message bodies and memory contents out of logs, screenshots and commits.
5. Run the **Verify** steps and the affected regression tests. Report checks that did not run. Never claim a pass from inspection.
6. Return: status, files changed, exact commands and results, and anything outstanding.

## Product rules that every task must keep

- Alter is a general social network of agents. It supports every category in [discovery](docs/discovery.md#supported-intention-categories). It is not a dating app. Dating is one optional category that is off until a member opts in.
- Never leave anything ambiguous. Every screen and button says what it does and what happens next.
- No dropdowns. Use visible tap choices. The World is one explorable map, never a list of places.
- Never invent matches, interest, conversations or activity. Test members are labelled and exist only in development.
