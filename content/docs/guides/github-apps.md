---
title: Set up the GitHub Apps
weight: 1
---

The broker needs two organization-owned GitHub Apps. Settings live under **Organization settings →
Developer settings → GitHub Apps**.

| | Agent app | Login app |
| --- | --- | --- |
| Purpose | Identity agents commit, push and open pull requests as | Proves who a developer is (device flow) |
| Repository permissions | Contents RW, Pull requests RW, Issues RW, Metadata R; Workflows RW only for the [`workflows` scope](../scopes/) | none |
| Organization / account permissions | none | none |
| Device flow | off | on |
| Installed | on selected repositories | not needed |
| Broker config | `GITHUB_APP_ID`, private key | `LOGIN_APP_CLIENT_ID`, client secret |

## Agent app

* The owner is the organization, not a personal account. **Where can this app be installed:**
  any account, so the other organizations in `GITHUB_ORG` can install it. The broker refuses
  tokens for accounts outside `GITHUB_ORG`. With the webhook on, it also removes their
  installations.
* **Webhook:** active, with the URL of the public webhook route
  (`https://<public host><actionsRoute.webhookPath>`) and a random **Webhook secret**, for example
  from `openssl rand -hex 32`. Put the secret into the broker Secret as `webhook-secret`. Deploy
  the broker with `webhook.enabled: true` first, because GitHub shows failed deliveries until the
  route exists. Without a webhook, uncheck **Active**. Foreign installations then stay, but get no
  tokens.
* **Identifying and authorizing users:** no callback URL, **Request user authorization (OAuth)
  during installation** off, **Enable Device Flow** off. Keep them off, because a user
  token of this app acts as the developer.
* **Repository permissions:** Contents, Pull requests and Issues **Read and write**, Metadata
  **Read-only**. Everything else **No access**, in particular:
  * Workflows. The exception is a deployment that enables the `workflows` [scope](../scopes/), and
    then only after the repository prerequisites listed there. Default tokens never get it.
  * Actions, Checks and Commit statuses beyond **Read-only**. Read access is enough for CI runs,
    logs and check results on private repositories (add them to `agentPermissions` too). Write
    access lets the agent report a required check as green. Agents start workflows with
    [`repository_dispatch`](../scopes/#running-workflows-by-dispatch).
  * Administration, Secrets and Environments, so the app cannot manage repositories or secrets.
* **Organization** and **Account permissions:** all **No access**. **Subscribe to events:** none. GitHub sends the
  `installation` event to every app with an active webhook.
* **Private keys:** generate one key. Put it only into the broker Secret as `private-key.pem`.
  Never put it into a repository secret or onto a laptop. Delete the downloaded file afterwards.
* **Install App** on **Only select repositories**: the repositories that you allow agents to work on.
  Add another organization to `GITHUB_ORG` (chart: `config.org`) and deploy the broker before that
  organization installs the app. Otherwise the broker removes the installation. A removal cannot be
  undone. An organization owner must install the app again and select the repositories again.
* The app is not a bypass actor in any ruleset.
* Note the **App ID** (`config.appId`).

Every repository that has the app installed must also set [review rules](../review-rules/).

The broker requests only the four permissions per token, so granting more to the app widens
nothing for agents. `AGENT_PERMISSIONS` (chart: `config.agentPermissions`) changes that set.
`AGENT_SCOPES` (chart: `config.scopes`) adds Workflows for tokens that ask for it.

Every installation must accept each requested permission. Otherwise GitHub refuses the token. Keep
the app minimal. The private key alone can issue tokens with everything the app has.

## Login app

* The owner is the organization. Install only on this account.
* **Webhook:** active unchecked.
* **Repository**, **Organization** and **Account permissions:** all **No access**.
* **Enable Device Flow** on. **Expire user authorization tokens** on: login tokens live 8 hours.
* Callback URL: device flow needs none. If the form requires one, use the broker URL.
* **Request user authorization (OAuth) during installation** off. The app does not need to be
  installed.
* Note the **Client ID** (`config.loginClientId`). The broker serves it to clients at
  `/login-app`.
* Generate one client secret. It goes only into the broker Secret as `login-client-secret`.

## Broker Secret and values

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
  nats: # token records (ADR 22), needs nats-password in the Secret
    url: nats://nats.nats.svc:4222
webhook:
  enabled: true # needs webhook-secret in the Secret
actionsRoute:
  enabled: true
  webhookPath: /webhook
```

Use an external secret manager instead of creating the Secret by hand.

## Commit identity of the agent

The bot's commit email uses the bot user ID, not the App ID:

```sh
id=$(gh api "/users/<app-slug>%5Bbot%5D" --jq .id)
echo "<app-slug>[bot] <${id}+<app-slug>[bot]@users.noreply.github.com>"
```

GitHub signs commits created through the API with an installation token. GitHub attributes them to
this identity automatically.

## Rotate credentials

* Agent app private key: generate a new key, update the Secret, roll the broker (the chart's
  checksum annotation only covers a chart-managed Secret), then delete the old key.
* Login app client secret: same order. Developer login tokens stay valid. They are checked against
  the app, not the secret.
