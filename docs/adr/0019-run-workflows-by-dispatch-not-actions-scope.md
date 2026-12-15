# 19. Agents run workflows by dispatch, not with an actions scope

- Status: accepted, amended by ADR 21 (no actions: write, allowlist replaces the "never both" check) and ADR 23 (no workflows scope)
- Date: 2026-12-01
- Amends: ADR 16

## Context

ADR 16 added two opt-in scopes, `workflows` and `actions`, and made sure no single token holds
both. Two things weaken it:

- **`workflows` already includes running.** A pushed workflow runs on `push`, and its
  `permissions:` key can raise `GITHUB_TOKEN` above the organization's read-only default, to
  `actions`, `contents`, `packages` or `id-token: write`. GitHub only blocks this for fork PRs;
  the organization and enterprise settings choose the default, not a maximum. So "never both"
  separates tokens, not abilities.
- **`actions: write` is more than running.** It dispatches any workflow on any ref, including
  agent branches, so a `workflow_dispatch` workflow with secrets runs agent code. It also lets the
  agent cancel and delete runs and logs, disable workflows and delete caches.

The step-up (a login from the last 10 minutes) proves that a human logged in. It does not show
what they approved: after any routine re-login, the agent can request an elevated scope for any
repo the developer can push to.

## Decision

- **No `actions` scope.** The broker no longer knows it. `AGENT_SCOPES=actions` fails at startup,
  like any unknown scope. Deployments remove it before upgrading.
- **Run by dispatch.** Agents start workflows with `repository_dispatch`, which every agent token
  can send (`contents: write`). It runs the workflow from the default branch, so only reviewed code
  runs. A repository that wants a human to approve each run puts the job in an environment with
  required reviewers. To re-run CI, the agent pushes a commit. See [docs/workflows.md](../workflows.md).
- **Workflow edits stay human by default.** The `workflows` scope remains for deployments that meet
  the repository prerequisites. The recommended path is still that the agent leaves workflow
  changes uncommitted and a human commits them. The plugin's session text says so and no longer
  advertises scopes.
- **"Never both" check stays.** It still stops `actions: write` in `AGENT_PERMISSIONS` from
  coming together with `workflows`, which would also add cancel, delete and disable.

## Alternatives

- **Keep `actions` behind the step-up:** grants far more than running, on any ref, approved by a
  login that names neither scope nor repo.
- **Broker endpoint that dispatches or re-runs allowlisted workflows:** narrower than a token, but
  new broker code and state for what `repository_dispatch` and environments already provide.
- **Bind the step-up to intent (separate elevation login app, single-use login):** makes the
  approval visible on GitHub's device page, but cannot stop a pushed workflow from running.
  Reconsider if `workflows` is enabled widely.

## Consequences

- Repositories that need agent-triggered runs add an `on: repository_dispatch` workflow. Its
  payload must not choose the ref or the commands that run.
- Environment approval shows the run, not the payload; such workflows print the payload in a first
  job without the environment.
- Re-running failed jobs needs a push or a human.
- The agent app no longer needs *Actions: Read and write*; *Read-only* is enough for CI logs.
