---
title: Endpunkte
weight: 4
---

| Methode und Pfad | Zweck | Zielgruppe |
| --- | --- | --- |
| `POST /token` | Agent-Token für ein Login-Token eines Entwicklers oder ein Actions-OIDC-Token | intern |
| `POST /token/actions` | Agent-Token nur für ein Actions-OIDC-Token | darf öffentlich sein |
| `POST /webhook` | Installationsereignisse der Agent-App. Existiert nur mit `GITHUB_WEBHOOK_SECRET` | öffentlich, von GitHub signiert |
| `GET /login-app` | Client-ID der Login-App | intern |
| `GET /healthz` | Liveness | Probes |
| `GET /readyz` | Readiness | Probes |
| `GET /metrics` | Prometheus-Metriken | Scraper |

## `POST /token` {#post-token}

Anfrage:

```http
POST /token
Authorization: Bearer <login token or Actions OIDC token>
Content-Type: application/json

{"repo": "my-org/my-repo", "scope": "default"}
```

`scope` ist optional: `default` oder `workflows`. Siehe [Scopes](../../guides/scopes/).

Das Bearer-Token bestimmt den Weg. Ein Token mit zwei Punkten ist ein GitHub-Actions-OIDC-Token.
Jedes andere Token ist ein User-Token der Login-App. Der Broker begrenzt den Body auf 4096 Bytes.

Antwort (200):

```json
{"token": "ghs_...", "expires_at": "2026-01-01T12:00:00Z", "permissions": {"contents": "write"}}
```

Das Token gilt für das eine Repository und lebt eine Stunde. Fehler sind Klartext-Bodies:

| Status | Ursache |
| --- | --- |
| 400 | Ungültiges JSON, `repo` ist nicht `owner/name`, oder `scope` ist unbekannt oder nicht aktiviert |
| 401 | Fehlendes Bearer-Token, ungültiges oder unlesbares Actions-OIDC-Token, ungültiges Login-Token |
| 403 | Repository außerhalb von `GITHUB_ORG`. App-Installation auf einem Konto außerhalb von `GITHUB_ORG`. App nicht auf dem Repository installiert. Actions-Token für ein anderes Repository oder ein anderes Subject. Ref oder Workflow nicht erlaubt. Der Entwickler hat keinen Push-Zugriff. Mit `NATS_URL`: Das Actions-Token hat keine `actor_id`. Ein erhöhter `scope` ohne Login der letzten 10 Minuten (die Meldung verweist auf `agent-token --login`) oder für einen Workflow außerhalb von `ACTIONS_SCOPE_WORKFLOWS` |
| 500 | Signieren des App-JWT fehlgeschlagen |
| 502 | GitHub-Aufruf fehlgeschlagen: Prüfung des Login-Tokens, Installation-Lookup, Berechtigungsabfrage oder Ausstellen des Tokens |
| 503 | Mit `NATS_URL`: Der Eintrag zum Token ließ sich nicht schreiben. Der Broker gibt das Token nicht zurück |

Bei einem Login-Token stellt der Broker nur dann ein Token aus, wenn der Entwickler `write`- oder
`admin`-Zugriff auf das Repository hat. Bei einem Actions-Token müssen der Claim `repository` und
der Claim `sub` beide das angeforderte Repository nennen. Konfigurierte Positivlisten für Refs und
Workflows müssen ebenfalls passen.

Ein erhöhter Scope verlangt mehr. Bei einem Login-Token darf der Login höchstens 10 Minuten alt
sein. Der Broker leitet das aus `expires_at` des Tokens minus 8 Stunden ab. Er lehnt ein Token ohne
Ablauf ab. Bei einem Actions-Token muss `job_workflow_ref` zu `ACTIONS_SCOPE_WORKFLOWS` passen. Ist
die Variable leer, passt kein Workflow.

## `POST /token/actions` {#post-tokenactions}

Anfrage und Antwort sind dieselben wie bei `/token`. Ein Bearer-Token, das nicht wie ein JWT
aufgebaut ist, bekommt 401 `only GitHub Actions OIDC tokens are accepted here`. Leite auf einer
öffentlichen Route nur diesen Pfad weiter.

## `POST /webhook` {#post-webhook}

GitHub sendet den Webhook der Agent-App hierher. Die Route existiert nur, wenn
`GITHUB_WEBHOOK_SECRET` gesetzt ist. Leite sie auf der öffentlichen Route neben `/token/actions`
weiter.

Der Broker liest höchstens 1 MB und prüft den Header `X-Hub-Signature-256`. Er wertet nur
das Ereignis `installation` mit der Aktion `created` aus. Gehört das Konto der Installation nicht
zu `GITHUB_ORG`, löscht der Broker die Installation. Ein Löschen lässt sich nicht rückgängig machen.

| Status | Ursache |
| --- | --- |
| 204 | Entfernt, oder nichts zu tun: anderes Ereignis, andere Aktion oder erlaubtes Konto |
| 400 | Das Ereignis enthält keine Installation |
| 401 | Signatur fehlt oder ist ungültig |
| 413 | Body größer als 1 MB oder nicht lesbar |
| 500 | Signieren des App-JWT fehlgeschlagen |
| 502 | Löschen der Installation fehlgeschlagen. GitHub wiederholt die Zustellung nicht von selbst. Stelle sie in den **Advanced**-Einstellungen der App erneut zu. Ein 404 von GitHub gilt als Erfolg |

## `GET /login-app` {#get-login-app}

```json
{"client_id": "<login app client ID>"}
```

## `GET /healthz` {#get-healthz}

200, solange der Prozess läuft.

## `GET /readyz` {#get-readyz}

Liefert 200, wenn GitHub den App-Schlüssel akzeptiert. Der Broker ruft dafür `GET /app` mit einem
App-JWT auf, Timeout 3 Sekunden. Sonst liefert er 503 `not ready`.

## `GET /metrics` {#get-metrics}

Die Antwort nutzt das Prometheus-Exposition-Format. Siehe [Metriken](../metrics/).
