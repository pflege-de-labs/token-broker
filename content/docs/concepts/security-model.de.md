---
title: Sicherheitsmodell
weight: 2
---

## Was der Agent nie sieht {#what-the-agent-never-sees}

* Den privaten Schlüssel der Agent-App und das Client-Secret der Login-App. Sie existieren nur im
  Broker.
* Die eigenen Zugangsdaten des Entwicklers. Commits und API-Aufrufe des Agenten nutzen
  Agent-Tokens, sie können also nicht als der Entwickler handeln.

Ein Agent-Token ist auf ein Repository beschränkt, lebt eine Stunde und trägt nur die
konfigurierten Berechtigungen. Abgesehen von Metadata sind das standardmäßig Contents, Pull
requests und Issues. Es hat keine Berechtigungen für Workflows, Administration oder Secrets. Es hat
höchstens Lesezugriff auf Actions, Checks und Statuses. Es kann also weder die CI ändern noch das
Repository verwalten noch einen erforderlichen Check als grün melden.

## Agenten führen nur geprüfte Workflows aus {#agents-run-only-reviewed-workflows}

Agenten starten Workflows mit
[`repository_dispatch`](../../guides/scopes/#running-workflows-by-dispatch). Das führt die
Workflow-Datei aus dem Default-Branch aus, also nur geprüften Code. Den Scope `actions` gibt es
nicht. Die Berechtigung `actions: write` kann jeden Workflow auf jedem Ref starten, auch auf
Agent-Branches. Sie kann außerdem Runs abbrechen und löschen sowie Workflows deaktivieren.

Standardmäßig ändern nur Menschen die CI. Ein Deployment kann den optionalen
[Scope](../../guides/scopes/#the-workflows-scope) `workflows` aktivieren. Ein Entwickler erhält
ihn nur innerhalb von 10 Minuten nach einem frischen Device-Flow-Login. So kann ein Agent sich mit
einem zwischengespeicherten Login nicht selbst höherstufen. Der Login nennt aber weder Scope noch
Repository. Nach jedem neuen Login kann der Agent den Scope anfordern. Ein Workflow erhält den
Scope nur, wenn `ACTIONS_SCOPE_WORKFLOWS` sein `job_workflow_ref` enthält.

Einen Workflow zu ändern heißt auch, ihn auszuführen. Ein gepushter Workflow läuft über seinen
`push`- oder `pull_request`-Trigger, und sein `permissions:`-Schlüssel kann das `GITHUB_TOKEN` auf
Schreibrechte anheben. Code aus Agent-Branches läuft ohne Privilegien, bis ein Mensch ihn mergt.
Das schützt ein Repository. Der Broker erzwingt die
[Voraussetzungen](../../guides/scopes/#before-enabling-workflows-on-a-repository) nicht.

## Installationen außerhalb deiner Organisationen {#installations-outside-your-organizations}

Die Agent-App ist öffentlich, also kann jedes GitHub-Konto sie installieren. GitHub bietet keine
Möglichkeit, eine Installation abzulehnen. Der Broker begrenzt den Schaden auf zwei Wegen:

* Er prüft das Konto der Installation gegen `GITHUB_ORG`, bevor er ein Token ausstellt. Für jedes
  andere Konto verweigert er das Token. Die Prüfung gilt auch für ein Repository, das GitHub an
  einen neuen Besitzer verschoben hat.
* Mit einem Webhook-Secret löscht er Installationen auf Konten außerhalb von `GITHUB_ORG`. Er
  reagiert auf jedes Ereignis `installation` und `installation_repositories` außer `deleted`.
  Verpasst er ein Ereignis, bekommt die Installation beim nächsten Ereignis eine weitere Chance zur
  Entfernung. Ein Löschen lässt sich nicht rückgängig machen. Trage eine Organisation in
  `GITHUB_ORG` ein, bevor sie die App installiert.

Siehe [ADR 24](https://github.com/pflege-de-labs/token-broker/blob/main/docs/adr/0024-refuse-and-remove-foreign-installations.md).

## Menschen bleiben beteiligt {#humans-stay-in-the-loop}

Die Agent-App kann Pull Requests freigeben, und mit Schreibrechten auf Inhalte zählen ihre
Freigaben für erforderliche Reviews. Jedes Repository, auf dem die App installiert ist, muss
deshalb ein Code-Owner-Review verlangen und eine `CODEOWNERS`-Datei haben, die menschliche Teams
nennt. Bots können keine Code Owner sein. Siehe
[Review-Regeln setzen](../../guides/review-rules/).

## Das Plugin ist eine Leitplanke, keine Sandbox {#the-plugin-is-a-guardrail-not-a-sandbox}

Das Claude-Code-Plugin weist Claude an, Agent-Tokens zu nutzen. Es blockiert `git commit`,
`git push` und `gh`, indem es Befehlstext vergleicht. Fehlt der Agent-Login oder ist er veraltet,
blockiert das Plugin Commits, Pushes und neue Pull Requests. Claude bittet dann um einen Login,
statt den SSH-Schlüssel des Entwicklers zu nutzen. Hindert der abgelaufene Login das Plugin daran,
die Topics eines Repositorys zu lesen, blockiert es diese ebenfalls (fail closed). Ein Befehl wie
`g=git; $g push` oder ein Skript, das pusht, kommt durch und nutzt die Zugangsdaten des Entwicklers.
Das Plugin prüft GitHub-MCP-Tools nicht. Die Sperre folgt außerdem der Sitzung, nicht dem
Verzeichnis: Nach einem `cd` in ein anderes Repository gilt sie weiter.

Repository-Admins können Topics von Hand ändern. Ein falsches Topic kostet einen fehlgeschlagenen
Aufruf und sonst nichts, weil der Broker Tokens dort ablehnt, wo die App nicht installiert ist.

## Rechner versus Container {#host-versus-container}

| | Rechner mit Plugin | Container oder Dev Container |
| --- | --- | --- |
| Zugangsdaten des Entwicklers (`~/.ssh`, `gh`-Login) | für den Agenten erreichbar | nicht eingebunden |
| Durchsetzung | Guard auf Befehlstext | der Inhalt des Containers |
| Netzwerk | unbeschränkt | Dev Container: Egress-Firewall mit Positivliste |

Auf dem Rechner verweigere dem Agenten den Lesezugriff auf `~/.ssh`, `~/.config/gh` und
`~/.cache/agent-token`. Willst du den Agenten isolieren, betreibe ihn mit
[`agent-run`](../../getting-started/container/) oder im
[Dev Container](../../getting-started/devcontainer/). Der Agent kann die Firewall des Dev Containers
nicht aufheben. Aber dein weitergeleiteter SSH-Agent kann noch signieren. Für volle Isolation nutze
`agent-run`. Die Rückfragen von Claude zu überspringen, ist nur bei aktiver Firewall vertretbar.

## Erreichbarkeit des Brokers {#exposure-of-the-broker}

Die Client-ID des Device Flows ist öffentlich. Ein erreichbarer Broker lädt daher zu Phishing ein.
Halte `/token` intern. Nur `/token/actions` ist für die öffentliche Erreichbarkeit gebaut. Es
akzeptiert Actions-OIDC-Tokens und sonst nichts. Die optionale Route `POST /webhook` ist die einzige
weitere Route, die GitHub aufruft. Sie existiert nur mit einem Webhook-Secret und weist jede Anfrage
ohne gültige Signatur ab. Der Broker braucht ausgehenden Zugriff nur auf `api.github.com` und
`token.actions.githubusercontent.com`. Betreibe den Broker hinter TLS.

Grenzen: Lokales git erzeugt unsignierte Commits. Nutze auf Branches, die Signaturen verlangen,
[`agent-commit`](../../guides/signed-commits/) oder Squash-Merge.
