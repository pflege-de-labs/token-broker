---
title: Endpoints
weight: 4
---

| Method and path | Purpose | Audience |
| --- | --- | --- |
| `POST /token` | Agent token for a developer login token or an Actions OIDC token | internal |
| `POST /token/actions` | Agent token for an Actions OIDC token only | can be public |
| `POST /webhook` | Installation events of the agent app. Exists only with `GITHUB_WEBHOOK_SECRET` | public, signed by GitHub |
| `GET /login-app` | Client ID of the login app | internal |
| `GET /healthz` | Liveness | probes |
| `GET /readyz` | Readiness | probes |
| `GET /metrics` | Prometheus metrics | scrapers |

## `POST /token`

Request:

```http
POST /token
Authorization: Bearer <login token or Actions OIDC token>
Content-Type: application/json

{"repo": "my-org/my-repo", "scope": "default"}
```

`scope` is optional: `default` or `workflows`. See [Scopes](../../guides/scopes/).

The bearer token decides the path. A token with two dots is a GitHub Actions OIDC token. Any other
token is a user token of the login app. The broker limits the body to 4096 bytes.

Response (200):

```json
{"token": "ghs_...", "expires_at": "2026-01-01T12:00:00Z", "permissions": {"contents": "write"}}
```

The token covers the one repository and lives one hour. Errors are plain-text bodies:

| Status | Cause |
| --- | --- |
| 400 | Invalid JSON, `repo` is not `owner/name`, or `scope` is unknown or not enabled |
| 401 | Missing bearer token, invalid or unreadable Actions OIDC token, invalid login token |
| 403 | Repository outside `GITHUB_ORG`. App installation on an account outside `GITHUB_ORG`. App not installed on the repository. Actions token for a different repository or subject. Ref or workflow not allowed. The developer has no push access. With `NATS_URL`: the Actions token has no `actor_id`. An elevated `scope` without a login from the last 10 minutes (the message says to run `agent-token --login`) or for a workflow outside `ACTIONS_SCOPE_WORKFLOWS` |
| 500 | Signing the app JWT failed |
| 502 | GitHub failed: login token check, installation lookup, permission lookup or token minting |
| 503 | With `NATS_URL`: the token record could not be written. The broker does not return the token |

For a login token the broker issues a token only if the developer has `write` or `admin` access
to the repository. For an Actions token, the `repository` claim and the `sub` claim must both name
the requested repository. Any configured ref and workflow allowlists must also match.

An elevated scope needs more. For a login token, the login must be at most 10 minutes old. The
broker derives that from the `expires_at` of the token minus 8 hours. It refuses a token without
expiry. For an Actions token, `job_workflow_ref` must match `ACTIONS_SCOPE_WORKFLOWS`. If that
variable is empty, no workflow matches.

## `POST /token/actions`

The request and response are the same as for `/token`. A bearer token that is not shaped like a
JWT gets 401 `only GitHub Actions OIDC tokens are accepted here`. On a public route, forward only
this path.

## `POST /webhook`

GitHub sends the webhook of the agent app here. The route exists only if `GITHUB_WEBHOOK_SECRET`
is set. Forward it on the public route next to `/token/actions`.

The broker reads at most 1 MB and checks the `X-Hub-Signature-256` header. It acts only on the
event `installation` with action `created`. If the account of the installation is not in
`GITHUB_ORG`, the broker deletes the installation. A delete cannot be undone.

| Status | Cause |
| --- | --- |
| 204 | Removed, or nothing to do: other event, other action, or an allowed account |
| 400 | The event has no installation |
| 401 | Missing or invalid signature |
| 413 | Body larger than 1 MB or unreadable |
| 500 | Signing the app JWT failed |
| 502 | Deleting the installation failed. GitHub does not redeliver by itself. Redeliver it from the app's **Advanced** settings. A 404 from GitHub counts as success |

## `GET /login-app`

```json
{"client_id": "<login app client ID>"}
```

## `GET /healthz`

200 while the process runs.

## `GET /readyz`

Returns 200 when GitHub accepts the app key. The broker calls `GET /app` with an app JWT and a
3 second timeout. Otherwise it returns 503 `not ready`.

## `GET /metrics`

The response uses the Prometheus exposition format. See [Metrics](../metrics/).
