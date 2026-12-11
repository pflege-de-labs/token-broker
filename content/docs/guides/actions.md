---
title: Get agent tokens in GitHub Actions
weight: 2
---

Workflows exchange their OIDC token for an agent token. Where the broker is reachable decides
which runners can use it.

| Runner | Broker endpoint | Chart |
| --- | --- | --- |
| GitHub-hosted | public `POST <public base URL>/token/actions` | `actionsRoute` |
| self-hosted with internal network access | internal `POST <internal URL>/token/actions` (or `/token`) | `httpRoute` or the Service |

`/token/actions` accepts Actions OIDC tokens and nothing else. For this reason `actionsRoute` can be
public. It forwards exactly one path and only `POST`. Developer logins, probes and metrics stay
internal.

## Workflow

Workflows pick the runner and the broker URL from Actions variables. One workflow then serves both
setups:

```yaml
jobs:
  agent:
    runs-on: ${{ vars.AGENT_RUNNER || 'ubuntu-latest' }}
    permissions:
      id-token: write
      contents: read
    steps:
      - id: agent
        env:
          BROKER: ${{ vars.AGENT_TOKEN_BROKER_ACTIONS_URL }}
        run: |
          oidc=$(curl -fsS -H "Authorization: Bearer $ACTIONS_ID_TOKEN_REQUEST_TOKEN" \
            "$ACTIONS_ID_TOKEN_REQUEST_URL&audience=token-broker" | jq -r .value)
          token=$(curl -fsS "$BROKER/token/actions" -H "Authorization: Bearer $oidc" \
            -d "{\"repo\":\"$GITHUB_REPOSITORY\"}" | jq -r .token)
          echo "::add-mask::$token"
          echo "token=$token" >> "$GITHUB_OUTPUT"
      - uses: anthropics/claude-code-action@v1
        with:
          github_token: ${{ steps.agent.outputs.token }}
```

The audience must match `ACTIONS_OIDC_AUDIENCE` (default `token-broker`).
`AGENT_TOKEN_BROKER_ACTIONS_URL` is the Actions variable of the organization that holds the base
URL of the broker for workflows. For GitHub-hosted runners, it is the public route. For self-hosted
runners, it is the internal URL. The workflow appends `/token/actions`.

`AGENT_TOKEN_BROKER_URL` is the internal URL for developer machines
([Dev Container](../../getting-started/devcontainer/)). The public route does not serve their
logins.

The token covers only the repository that the workflow runs in. The broker requires that the
`repository` claim and `sub` both name the requested repository. `sub` is either the classic
`repo:owner/name:…` or the immutable `repo:owner@ID/name@ID:…`. The broker checks the IDs of the
immutable form against the signed ID claims. The token expires after one hour.

## Restrict refs and workflows

By default, any workflow in a repository that has the app installed can get a token. Two chart
values narrow that. Both are lists of patterns. In a pattern, `*` matches any characters, including
`/`:

```yaml
config:
  actionsOidc:
    # `ref` claim: only the default branch and release tags
    allowedRefs: [refs/heads/main, "refs/tags/v*"]
    # `job_workflow_ref` claim: only a shared agent workflow
    allowedWorkflows: ["my-org/agent-workflows/.github/workflows/agent.yml@*"]
```

A request must match one pattern of each configured list. Empty lists apply no restriction. Pull
request runs carry `ref: refs/pull/<n>/merge`, so `allowedRefs` without `refs/pull/*` blocks
agents on pull requests.

## Request a scope

To get the `workflows` [scope](../scopes/), a workflow sends `"scope":"workflows"` in the request
body. The workflow gets the scope only if the deployment enables it and the `job_workflow_ref` of
the workflow matches `config.actionsOidc.scopeWorkflows`. That list is empty by default, so no
workflow gets a scope.
