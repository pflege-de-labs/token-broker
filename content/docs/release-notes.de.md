---
title: Versionshinweise
weight: 99
---

Releases sind Tags `vX.Y.Z` auf `main`. Die
[Release-Seite](https://github.com/pflege-de-labs/token-broker/releases) listet, was sich in jedem
Release geändert hat, und enthält die Assets. Das Projekt veröffentlicht das signierte
Container-Image unter `ghcr.io/pflege-de-labs/token-broker`. Jedes Release hängt die Client-Skripte
als `agent-token-<version>.tar.gz` mit einer `checksums.txt` an.

Das Helm-Chart hat eine eigene Version. Das Projekt veröffentlicht es unter
`oci://ghcr.io/pflege-de-labs/charts`, wenn sich `version` in seiner `Chart.yaml` auf `main`
ändert.

## Unreleased {#unreleased}

* Inkompatibel: Der Scope `actions` entfällt. Entferne ihn vor dem Upgrade aus
  `AGENT_SCOPES` (Chart `config.scopes`), sonst startet der Broker nicht. Agenten starten geprüfte
  Workflows stattdessen mit `repository_dispatch`. Siehe
  [Workflows per Dispatch ausführen](../guides/scopes/#running-workflows-by-dispatch).
* Der Agent-Token-Scope `workflows` ist optional. Clients fordern ihn mit `scope` in `POST /token`
  oder `AGENT_TOKEN_SCOPE` an. Ein Deployment aktiviert ihn mit `AGENT_SCOPES` (Chart
  `config.scopes`) und `ACTIONS_SCOPE_WORKFLOWS` (Chart `config.actionsOidc.scopeWorkflows`). Siehe
  [Scopes](../guides/scopes/).
* `agent-token --login` startet immer einen neuen Device Flow.
* Audit-Log und Token-Metriken tragen ein Attribut `scope`.

Auch diese Dokumentation ist versioniert. Wähle im Menü **Versionen** die Version, die du
betreibst.
