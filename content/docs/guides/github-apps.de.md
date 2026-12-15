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
  jedes Konto, damit auch die anderen Organisationen in `GITHUB_ORG` sie installieren können. Der
  Broker verweigert Tokens für Konten außerhalb von `GITHUB_ORG`. Mit aktivem Webhook entfernt er
  auch deren Installationen.
* **Webhook:** Active, mit der URL der öffentlichen Webhook-Route
  (`https://<öffentlicher Host><actionsRoute.webhookPath>`) und einem zufälligen **Webhook
  secret**, zum Beispiel aus `openssl rand -hex 32`. Lege das Secret als `webhook-secret` ins
  Broker-Secret. Rolle zuerst den Broker mit `webhook.enabled: true` aus, denn GitHub zeigt
  fehlgeschlagene Zustellungen, bis die Route existiert. Ohne Webhook entferne den Haken bei
  **Active**. Fremde Installationen bleiben dann bestehen, bekommen aber keine Tokens.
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
  keine. GitHub sendet das Ereignis `installation` an jede App mit aktivem
  Webhook.
* **Private keys:** Erzeuge einen Schlüssel. Lege ihn nur als `private-key.pem` ins Broker-Secret.
  Lege ihn nie in ein Repository-Secret und nie auf einen Laptop. Lösche danach die heruntergeladene
  Datei.
* **Install App** auf **Only select repositories**: die Repositories, an denen Agenten arbeiten dürfen.
  Trage eine weitere Organisation in `GITHUB_ORG` ein (Chart: `config.org`) und rolle den Broker
  aus, bevor diese Organisation die App installiert. Sonst entfernt der Broker die Installation.
  Ein Entfernen lässt sich nicht rückgängig machen. Ein Owner der Organisation muss die App dann
  neu installieren und die Repositories neu auswählen.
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
  --from-literal=login-client-secret="$LOGIN_CLIENT_SECRET" \
  --from-literal=webhook-secret="$WEBHOOK_SECRET" \
  --from-literal=nats-password="$NATS_PASSWORD"
```

```yaml
existingSecret: token-broker-credentials
config:
  appId: "<agent app ID>"
  org: my-org
  loginClientId: "<login app client ID>"
  nats: # token records (ADR 22), braucht nats-password im Secret
    url: nats://nats.nats.svc:4222
webhook:
  enabled: true # braucht webhook-secret im Secret
actionsRoute:
  enabled: true
  webhookPath: /webhook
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
