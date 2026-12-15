---
title: Helm values
weight: 5
---

Values of the `token-broker` chart, published to `oci://ghcr.io/pflege-de-labs/charts/token-broker`.
The authoritative list with comments is
[`values.yaml`](https://github.com/pflege-de-labs/token-broker/blob/main/charts/token-broker/values.yaml).

## Broker

| Value | Default | Meaning |
| --- | --- | --- |
| `replicaCount` | `2` | Stateless. A second replica covers pod restarts. |
| `image.repository` | `ghcr.io/pflege-de-labs/token-broker` | Image. |
| `image.tag` | chart `appVersion` | Image tag. |
| `image.pullPolicy` | `IfNotPresent` | |
| `imagePullSecrets`, `nameOverride`, `fullnameOverride` | empty | |
| `serviceAccount.create`, `.automount`, `.annotations`, `.name` | `true`, `false`, `{}`, generated | The broker never talks to the Kubernetes API. |
| `podAnnotations`, `podLabels` | `{}` | |
| `podSecurityContext` | non-root `65532`, `fsGroup: 65532`, `RuntimeDefault` seccomp | |
| `securityContext` | no privilege escalation, read-only root filesystem, drop all capabilities | |
| `service.type`, `service.port` | `ClusterIP`, `8080` | Serves `/token`, the probes and `/metrics`. |
| `resources` | `{}` | |
| `livenessProbe` | `GET /healthz` | |
| `readinessProbe` | `GET /readyz`, `timeoutSeconds: 5`, `periodSeconds: 15` | `/readyz` calls GitHub, which can take longer than 1 second. |
| `extraEnv` | `{}` | Additional environment variables. |
| `extraObjects` | `[]` | Extra manifests rendered with the release (run through `tpl`), for example an `ExternalSecret` providing `existingSecret`. |
| `nodeSelector`, `tolerations`, `affinity` | empty | |

## Configuration

| Value | Environment variable | Default |
| --- | --- | --- |
| `config.appId` | `GITHUB_APP_ID` | required |
| `config.org` | `GITHUB_ORG` | required |
| `config.loginClientId` | `LOGIN_APP_CLIENT_ID` | required |
| `config.apiUrl` | `GITHUB_API_URL` | empty: `https://api.github.com` |
| `config.agentPermissions` | `AGENT_PERMISSIONS` | `{}`: the default set |
| `config.scopes` | `AGENT_SCOPES` | `[]`: none |
| `config.actionsOidc.audience` | `ACTIONS_OIDC_AUDIENCE` | `token-broker` |
| `config.actionsOidc.issuer` | `ACTIONS_OIDC_ISSUER` | empty: GitHub's issuer |
| `config.actionsOidc.allowedRefs` | `ACTIONS_ALLOWED_REFS` | `[]` |
| `config.actionsOidc.allowedWorkflows` | `ACTIONS_ALLOWED_WORKFLOWS` | `[]` |
| `config.actionsOidc.scopeWorkflows` | `ACTIONS_SCOPE_WORKFLOWS` | `[]`: none |
| `config.nats.url` | `NATS_URL` | empty: tokens are not recorded |
| `config.nats.user` | `NATS_USER` | `token-broker` |
| `config.nats.bucket` | `NATS_BUCKET` | empty: `agent-tokens` |

`config.agentPermissions` is a map, for example
`{contents: write, pull_requests: write, issues: write, metadata: read, actions: read}`. List the
full set. You must grant all of them to the agent app. To read CI results on private repositories,
add `checks: read` and `statuses: read`.

`config.scopes` takes only `workflows`, which adds `workflows: write` to that set. You must grant
that permission to the app. The broker does not start if `workflows` is enabled while
`config.agentPermissions` holds `actions: write`. `config.actionsOidc.scopeWorkflows` lists the
`job_workflow_ref` patterns of workflows that can request a scope. Empty means none. See
[Scopes](../../guides/scopes/).

## Webhook

| Value | Default | Meaning |
| --- | --- | --- |
| `webhook.enabled` | `false` | Sets `GITHUB_WEBHOOK_SECRET` from the Secret key `webhook-secret`. The broker then serves `POST /webhook` and removes installations outside `config.org`. Needs `secret.webhookSecret` or the key in `existingSecret`. |

## Secret

| Value | Default | Meaning |
| --- | --- | --- |
| `existingSecret` | empty | Name of a Secret with the keys `private-key.pem` and `login-client-secret`, `webhook-secret` with `webhook.enabled`, and `nats-password` with `config.nats.url`. When set, the chart renders no Secret and ignores `secret`. |
| `secret.privateKey`, `secret.loginClientSecret`, `secret.webhookSecret`, `secret.natsPassword` | empty | `webhookSecret` is required with `webhook.enabled`, `natsPassword` with `config.nats.url`. Rendered into a chart-managed Secret when `existingSecret` is empty. |

## Exposure

| Value | Default | Meaning |
| --- | --- | --- |
| `ingress.enabled` | `false` | Developer and runner access to `/token`. Keep it internal where possible. Also `className`, `annotations`, `hosts`, `tls`. |
| `httpRoute.enabled` | `false` | The same via a Gateway API `HTTPRoute`. Also `annotations`, `parentRefs`, `hostnames`, `rules`. |
| `actionsRoute.enabled` | `false` | Public route for GitHub-hosted runners: forwards only `POST <path>` to `/token/actions`. With `webhook.enabled` it also forwards `POST <webhookPath>` to `/webhook`. Needs `parentRefs` (an internet-facing Gateway). |
| `actionsRoute.path` | `/token/actions` | Public path, rewritten to `/token/actions`. If the host is shared, set a prefix. |
| `actionsRoute.webhookPath` | `/webhook` | Public webhook path, rewritten to `/webhook`. The webhook URL of the agent app points here. |
| `actionsRoute.hostnames`, `.annotations`, `.labels` | empty | |

## Metrics

| Value | Default | Meaning |
| --- | --- | --- |
| `metrics.serviceMonitor.enabled` | `false` | Renders a `ServiceMonitor` that scrapes `/metrics`. Needs the Prometheus Operator CRDs. |
| `metrics.serviceMonitor.interval`, `.scrapeTimeout` | empty | |
| `metrics.serviceMonitor.extraLabels`, `.annotations` | `{}` | |
| `metrics.serviceMonitor.relabelings`, `.metricRelabelings` | `[]` | |
