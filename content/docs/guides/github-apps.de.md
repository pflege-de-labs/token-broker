---
title: GitHub-Apps einrichten
weight: 1
---

Der Broker braucht zwei GitHub-Apps im Besitz der Organisation. Die Einstellungen findest du unter
**Organization settings → Developer settings → GitHub Apps**.

| | Agent-App | Login-App |
| --- | --- | --- |
| Zweck | Identität, als die Agenten committen, pushen und Pull Requests öffnen | Weist nach, wer ein Entwickler ist (Device Flow) |
| Repository-Berechtigungen | Contents RW, Pull requests RW, Issues RW, Metadata R; Workflows RW nur für den [Scope `workflows`](../scopes/) | keine |
| Berechtigungen für Organisation / Konto | keine | keine |
| Device Flow | aus | an |
| Installiert | auf ausgewählten Repositories | nicht nötig |
| Broker-Konfiguration | `GITHUB_APP_ID`, privater Schlüssel | `LOGIN_APP_CLIENT_ID`, Client-Secret |

## Agent-App {#agent-app}

* Besitzer ist die Organisation, kein persönliches Konto. **Where can this app be installed:**
  nur auf diesem Konto.
* **Webhook:** Active nicht angehakt. Der Broker empfängt keine Ereignisse.
* **Identifying and authorizing users:** keine Callback-URL, **Request user authorization (OAuth)
  during installation** aus, **Enable Device Flow** aus. Lass sie aus, denn ein User-Token
  dieser App handelt als der Entwickler.
* **Repository permissions:** Contents, Pull requests und Issues **Read and write**, Metadata
  **Read-only**. Alles andere **No access**, insbesondere:
  * Workflows. Die Ausnahme ist ein Deployment, das den [Scope](../scopes/) `workflows` aktiviert,
    und dann erst nach den dort genannten Voraussetzungen für das Repository. Default-Tokens
    bekommen ihn nie.
  * Actions, Checks und Commit statuses über **Read-only** hinaus. Lesezugriff reicht für
    CI-Runs, Logs und Check-Ergebnisse in privaten Repositories (trage sie auch in
    `agentPermissions` ein). Mit Schreibzugriff kann der Agent einen erforderlichen Check als grün
    melden. Agenten starten Workflows mit
    [`repository_dispatch`](../scopes/#running-workflows-by-dispatch).
  * Administration, Secrets und Environments, damit die App weder Repositories noch Secrets
    verwalten kann.
* **Organization** und **Account permissions:** überall **No access**. **Subscribe to events:**
  keine.
* **Private keys:** Erzeuge einen Schlüssel. Lege ihn nur als `private-key.pem` ins Broker-Secret.
  Lege ihn nie in ein Repository-Secret und nie auf einen Laptop. Lösche danach die heruntergeladene
  Datei.
* **Install App** auf **Only select repositories**: die Repositories, an denen Agenten arbeiten dürfen.
* Die App ist in keinem Ruleset ein Bypass-Actor.
* Notiere die **App ID** (`config.appId`).

Jedes Repository, auf dem die App installiert ist, muss außerdem
[Review-Regeln](../review-rules/) setzen.

Der Broker fordert pro Token nur die vier Berechtigungen an, deshalb erweitert eine größere
Berechtigung der App nichts für Agenten. `AGENT_PERMISSIONS` (Chart: `config.agentPermissions`)
ändert diese Menge. `AGENT_SCOPES` (Chart: `config.scopes`) ergänzt Workflows für Tokens, die sie
anfordern.

Jede Installation muss jede angeforderte Berechtigung akzeptieren. Sonst verweigert GitHub das
Token. Halte die App minimal. Der private Schlüssel allein kann Tokens mit allem ausstellen, was die
App hat.

## Login-App {#login-app}

* Besitzer ist die Organisation. Installiere nur auf diesem Konto.
* **Webhook:** Active nicht angehakt.
* **Repository**, **Organization** und **Account permissions:** überall **No access**.
* **Enable Device Flow** an. **Expire user authorization tokens** an: Login-Tokens leben 8
  Stunden.
* Callback-URL: Der Device Flow braucht keine. Wenn das Formular eine verlangt, nimm die
  Broker-URL.
* **Request user authorization (OAuth) during installation** aus. Die App muss nicht installiert
  sein.
* Notiere die **Client ID** (`config.loginClientId`). Der Broker liefert sie unter
  `/login-app` an Clients aus.
* Erzeuge ein Client-Secret. Lege es nur als `login-client-secret` ins Broker-Secret.

## Broker-Secret und Values {#broker-secret-and-values}

```sh
kubectl create secret generic token-broker-credentials \
  --from-file=private-key.pem=<agent-app>.private-key.pem \
  --from-literal=login-client-secret="$LOGIN_CLIENT_SECRET"
```

```yaml
existingSecret: token-broker-credentials
config:
  appId: "<agent app ID>"
  org: my-org
  loginClientId: "<login app client ID>"
```

Nutze einen externen Secret-Manager, statt das Secret von Hand anzulegen.

## Commit-Identität des Agenten {#commit-identity-of-the-agent}

Die Commit-E-Mail des Bots verwendet die Bot-User-ID, nicht die App-ID:

```sh
id=$(gh api "/users/<app-slug>%5Bbot%5D" --jq .id)
echo "<app-slug>[bot] <${id}+<app-slug>[bot]@users.noreply.github.com>"
```

GitHub signiert Commits, die per API mit einem Installation-Token entstehen, und ordnet sie
automatisch dieser Identität zu.

## Zugangsdaten rotieren {#rotate-credentials}

* Privater Schlüssel der Agent-App: neuen Schlüssel erzeugen, Secret aktualisieren, Broker neu
  ausrollen (die Checksum-Annotation des Charts deckt nur ein vom Chart verwaltetes Secret ab),
  dann den alten Schlüssel löschen.
* Client-Secret der Login-App: gleiche Reihenfolge. Login-Tokens der Entwickler bleiben gültig.
  Sie werden gegen die App geprüft, nicht gegen das Secret.
