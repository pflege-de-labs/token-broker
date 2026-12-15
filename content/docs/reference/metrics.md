---
title: Metrics
weight: 6
---

The broker exports Prometheus metrics at `GET /metrics`. The broker names instruments the
OpenTelemetry way. The Prometheus exporter writes each name with underscores and adds unit and
type suffixes. In the chart, `metrics.serviceMonitor.enabled` renders a `ServiceMonitor`.

| OpenTelemetry | Prometheus | Type | Unit |
| --- | --- | --- | --- |
| `broker.token.requests` | `broker_token_requests_total` | counter | |
| `broker.token.duration` | `broker_token_duration_seconds` | histogram (`_bucket`, `_sum`, `_count`) | seconds |
| `broker.webhook.requests` | `broker_webhook_requests_total` | counter | |

The first two metrics carry three attributes:

| Attribute | Values |
| --- | --- |
| `outcome` | `issued`, `unauthenticated`, `bad_request`, `denied`, `error` |
| `via` | `actions` (Actions OIDC token), `device` (login token), `unknown` (rejected before the caller is known) |
| `scope` | `default`, `workflows`, `unknown` (the request failed before the scope was validated) |

`broker.token.requests` counts token requests by outcome. `broker.token.duration` records how long
they took. Requests to `/token/actions` without a JWT-shaped bearer token count as
`unauthenticated` via `actions` and record no duration.

`broker.webhook.requests` counts webhook deliveries. It exists only with `GITHUB_WEBHOOK_SECRET`
and has one attribute, `outcome`:

| `outcome` | Meaning |
| --- | --- |
| `removed` | The broker deleted an installation outside `GITHUB_ORG` |
| `ignored` | Other event, `deleted` action, or an allowed account |
| `bad_request` | Body too large, unreadable or not an installation event |
| `unauthenticated` | Missing or invalid signature |
| `error` | Deleting the installation failed |

The exporter also adds `otel_scope_*` labels and a `target_info` series. The broker serves the Go
runtime and process metrics of the default Prometheus registry alongside.
