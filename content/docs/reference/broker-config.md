---
title: Broker configuration
weight: 3
---

The broker reads its configuration from environment variables. The Helm chart renders them from
its [values](../helm-values/).

| Variable | Chart value | Default | Meaning |
| --- | --- | --- | --- |
| `GITHUB_APP_ID` | `config.appId` | | App ID of the agent app. Required. |
| `GITHUB_APP_PRIVATE_KEY_FILE` | Secret key `private-key.pem` | | Path to the agent app's private key. Required. |
| `GITHUB_ORG` | `config.org` | | Comma-separated organizations. Only their repositories get tokens, and only installations on their accounts. Required. |
| `LOGIN_APP_CLIENT_ID` | `config.loginClientId` | | Client ID of the login app. Required. |
| `LOGIN_APP_CLIENT_SECRET` | Secret key `login-client-secret` | | Client secret of the login app. Required. |
| `ACTIONS_OIDC_AUDIENCE` | `config.actionsOidc.audience` | `token-broker` | Audience workflows must request. |
| `ACTIONS_OIDC_ISSUER` | `config.actionsOidc.issuer` | `https://token.actions.githubusercontent.com` | Issuer of Actions OIDC tokens. |
| `ACTIONS_ALLOWED_REFS` | `config.actionsOidc.allowedRefs` | empty: any | Comma-separated glob patterns for the `ref` claim. |
| `ACTIONS_ALLOWED_WORKFLOWS` | `config.actionsOidc.allowedWorkflows` | empty: any | Comma-separated glob patterns for the `job_workflow_ref` claim. |
| `AGENT_PERMISSIONS` | `config.agentPermissions` | `contents:write,pull_requests:write,issues:write,metadata:read` | Permissions of every agent token, as `name:level,...`. The level is `read` or `write`. |
| `AGENT_SCOPES` | `config.scopes` | empty: none | Comma-separated opt-in scopes clients may request: `workflows`. See [Scopes](../../guides/scopes/). |
| `ACTIONS_SCOPE_WORKFLOWS` | `config.actionsOidc.scopeWorkflows` | empty: none | Comma-separated glob patterns for the `job_workflow_ref` claim of workflows that may request a scope. |
| `GITHUB_WEBHOOK_SECRET` | Secret key `webhook-secret` (with `webhook.enabled`) | empty: no `/webhook` | Webhook secret of the agent app. If empty, the broker serves no `/webhook` route. |
| `NATS_URL` | `config.nats.url` | empty: no records | NATS server. If set, the broker records every issued token in a key-value bucket before it returns the token (ADR 22). If the write fails, the request gets 503. |
| `NATS_USER`, `NATS_PASSWORD` | `config.nats.user`, Secret key `nats-password` | | Static NATS user. It needs put, get and list on the bucket only. |
| `NATS_BUCKET` | `config.nats.bucket` | `agent-tokens` | Bucket name. The bucket must exist: the broker does not start without it and never creates it. |
| `LISTEN_ADDR` | | `:8080` | Listen address. |
| `GITHUB_API_URL` | `config.apiUrl` | `https://api.github.com` | GitHub API base URL. |

In glob patterns, `*` matches any characters, including `/`. `AGENT_PERMISSIONS` replaces the
default set. List all permissions. You must grant each of them to the agent app, or GitHub refuses
the token. An invalid entry stops the broker at start.

`workflows` adds `workflows: write` to the `AGENT_PERMISSIONS` set. You must grant that permission
to the agent app. Any other scope name, including the removed `actions`, stops the broker at start.
The broker also refuses to start if `workflows` is enabled while `AGENT_PERMISSIONS` holds
`actions: write`.

The broker needs outbound access to `api.github.com`, `token.actions.githubusercontent.com` and,
with `NATS_URL`, the NATS server only. With a webhook secret, GitHub also calls the broker. See [Endpoints](../endpoints/#post-webhook).
It logs every issued and denied token as a structured log line with the caller and the
repository.
