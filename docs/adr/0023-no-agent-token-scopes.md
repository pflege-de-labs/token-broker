# 23. No agent token scopes

- Status: proposed
- Date: 2026-12-15
- Supersedes: ADR 16
- Amends: ADR 19 (the `workflows` scope is gone too), ADR 21 (allowlist without workflows)

## Context

ADR 16 added opt-in scopes, and ADR 19 removed the `actions` scope. The only scope left was
`workflows`: it added `workflows: write` after a login from the last 10 minutes, or for Actions
workflows listed in `ACTIONS_SCOPE_WORKFLOWS`. No deployment enabled it. The agent app no longer
holds the Workflows permission, so GitHub refuses any token that asks for it.

The step-up check proved that a human logged in recently. It did not show what that human
approved. A scope that nobody uses still keeps that weak point, its configuration and its tests.

## Decision

- The broker has one permission set per deployment: `AGENT_PERMISSIONS`, within the allowlist of
  ADR 21. Workflows is not on the allowlist.
- `POST /token` accepts no scope. A request with `scope` other than `default` gets HTTP 400, so
  an old client cannot believe that it got `workflows: write`.
- If `AGENT_SCOPES` or `ACTIONS_SCOPE_WORKFLOWS` is set, the broker refuses to start. If
  `config.scopes` or `config.actionsOidc.scopeWorkflows` is set, the chart refuses to render.
- The client no longer reads `AGENT_TOKEN_SCOPE`. Agents leave workflow changes uncommitted, and a
  human commits them. Agents start workflows with `repository_dispatch` (ADR 19).
- The token request metric loses its `scope` label.

## Alternatives

- **Keep the scope, disabled:** code, configuration and documentation for a path that the app
  cannot serve, with a step-up check that proves less than it seems to.
- **Leave the scope code and drop only the permission:** a deployment that enables the scope gets
  an error from GitHub at request time, not a clear error at startup.

## Consequences

- Deployments with `scopes: []` or without the key keep working. A deployment that lists a scope
  must delete the key before the upgrade.
- An agent that must change a workflow hands the change to a human. A new need for workflow edits
  needs a new ADR, together with the repository prerequisites that ADR 16 listed.
- If `AGENT_TOKEN_SCOPE` is set, clients older than this release still send `scope`, and the
  broker answers with HTTP 400. Without the variable, they keep working.
- `docs/scopes.md` becomes `docs/workflows.md` and keeps only the dispatch guidance.
