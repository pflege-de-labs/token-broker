# Agent tokens in GitHub Actions

Workflows exchange their OIDC token for an agent token. The runners that can use the broker
depend on where the broker is reachable:

| Runner | Broker endpoint | Chart |
|---|---|---|
| GitHub-hosted | public `POST <public base URL>/token/actions` | `actionsRoute` |
| self-hosted with internal network access | internal `POST <internal URL>/token/actions` (or `/token`) | `httpRoute` or the Service |

`/token/actions` accepts Actions OIDC tokens and nothing else, so `actionsRoute` can be public.
It forwards exactly one path, POST only. Developer logins, probes and metrics stay internal.
Deployment specifics (URLs, runner labels, variables) live with the deployment, not here.

Workflows pick runner and broker from Actions variables, so one workflow serves both setups.
`AGENT_TOKEN_BROKER_ACTIONS_URL` is a base URL (the public one, or the internal one for
self-hosted runners). The workflow appends `/token/actions`. `AGENT_TOKEN_BROKER_URL` is the
internal URL for developer machines, not for workflows.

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

The token covers only the repo that the workflow runs in. The broker requires both the
`repository` claim and the `sub` claim to name the requested repo. The `sub` claim has the classic
form `repo:owner/name:…` or the immutable form `repo:owner@ID/name@ID:…`, and the broker checks the
IDs against the signed ID claims. The token expires after 1h.

## Restricting refs and workflows (optional)

By default any workflow in a repo that has the app installed can get a token. Two chart values
narrow that. Both are lists of patterns where `*` matches any characters, including `/`:

```yaml
config:
  actionsOidc:
    # `ref` claim: only the default branch and release tags
    allowedRefs: [refs/heads/main, "refs/tags/v*"]
    # `job_workflow_ref` claim: only a shared agent workflow
    allowedWorkflows: ["my-org/agent-workflows/.github/workflows/agent.yml@*"]
```

A request must match one pattern of each configured list. Empty lists apply no restriction.
Pull request runs carry `ref: refs/pull/<n>/merge`, so `allowedRefs` without `refs/pull/*` blocks agents on PRs.

## Scopes

A workflow gets the `workflows` [scope](scopes.md) only if three conditions hold: the request
body has `"scope":"workflows"`, the deployment enables the scope, and the `job_workflow_ref` of the
workflow matches `config.actionsOidc.scopeWorkflows`. That list is empty by default, so no workflow
gets the scope.
