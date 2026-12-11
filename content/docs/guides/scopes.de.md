---
title: Workflows bearbeiten oder ausführen
weight: 3
---

Agent-Tokens können committen, pushen, Pull Requests öffnen und an Issues arbeiten. Sie können
`.github/workflows/` nicht ändern und Workflows nicht mit `actions: write` starten oder neu
ausführen.

* Bearbeiten: Standardmäßig committet der Agent Änderungen an Workflows nicht selbst. Ein
  Mensch committet sie. Ein Deployment kann den optionalen
  [Scope `workflows`](#the-workflows-scope) aktivieren, nach den
  [Voraussetzungen für das Repository](#before-enabling-workflows-on-a-repository).
* Ausführen: Der Agent sendet einen [`repository_dispatch`](#running-workflows-by-dispatch) an
  einen geprüften Workflow oder pusht einen Commit, um die CI neu laufen zu lassen. Einen Scope
  `actions` gibt es nicht
  ([ADR 19](https://github.com/pflege-de-labs/token-broker/blob/main/docs/adr/0019-run-workflows-by-dispatch-not-actions-scope.md)).

## Workflows per Dispatch ausführen {#running-workflows-by-dispatch}

`repository_dispatch` braucht nur `contents: write`, das jedes Agent-Token hat. Es führt die
Workflow-Datei aus dem Default-Branch aus, also nur geprüften Code. Soll ein Mensch jeden Lauf
freigeben, lege den Job in ein Environment mit erforderlichen Reviewern:

```yaml
on:
  repository_dispatch:
    types: [agent-release]
jobs:
  request:              # ohne Environment: zeigt dem Reviewer, was angefordert wurde
    runs-on: ubuntu-latest
    steps:
      - run: printf '```json\n%s\n```\n' "$PAYLOAD" >> "$GITHUB_STEP_SUMMARY"  # als Text, nicht Markdown
        env:
          PAYLOAD: ${{ toJSON(github.event.client_payload) }}
  release:
    needs: request
    environment: agent-release   # erforderliche Reviewer
    runs-on: ubuntu-latest
    steps: [...]
```

```sh
agent-gh api repos/acme/app/dispatches -f event_type=agent-release   # `gh` im Devcontainer
```

Der Payload darf weder den auszucheckenden Ref noch die auszuführenden Befehle bestimmen. Er darf
Schritte nur über `env:` erreichen, nie über `${{ }}` innerhalb von `run:`.

Kein Scope gewährt `actions: write`. Diese Berechtigung startet jeden Workflow auf jedem Ref, auch
auf Agent-Branches. Sie erlaubt dem Agenten außerdem, Runs und Logs abzubrechen und zu löschen, Workflows
zu deaktivieren und Caches zu löschen.

## Der Scope `workflows` {#the-workflows-scope}

| Scope | Fügt hinzu | Wofür |
| --- | --- | --- |
| `default` | nichts | alles andere |
| `workflows` | `workflows: write` | Änderungen unter `.github/workflows/` pushen |

### Aktivieren {#enable}

1. Erteile der Agent-App **Workflows: Read and write** und akzeptiere die Berechtigung
   auf jeder Installation ([GitHub Apps einrichten](../github-apps/)). GitHub verweigert Tokens für
   Installationen, die die Berechtigung nicht akzeptieren.
2. Setze die Chart-Werte:

   ```yaml
   config:
     scopes: [workflows]          # AGENT_SCOPES
     actionsOidc:
       # Workflows that may request a scope (ACTIONS_SCOPE_WORKFLOWS); empty: none.
       scopeWorkflows: ["acme/app/.github/workflows/release.yml@refs/heads/main"]
   ```

   Der Broker startet nicht, wenn `agentPermissions` `actions: write` enthält, während
   `workflows` aktiviert ist.

### Verwenden {#use}

Entwickler: Melde dich neu an und fordere den Scope innerhalb von 10 Minuten an. Der
Broker prüft, dass der Login so aktuell ist, damit ein Agent sich mit einem zwischengespeicherten
Login nicht selbst höherstufen kann. Der Broker prüft nicht, was der Entwickler freigeben wollte.
Nach jedem neuen Login kann der Agent den Scope für jedes Repository anfordern, in das der
Entwickler pushen darf.

```sh
agent-token --login                              # in Claude Code: ! agent-token --login
AGENT_TOKEN_SCOPE=workflows agent-commit -m "ci: …"
```

Das erhöhte Token wird für seine eine Stunde zwischengespeichert. Aufrufe ohne
`AGENT_TOKEN_SCOPE` nutzen weiter das Default-Token. `AGENT_TOKEN_SCOPE=workflows agent-run`
führt eine ganze Sitzung mit dem Scope aus. Der Scope endet nach einer Stunde, weil die Erneuerung
einen weiteren frischen Login braucht.

Workflows: Füge `"scope":"workflows"` zum Request-Body hinzu. Nur Workflows, die zu
`scopeWorkflows` passen, erhalten ihn. Siehe [Agent-Tokens in GitHub Actions holen](../actions/).

### Bevor du `workflows` für ein Repository aktivierst {#before-enabling-workflows-on-a-repository}

Ein gepushter Workflow läuft über seinen `push`- oder `pull_request`-Trigger. Sein
`permissions:`-Schlüssel kann das `GITHUB_TOKEN` über den schreibgeschützten Standard der
Organisation hinaus anheben, auf `actions`, `contents`, `packages` oder `id-token: write`. GitHub
verhindert das nur bei Pull Requests aus Forks. Ein Agent mit `workflows` kann also Code
ausführen, den er selbst geschrieben hat, mit einem schreibenden Token und allem, was dieser
Branch erreicht. Mache Agent-Branches zuerst unprivilegiert:

* Secrets nur in Environments, deren Deployment-Branch-Richtlinie nur geschützte Branches
  zulässt, mit erforderlichen Reviewern für Produktion. Keine Repository- oder
  Organisations-Secrets.
* `ACTIONS_ALLOWED_REFS` auf geschützte Branches beschränkt, damit ein Workflow auf einem
  Agent-Branch selbst kein Agent-Token bekommt.
* Cloud-OIDC-Vertrauensrichtlinien an einen `ref` oder ein `environment` gebunden, nicht nur an
  das Repository.
* Rulesets schützen jeden Branch und Tag, auf den das `GITHUB_TOKEN` pushen kann oder dem
  Releases, Pakete oder Deployments vertrauen.
* Standardberechtigungen des `GITHUB_TOKEN` der Organisation schreibgeschützt (ein Standard, keine
  Obergrenze). **Allow GitHub Actions to create and approve pull requests** aus.
* Selbst gehostete Runner-Gruppen auf ausgewählte Workflows auf geschützten Branches beschränkt.
* `.github/workflows/` gehört in `CODEOWNERS` einem menschlichen Team. Code-Owner-Review ist
  bereits Pflicht ([Review-Regeln setzen](../review-rules/)).

Selbst dann kann der Agent mit diesem Token Runs abbrechen oder löschen, Caches löschen und Pakete
pushen.
