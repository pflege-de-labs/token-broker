---
title: Claude-Code-Plugin
weight: 1
---

Installiere das Plugin `agent-token`, damit Claude Code auf deinem Rechner als Agent-App committet
und GitHub aufruft statt als du.

## Bevor du beginnst {#before-you-start}

* `jq`, `gh` (angemeldet), `curl` und `git` auf dem Rechner.
* Die Agent-App ist auf deinem Repository installiert, und das Repository trägt das Topic
  `agent-token-broker`.
* Die URL des Brokers. Das Plugin sucht sie in dieser Reihenfolge: die Umgebungsvariable
  `TOKEN_BROKER_URL`, die Plugin-Option `broker_url`, die Actions-Variable
  `AGENT_TOKEN_BROKER_URL` der Organisation des Repositorys, gelesen mit deinem `gh`.
  Das Plugin ignoriert Repository-Variablen, damit Repository-Admins deine Anmeldung nicht an einen
  anderen Server umleiten können. Das Plugin akzeptiert nur `https://`-URLs.

## Installieren {#install}

```sh
claude plugin marketplace add pflege-de-labs/token-broker
claude plugin install agent-token@pflege-de-token-broker
```

Um die Broker-URL bei der Installation zu setzen, ergänze `--config broker_url=https://<broker>`.
Du kannst sie auch später in Claude Code mit `/config` setzen.

Das Plugin bringt die Client-Skripte mit. Sein Verzeichnis `bin/` liegt im PATH des Bash-Tools von
Claude. Dein eigener `PATH` hat Vorrang, eine Installation per Homebrew oder Skript gewinnt also.
Das Plugin folgt `main`, während Homebrew, das Installationsskript und die Container ein
festgelegtes Release installieren. Auto-Update für Marketplaces ist standardmäßig aus. Zum
Aktualisieren führe `claude plugin update agent-token@pflege-de-token-broker` aus.

## Anmelden {#log-in}

Melde dich alle 8 Stunden einmal an, im Claude-Code-Prompt:

```text
! agent-token --login
```

Beim ersten Login erscheint ein Code für <https://github.com/login/device>. Das Login-Token liegt
in `~/.cache/agent-token/login.json`.

Ein [Dev Container](../devcontainer/) hat ein eigenes Login, getrennt von dem des Hosts. Wenn
Claude auf dem Host läuft und GitHub im Container aufruft, melde dich dort aus demselben Prompt an.
`docker exec` funktioniert genauso:

```text
! podman exec -u vscode <container> bash -lc 'agent-token --login'
```

## Was in einer Sitzung passiert {#what-happens-in-a-session}

Ein `SessionStart`-Hook prüft, ob das Repository das Topic `agent-token-broker` trägt. Wenn ja,
weist der Hook Claude an, mit Agent-Tokens zu committen und GitHub aufzurufen, und ergänzt das
Ergebnis von `agent-token --check`. In allen anderen Verzeichnissen bleibt das Plugin still.

In einer solchen Sitzung blockiert ein `PreToolUse`-Hook Bash-Befehle mit `git commit` oder
`git push` sowie `gh`, auch mit vollem Pfad aufgerufen. Claude nutzt stattdessen
[`agent-commit`](../../guides/signed-commits/) und `agent-gh`.

Der Hook erlaubt `gh` in einem einzelnen, alleinstehenden `podman exec`, `docker exec` oder
`devcontainer exec`. Im [Dev Container](../devcontainer/) ist `gh` der Wrapper mit dem eigenen
Login des Containers. Der Befehl für den Container steht in einfachen Anführungszeichen, zum
Beispiel `podman exec -u vscode <container> bash -lc 'gh pr create --fill'`. Befehle, die um das
exec herum verkettet sind, `GH_TOKEN`, `GITHUB_TOKEN`, `--env-file` und `gh` mit Pfad bleiben
blockiert.

Vor einem Commit, einem Push oder `agent-gh pr create` prüft der Hook außerdem deinen Login. Fehlt
er oder läuft er in weniger als 5 Minuten ab, blockiert der Hook den Befehl. Claude bittet dich
dann, `! agent-token --login` auszuführen, statt auf anderem Weg zu committen oder zu pushen.

Ist dein `gh` der `agent-gh`-Wrapper und dein Login abgelaufen, kann das Plugin auch das Topic
nicht lesen. Der Hook weist Claude dann an, dich um einen Login zu bitten. Er blockiert
`git commit`, `git push` und `gh`, bis du dich anmeldest.

Die Prüfung läuft auch später. Vor einem `git commit`, `git push` oder `gh`-Befehl in einer
ungeschützten Sitzung prüft der Guard das Repository, auf das der Befehl zielt. Ab diesem Befehl
schützt der Guard auch eine Sitzung, die vor der Installation der App oder in einem übergeordneten
Verzeichnis gestartet wurde.

{{< callout type="warning" >}}
Das Plugin ist eine Leitplanke, keine Sandbox. Der Hook vergleicht Befehlstext, daher kommen
`g=git; $g push` oder ein Skript, das pusht, mit deinen Zugangsdaten durch. Der Hook prüft nicht,
auf welchen Container ein exec zielt. Ein exec in einen Container, dessen `gh` deinen Login hat,
kommt durch. Der Hook prüft keine GitHub-MCP-Tools. Für Isolation nutze den
[Container](../container/) oder den [Dev Container](../devcontainer/). Siehe das
[Sicherheitsmodell](../../concepts/security-model/).
{{< /callout >}}

## Nächste Schritte {#next-steps}

* [Agent-Commits signieren](../../guides/signed-commits/)
* [Client-Befehle](../../reference/client-cli/)
