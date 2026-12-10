---
title: Agent-Tokens in GitHub Actions holen
weight: 2
---

Workflows tauschen ihr OIDC-Token gegen ein Agent-Token. Die Erreichbarkeit des Brokers bestimmt,
welche Runner ihn nutzen können.

| Runner | Broker-Endpunkt | Chart |
| --- | --- | --- |
| GitHub-gehostet | öffentlich `POST <public base URL>/token/actions` | `actionsRoute` |
| selbst gehostet mit Zugang zum internen Netz | intern `POST <internal URL>/token/actions` (oder `/token`) | `httpRoute` oder der Service |

`/token/actions` akzeptiert Actions-OIDC-Tokens und sonst nichts. Deshalb kann `actionsRoute`
öffentlich sein. Sie leitet genau einen Pfad weiter und nur `POST`. Entwickler-Logins, Probes und
Metriken bleiben intern.

## Workflow {#workflow}

Workflows wählen den Runner und die Broker-URL aus Actions-Variablen. Ein Workflow bedient dann
beide Setups:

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

Die Audience muss zu `ACTIONS_OIDC_AUDIENCE` passen (Standard `token-broker`).
`AGENT_TOKEN_BROKER_ACTIONS_URL` ist die Actions-Variable der Organisation, die die Basis-URL des
Brokers für Workflows enthält. Für GitHub-gehostete Runner ist das die öffentliche Route. Für selbst
gehostete Runner ist es die interne URL. Der Workflow hängt `/token/actions` an.

`AGENT_TOKEN_BROKER_URL` ist die interne URL für Entwicklerrechner
([Dev Container](../../getting-started/devcontainer/)). Die öffentliche Route bedient deren
Anmeldungen nicht.

Das Token gilt nur für das Repository, in dem der Workflow läuft. Der Broker verlangt, dass die
Claims `repository` und `sub` beide das angeforderte Repository nennen. `sub` ist entweder die
klassische Form `repo:owner/name:…` oder die unveränderliche Form `repo:owner@ID/name@ID:…`. Der
Broker prüft die IDs der unveränderlichen Form gegen die signierten ID-Claims. Das Token läuft nach
einer Stunde ab.

## Refs und Workflows einschränken {#restrict-refs-and-workflows}

Standardmäßig darf jeder Workflow in einem Repository, auf dem die App installiert ist, ein Token
bekommen. Zwei Chart-Values schränken das ein. Beide sind Listen von Mustern. In einem Muster steht
`*` für beliebige Zeichen einschließlich `/`:

```yaml
config:
  actionsOidc:
    # `ref` claim: only the default branch and release tags
    allowedRefs: [refs/heads/main, "refs/tags/v*"]
    # `job_workflow_ref` claim: only a shared agent workflow
    allowedWorkflows: ["my-org/agent-workflows/.github/workflows/agent.yml@*"]
```

Eine Anfrage muss einem Muster jeder konfigurierten Liste entsprechen. Leere Listen schränken
nichts ein. Läufe für Pull Requests tragen `ref: refs/pull/<n>/merge`. Daher sperrt `allowedRefs`
ohne `refs/pull/*` Agenten in Pull Requests.

## Einen Scope anfordern {#request-a-scope}

Um den [Scope](../scopes/) `workflows` zu erhalten, sendet ein Workflow `"scope":"workflows"` im
Request-Body. Der Workflow erhält den Scope nur, wenn das Deployment ihn aktiviert und der
`job_workflow_ref` des Workflows zu `config.actionsOidc.scopeWorkflows` passt. Diese Liste ist
standardmäßig leer, also bekommt kein Workflow einen Scope.
