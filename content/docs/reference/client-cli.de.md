---
title: Client-Befehle
weight: 1
---

Die Client-Skripte liegen in `bin/` jedes Release-Assets `agent-token-<version>.tar.gz` und des
Claude-Code-Plugins. Sie brauchen `bash`, `curl` und `jq`. Alle lesen die
[Client-Umgebung](../client-env/).

| Skript | Aufgabe |
| --- | --- |
| `agent-token` | Device-Flow-Login, Login-Prüfung, Token je Repository mit Cache |
| `agent-token-git-credential` | git-Credential-Helper für `github.com` |
| `agent-gh` | Wrapper für `gh`, der `GH_TOKEN` für das Ziel-Repository setzt |
| `agent-github-mcp` | Startet den lokalen `github-mcp-server` mit einem Token für das aktuelle Repository |
| `agent-commit` | Committet die gestageten Änderungen über die GitHub-API, sodass GitHub sie signiert |

## `agent-token` {#agent-token}

```text
agent-token org/repo                  prints a 1h agent token for that repository
agent-token --login                   always starts a new device flow (interactive)
agent-token --check                   exits 1 unless a login is cached
agent-token --permissions org/repo    prints the permissions GitHub granted that token (JSON)
agent-token --trailer org/repo        prints the Co-authored-by trailer for agent commits, or nothing
agent-token --version                 prints the version (from v0.7.0)
```

Der Befehl speichert das Login-Token 8 Stunden in `~/.cache/agent-token/login.json` (Modus 600)
zwischen. Er verwendet ein Token je Repository wieder, bis es in 5 Minuten abläuft. Er braucht
`TOKEN_BROKER_URL`. Die Client-ID der Login-App kommt vom Broker (`GET /login-app`).
`LOGIN_APP_CLIENT_ID` überschreibt sie.

`AGENT_TOKEN_SCOPE=workflows` fordert den erhöhten [Scope](../../guides/scopes/) an.
`agent-commit`, `agent-gh`, der git-Credential-Helper und `agent-run` beachten ihn, weil sie
`agent-token` aufrufen. Der Client speichert ein Token mit Scope getrennt vom Default-Token in
`repos/<owner>__<repo>@<scope>.json` zwischen. Der Broker gewährt den Scope nur, wenn der Login
höchstens 10 Minuten alt ist. Führe zuerst `agent-token --login` aus.

Alle Aufrufe außer `--login` setzen `AGENT_TOKEN_NONINTERACTIVE=1` und scheitern mit
`run: agent-token --login`, statt auf einen Device-Code zu warten, den niemand sieht.

## `agent-token-git-credential` {#agent-token-git-credential}

Ein git-Credential-Helper, der Anfragen für `github.com` mit einem Agent-Token für das angefragte
Repository beantwortet und für andere Hosts schweigt. Hat er kein Token, antwortet er `quit=1`,
damit kein späterer Helper an seiner Stelle antwortet. Er braucht `credential.useHttpPath=true`.
Sonst sendet git keinen Pfad. Die System-git-Konfiguration steht unter
[Die Skripte im eigenen Image nutzen](../../guides/image-without-feature/).

## `agent-gh` {#agent-gh}

Führt das echte `gh` mit `GH_TOKEN` als Agent-Token für das Ziel-Repository aus. Das Ziel ist das
Flag `--repo` oder `-R`. Ohne das Flag ist es `GH_REPO`, dann der Remote `origin`. Installiere es in
Containern als `gh` im `PATH` vor dem echten `gh`. Auf dem Rechner installiert das
Installationsskript es als `agent-gh`.

* `agent-gh` verweigert `gh auth login`, `refresh` und `setup-git`.
* Außerhalb eines Checkouts meldet `gh auth status` den agent-token-Login.
* Befehle ohne ein einzelnes Ziel-Repository (`gh api orgs/...`) bekommen kein Agent-Token und
  laufen mit der eigenen Authentifizierung von `gh`, falls vorhanden.

## `agent-github-mcp` {#agent-github-mcp}

Startet `github-mcp-server stdio` mit einem Agent-Token für das `origin`-Repository des aktuellen
Verzeichnisses. Weitere Argumente gehen an den Server. Registriere es bei Claude Code:

```sh
claude mcp add --scope user github -- agent-github-mcp --toolsets repos,issues,pull_requests
```

* Das Token steht für die Lebensdauer des Serverprozesses fest. Nach 1 Stunde schlagen Aufrufe mit
  401 fehl. Verbinde dich mit `/mcp` neu.
* Ein Repository je Server. Für ein anderes Repository starte dort eine Sitzung.
* Installation-Tokens können keine User-Endpunkte aufrufen, daher scheitern Tools wie `get_me`.

Der gehostete GitHub-MCP-Server und der claude.ai-GitHub-Connector nutzen deine eigene Identität,
nicht die des Agenten.

## `agent-commit` {#agent-commit}

```text
agent-commit -m <message> [-m <paragraph>]...
agent-commit -F <file>
```

Der Befehl committet die gestageten Änderungen über GraphQL `createCommitOnBranch`. Dabei
signiert GitHub den Commit. Der Befehl pusht ihn und setzt den lokalen Branch darauf. Details und
Grenzen stehen unter [Agent-Commits signieren](../../guides/signed-commits/).
`AGENT_COMMIT_MODE=local` führt stattdessen ein normales `git commit` mit den Argumenten aus. Wenn
die Dateiinhalte der Änderungen `AGENT_COMMIT_MAX_BYTES` (Bytes, Standard `3000000`) übersteigen,
sendet der Befehl mehrere Commits mit `(part i/n)` in der Betreffzeile.
