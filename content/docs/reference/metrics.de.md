---
title: Metriken
weight: 6
---

Der Broker exportiert Prometheus-Metriken unter `GET /metrics`. Der Broker benennt
Instrumente nach OpenTelemetry-Art. Der Prometheus-Exporter schreibt jeden Namen mit Unterstrichen
und ergänzt Einheiten- und Typ-Suffixe. Im Chart rendert `metrics.serviceMonitor.enabled` einen
`ServiceMonitor`.

| OpenTelemetry | Prometheus | Typ | Einheit |
| --- | --- | --- | --- |
| `broker.token.requests` | `broker_token_requests_total` | Counter | |
| `broker.token.duration` | `broker_token_duration_seconds` | Histogramm (`_bucket`, `_sum`, `_count`) | Sekunden |
| `broker.webhook.requests` | `broker_webhook_requests_total` | Counter | |

Die ersten beiden Metriken tragen drei Attribute:

| Attribut | Werte |
| --- | --- |
| `outcome` | `issued`, `unauthenticated`, `bad_request`, `denied`, `error` |
| `via` | `actions` (Actions-OIDC-Token), `device` (Login-Token), `unknown` (abgewiesen, bevor der Aufrufer bekannt ist) |
| `scope` | `default`, `workflows`, `unknown` (die Anfrage scheiterte, bevor der Scope geprüft war) |

`broker.token.requests` zählt Token-Anfragen nach Ergebnis. `broker.token.duration` erfasst, wie
lange sie dauerten. Anfragen an `/token/actions` ohne ein Bearer-Token in JWT-Form zählen als
`unauthenticated` mit `via` `actions` und erfassen keine Dauer.

`broker.webhook.requests` zählt Webhook-Zustellungen. Die Metrik existiert nur mit
`GITHUB_WEBHOOK_SECRET` und hat ein Attribut, `outcome`:

| `outcome` | Bedeutung |
| --- | --- |
| `removed` | Der Broker hat eine Installation außerhalb von `GITHUB_ORG` gelöscht |
| `ignored` | Anderes Ereignis, Aktion `deleted` oder erlaubtes Konto |
| `bad_request` | Body zu groß, nicht lesbar oder kein Installationsereignis |
| `unauthenticated` | Signatur fehlt oder ist ungültig |
| `error` | Löschen der Installation fehlgeschlagen |

Der Exporter ergänzt außerdem `otel_scope_*`-Labels und eine Serie `target_info`. Der Broker
liefert zusätzlich die Go-Runtime- und Prozessmetriken der Standard-Prometheus-Registry aus.
