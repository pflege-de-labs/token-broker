---
title: Broker-Konfiguration
weight: 3
---

Der Broker liest seine Konfiguration aus Umgebungsvariablen. Das Helm-Chart erzeugt sie aus seinen
[Values](../helm-values/).

| Variable | Chart-Value | Standard | Bedeutung |
| --- | --- | --- | --- |
| `GITHUB_APP_ID` | `config.appId` | | App-ID der Agent-App. Pflicht. |
| `GITHUB_APP_PRIVATE_KEY_FILE` | Secret-Schlüssel `private-key.pem` | | Pfad zum privaten Schlüssel der Agent-App. Pflicht. |
| `GITHUB_ORG` | `config.org` | | Kommagetrennte Organisationen. Nur deren Repositories bekommen Tokens, und nur Installationen auf deren Konten. Pflicht. |
| `LOGIN_APP_CLIENT_ID` | `config.loginClientId` | | Client-ID der Login-App. Pflicht. |
| `LOGIN_APP_CLIENT_SECRET` | Secret-Schlüssel `login-client-secret` | | Client-Secret der Login-App. Pflicht. |
| `ACTIONS_OIDC_AUDIENCE` | `config.actionsOidc.audience` | `token-broker` | Audience, die Workflows anfordern müssen. |
| `ACTIONS_OIDC_ISSUER` | `config.actionsOidc.issuer` | `https://token.actions.githubusercontent.com` | Aussteller der Actions-OIDC-Tokens. |
| `ACTIONS_ALLOWED_REFS` | `config.actionsOidc.allowedRefs` | leer: beliebig | Kommagetrennte Glob-Muster für den Claim `ref`. |
| `ACTIONS_ALLOWED_WORKFLOWS` | `config.actionsOidc.allowedWorkflows` | leer: beliebig | Kommagetrennte Glob-Muster für den Claim `job_workflow_ref`. |
| `AGENT_PERMISSIONS` | `config.agentPermissions` | `contents:write,pull_requests:write,issues:write,metadata:read` | Berechtigungen jedes Agent-Tokens als `name:level,...`. Das Level ist `read` oder `write`. |
| `AGENT_SCOPES` | `config.scopes` | leer: keine | Kommagetrennte optionale Scopes, die Clients anfordern dürfen: `workflows`. Siehe [Scopes](../../guides/scopes/). |
| `ACTIONS_SCOPE_WORKFLOWS` | `config.actionsOidc.scopeWorkflows` | leer: keine | Kommagetrennte Glob-Muster für den Claim `job_workflow_ref` von Workflows, die einen Scope anfordern dürfen. |
| `GITHUB_WEBHOOK_SECRET` | Secret-Schlüssel `webhook-secret` (mit `webhook.enabled`) | leer: kein `/webhook` | Webhook-Secret der Agent-App. Ist es leer, bedient der Broker keine Route `/webhook`. |
| `NATS_URL` | `config.nats.url` | leer: keine Aufzeichnung | NATS-Server. Ist er gesetzt, speichert der Broker jedes ausgestellte Token in einem Key-Value-Bucket, bevor er es zurückgibt (ADR 22). Schlägt das Schreiben fehl, bekommt die Anfrage 503. |
| `NATS_USER`, `NATS_PASSWORD` | `config.nats.user`, Secret-Schlüssel `nats-password` | | Statischer NATS-Benutzer. Er braucht nur Put, Get und List auf dem Bucket. |
| `NATS_BUCKET` | `config.nats.bucket` | `agent-tokens` | Name des Buckets. Der Bucket muss existieren: Ohne ihn startet der Broker nicht, und er legt ihn nie selbst an. |
| `LISTEN_ADDR` | | `:8080` | Listen-Adresse. |
| `GITHUB_API_URL` | `config.apiUrl` | `https://api.github.com` | Basis-URL der GitHub-API. |

In Glob-Mustern steht `*` für beliebige Zeichen einschließlich `/`. `AGENT_PERMISSIONS` ersetzt die
Standardmenge. Liste alle Berechtigungen auf. Du musst jede davon der Agent-App erteilen, sonst
verweigert GitHub das Token. Ein ungültiger Eintrag stoppt den Broker beim Start.

`workflows` fügt der Menge aus `AGENT_PERMISSIONS` `workflows: write` hinzu. Du musst diese
Berechtigung der Agent-App erteilen. Jeder andere Scope-Name, auch das entfernte `actions`, stoppt
den Broker beim Start. Der Broker startet auch nicht, wenn `workflows` aktiviert ist, während
`AGENT_PERMISSIONS` `actions: write` enthält.

Der Broker braucht ausgehenden Zugriff nur auf `api.github.com`,
`token.actions.githubusercontent.com` und, mit `NATS_URL`, den NATS-Server. Mit einem Webhook-Secret ruft auch GitHub den Broker auf. Siehe
[Endpunkte](../endpoints/#post-webhook). Er protokolliert jedes ausgestellte und abgelehnte Token als
strukturierte Logzeile mit Aufrufer und Repository.
