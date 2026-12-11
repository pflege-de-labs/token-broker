---
title: Edit or run workflows
weight: 3
---

Agent tokens can commit, push, open pull requests and work on issues. They cannot change
`.github/workflows/` or dispatch and re-run workflows with `actions: write`.

* Edit: by default, the agent leaves workflow changes uncommitted and a human commits them. A
  deployment can enable the opt-in [`workflows` scope](#the-workflows-scope), after the
  [repository prerequisites](#before-enabling-workflows-on-a-repository).
* Run: the agent sends a [`repository_dispatch`](#running-workflows-by-dispatch) to a reviewed
  workflow, or pushes a commit to re-run CI. There is no `actions` scope
  ([ADR 19](https://github.com/pflege-de-labs/token-broker/blob/main/docs/adr/0019-run-workflows-by-dispatch-not-actions-scope.md)).

## Running workflows by dispatch {#running-workflows-by-dispatch}

`repository_dispatch` needs only `contents: write`, which every agent token has. It runs the
workflow file from the default branch, so only reviewed code runs. To make a human approve each
run, put the job in an environment with required reviewers:

```yaml
on:
  repository_dispatch:
    types: [agent-release]
jobs:
  request:              # no environment: shows the reviewer what was asked
    runs-on: ubuntu-latest
    steps:
      - run: printf '```json\n%s\n```\n' "$PAYLOAD" >> "$GITHUB_STEP_SUMMARY"  # fenced: shown as text
        env:
          PAYLOAD: ${{ toJSON(github.event.client_payload) }}
  release:
    needs: request
    environment: agent-release   # required reviewers
    runs-on: ubuntu-latest
    steps: [...]
```

```sh
agent-gh api repos/acme/app/dispatches -f event_type=agent-release   # `gh` in the devcontainer
```

The payload must not choose the ref to check out or the commands to run. It must reach steps only
through `env:`, never through `${{ }}` inside `run:`.

No scope grants `actions: write`. That permission dispatches any workflow on any ref, including
agent branches. It also lets the agent cancel and delete runs and logs, disable workflows and delete
caches.

## The `workflows` scope {#the-workflows-scope}

| Scope | Adds | For |
| --- | --- | --- |
| `default` | nothing | everything else |
| `workflows` | `workflows: write` | pushing changes under `.github/workflows/` |

### Enable

1. Grant the agent app **Workflows: Read and write** and accept it on every installation
   ([Set up the GitHub Apps](../github-apps/)). GitHub refuses tokens for installations that do
   not accept the permission.
2. Set the chart values:

   ```yaml
   config:
     scopes: [workflows]          # AGENT_SCOPES
     actionsOidc:
       # Workflows that may request a scope (ACTIONS_SCOPE_WORKFLOWS); empty: none.
       scopeWorkflows: ["acme/app/.github/workflows/release.yml@refs/heads/main"]
   ```

   The broker does not start if `agentPermissions` contains `actions: write` while `workflows` is
   enabled.

### Use

Developers: log in again, then request the scope within 10 minutes. The broker checks that the
login is that recent, so an agent cannot elevate itself with a cached login. The broker does not
check what the developer meant to approve. After any re-login, the agent can request the scope for
any repository that the developer can push to.

```sh
agent-token --login                              # in Claude Code: ! agent-token --login
AGENT_TOKEN_SCOPE=workflows agent-commit -m "ci: …"
```

The elevated token is cached for its hour. Calls without `AGENT_TOKEN_SCOPE` keep using the
default token. `AGENT_TOKEN_SCOPE=workflows agent-run` runs a whole session with the scope. The
scope ends after one hour, because renewing it needs another fresh login.

Workflows: add `"scope":"workflows"` to the request body. Only workflows matching
`scopeWorkflows` get it. See [Get agent tokens in GitHub Actions](../actions/).

### Before enabling `workflows` on a repository {#before-enabling-workflows-on-a-repository}

A pushed workflow runs on its `push` or `pull_request` trigger. Its `permissions:` key can raise
`GITHUB_TOKEN` above the read-only default of the organization, to `actions`, `contents`,
`packages` or `id-token: write`. GitHub prevents that only for pull requests from forks. An agent
with `workflows` can therefore run code it wrote, with a write token and whatever that branch can
reach. Make agent branches unprivileged first:

* Secrets only in environments whose deployment branch policy allows protected branches only,
  with required reviewers for production. No repository or organization secrets.
* `ACTIONS_ALLOWED_REFS` limited to protected branches, so a workflow on an agent branch cannot get
  an agent token itself.
* Cloud OIDC trust policies pinned to a `ref` or `environment`, not only the repository.
* Rulesets protect every branch and tag that `GITHUB_TOKEN` can push to or that releases,
  packages or deployments trust.
* Organization default `GITHUB_TOKEN` permissions read-only (a default, not a cap); **Allow GitHub
  Actions to create and approve pull requests** off.
* Self-hosted runner groups limited to selected workflows on protected branches.
* `.github/workflows/` owned by a human team in `CODEOWNERS`. Code owner review is already
  required ([Set review rules](../review-rules/)).

Even then, the agent can use that token to cancel or delete runs, delete caches and push packages.
