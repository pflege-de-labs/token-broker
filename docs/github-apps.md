# GitHub Apps

The broker needs two org-owned GitHub Apps in `pflege-de`. Settings live under
*Organization settings → Developer settings → GitHub Apps*.

| | Agent app (`pflege-de-agent`) | Login app (`pflege-de-agent-login`) |
|---|---|---|
| Purpose | Identity agents commit, push and open PRs as | Proves who a developer is (device flow) |
| Repository permissions | Contents RW, Pull requests RW, Issues RW, Metadata R. No Workflows | none |
| Organization / account permissions | none | none |
| Device flow | off | on |
| Installed | on selected repos | not needed |
| Broker config | `GITHUB_APP_ID`, private key | `LOGIN_APP_CLIENT_ID`, client secret |

## Agent app

- [ ] Owner is the `pflege-de` org, not a personal account.
- [ ] *Where can this app be installed:* **Any account**, so the other orgs of ADR 6 can install
  it. The broker refuses tokens for accounts outside `GITHUB_ORG`. If the webhook is on, the
  broker also removes their installations (ADR 24).
- [ ] *Webhook:* **Active** with the URL of the public webhook route
  (`https://<public host><actionsRoute.webhookPath>`) and a random *Webhook secret*, for example
  from `openssl rand -hex 32`. The secret goes into the broker Secret as `webhook-secret`. Deploy
  the broker with `webhook.enabled: true` first: GitHub shows failed deliveries until the route
  exists. Without a webhook, leave it unchecked. Foreign installations then stay, but get no
  tokens.
- [ ] *Identifying and authorizing users:* no callback URL, *Request user authorization (OAuth)
  during installation* off, **Enable Device Flow off**. If enabled, user tokens of this app act as
  the developer with write access.
- [ ] *Repository permissions:* Contents **Read and write**, Pull requests **Read and write**, Issues **Read and write**, Metadata **Read-only**. Everything else **No access**, in particular:
  - Workflows: **No access**. Agents never edit workflows (ADR 23, [workflows](workflows.md)).
  - Actions, Checks, Commit statuses: at most **Read-only**, for CI runs, logs and check results
    on private repos (add them to `agentPermissions` too). Write access lets the agent report a
    required check as green. Agents start workflows with `repository_dispatch` (ADR 19).
  - Administration, Secrets, Environments: no repo or secret management.
- [ ] *Organization* and *Account permissions:* all **No access**.
- [ ] *Subscribe to events:* none. GitHub sends the `installation` event to every app with an
  active webhook. The broker acts only on new installations (ADR 24).
- [ ] *Private keys:* one key generated. It goes only into the broker Secret as `private-key.pem`, never into a repo secret or onto a laptop. Delete the downloaded file afterwards.
- [ ] *Install App* → `pflege-de` → **Only select repositories**: the repos that you allow agents to
  work on (none yet is fine).
  - Before another org installs the app, add it to `GITHUB_ORG` (chart: `config.org`) and deploy
    the broker. Otherwise the broker removes the new installation, and an org owner must install
    it again and select the repos again.
  - Every repo with the app installed must require a code owner review on its default branch and
    have a `CODEOWNERS` file that names human teams. The app has contents write, so otherwise its
    approvals count toward required reviews. Bots cannot be code owners.
- [ ] The app is not a bypass actor in any ruleset (repo or org). That includes
  `protect-default-branch` from github-ops.
- [ ] Note the **App ID** (`config.appId`).

The broker requests only the four permissions above per token, so granting more to the app
widens nothing for agents. `AGENT_PERMISSIONS` (chart: `config.agentPermissions`) changes that set
(ADR 13), but only within a hard-coded allowlist: Actions, Checks and Statuses stay read-only, and
Workflows is not on it (ADR 21, ADR 23). Every installation must accept each requested permission, or GitHub refuses the
token. Keep the app minimal, because the private key alone can mint tokens with everything the app
has.

## Login app

- [ ] Owner is the `pflege-de` org, *Only on this account*.
- [ ] *Webhook:* **Active unchecked**.
- [ ] *Repository, Organization* and *Account permissions:* all **No access**.
- [ ] **Enable Device Flow on**.
- [ ] *Expire user authorization tokens* **on**: tokens live 8h.
- [ ] *Callback URL:* none needed for device flow (if the form insists, use the broker URL).
- [ ] *Request user authorization (OAuth) during installation* off. The app does not need to be
  installed.
- [ ] Note the **Client ID** (`config.loginClientId`). The broker serves it to clients at
  `/login-app`.
- [ ] *Client secrets:* one secret generated. It goes only into the broker Secret as `login-client-secret`.

## Broker Secret

Prefer External Secrets. For a manual setup:

```bash
kubectl create secret generic token-broker-credentials \
  --from-file=private-key.pem=pflege-de-agent.private-key.pem \
  --from-literal=login-client-secret="$LOGIN_CLIENT_SECRET" \
  --from-literal=webhook-secret="$WEBHOOK_SECRET" \
  --from-literal=nats-password="$NATS_PASSWORD"
```

Chart values:

```yaml
existingSecret: token-broker-credentials
config:
  appId: "<agent app ID>"
  org: pflege-de
  loginClientId: "<login app client ID>"
  nats: # token records (ADR 22), needs nats-password in the Secret
    url: nats://nats.nats.svc:4222
webhook:
  enabled: true # needs webhook-secret in the Secret
actionsRoute:
  enabled: true
  webhookPath: /webhook
```

## Commit identity of the agent

The bot's commit email uses the bot user ID, not the App ID:

```bash
id=$(gh api "/users/pflege-de-agent%5Bbot%5D" --jq .id)
echo "pflege-de-agent[bot] <${id}+pflege-de-agent[bot]@users.noreply.github.com>"
```

Commits created through the API with an installation token are signed by GitHub and
attributed to this identity automatically.

## Rotation

- Agent app private key: generate a new key, update the Secret and roll the broker, then delete
  the old key. The checksum annotation of the chart covers only a chart-managed Secret.
- Login app client secret: same order. Developer login tokens stay valid. They are checked
  against the app, not the secret.
