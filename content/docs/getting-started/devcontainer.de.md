---
title: Dev Container
weight: 5
---

Das Dev Container Feature `agent-token` installiert die Client-Skripte, auf ein Release festgelegt,
in einen Devcontainer. Das Feature liegt in
[pflege-de-labs/devcontainer-features](https://github.com/pflege-de-labs/devcontainer-features#agent-token).

Das
[`.devcontainer/`](https://github.com/pflege-de-labs/token-broker/tree/main/.devcontainer) des
token-broker-Repositorys ist ein funktionierendes Setup zum Kopieren. Das Setup:

* Installiert die Skripte mit dem Feature, in `devcontainer.json` per Digest festgelegt.
* Setzt die Bot-Identität und installiert Claude Code sowie die Toolchain aus `mise.toml`.
* Ergänzt einen SessionStart-Hook als Managed Settings. Der Hook erinnert dich, wenn der Login
  fehlt.
* Begrenzt ausgehenden Verkehr mit einer Egress-Firewall auf eine Positivliste von Domains plus den
  Broker-Host.

Beim ersten Verbinden zeigt das Terminal einen Device-Code. Melde dich dort an. Mit Podman
setze `"dev.containers.dockerPath": "podman"` in deinen VS-Code-Einstellungen.

## Client-Release wählen {#choose-the-client-release}

Das Feature installiert das Release, auf das es festgelegt ist, und prüft den Download gegen eine
in devcontainer-features geprüfte sha256. Für ein anderes Release setze die Option `version`
des Features:

```jsonc
"features": {
  "ghcr.io/pflege-de-labs/devcontainer-features/agent-token:1": { "version": "0.7.0" }
}
```

| Option | Standard | Beschreibung |
| --- | --- | --- |
| `version` | leer: das festgelegte Release | Ein token-broker-Release, zum Beispiel `0.7.0`. Wird nur gegen die `checksums.txt` dieses Releases geprüft. |

Ein neues Client-Release wird mit einer neuen Feature-Version zum Standard. Um es zu übernehmen,
baue den Devcontainer neu.

## Broker-URL und Login-App {#broker-url-and-login-app}

Zwei Actions-Variablen liefern die Broker-URL und die Client-ID der Login-App. Das Repository
liefert sie nicht:

| Variable | Umgebung im Container |
| --- | --- |
| `AGENT_TOKEN_BROKER_URL` | `TOKEN_BROKER_URL` |
| `AGENT_LOGIN_CLIENT_ID` | `LOGIN_APP_CLIENT_ID` |

Eine Repository-Variable gleichen Namens überschreibt den Wert der Organisation. Im Container kann
nichts Variablen lesen, deshalb läuft
[`broker-env.sh`](https://github.com/pflege-de-labs/token-broker/blob/main/.devcontainer/broker-env.sh)
als `initializeCommand` auf dem Rechner. Es braucht `gh` (angemeldet, Scope `repo`) und `jq`, liest
beide Variablen für das `origin`-Repository und schreibt `.devcontainer/.env`, das `runArgs` mit
`--env-file` übergibt:

```jsonc
{
  "initializeCommand": ".devcontainer/broker-env.sh",
  "runArgs": ["--env-file=${localWorkspaceFolder}/.devcontainer/.env"]
}
```

## Gut zu wissen {#things-to-know}

* Alles, was im Container committet oder gepusht wird, geht als Bot der Agent-App hinaus, auch
  Commits aus der Source-Control-Ansicht von VS Code. Committe auf dem Rechner als du selbst.
* Der Agent committet mit [`agent-commit`](../../guides/signed-commits/), damit Branches, die
  Signaturen verlangen, die Commits akzeptieren.
* VS Code leitet deine Zugangsdaten in Devcontainer weiter. Das Setup schaltet
  `git.terminalAuthentication` und `github.gitAuthentication` ab, überschreibt `GIT_AUTHOR_*` und
  `GIT_COMMITTER_*` und lässt den Credential-Helper `quit=1` antworten, wenn er kein Token hat. Dein
  SSH-Agent wird weiterhin weitergeleitet. Die Firewall blockiert Port 22, aber der SSH-Agent kann
  noch signieren. Für volle Isolation nutze [`agent-run`](../container/).
* Ein git Worktree funktioniert nicht als Workspace, weil sein `.git` außerhalb des Mounts zeigt.
  Öffne einen Klon und lege Worktrees darin an, mit
  `git worktree add --relative-paths .worktrees/<name> -b <branch>` (git 2.48+, `/.worktrees/` in
  `.git/info/exclude`). Ihre Pfade funktionieren dann im Container und auf dem Host.
* Netzwerkzugriff über die Positivliste hinaus braucht eine Änderung an `allowed-domains` und einen
  Rebuild.

Für ein Image ohne das Feature siehe
[Die Skripte im eigenen Image nutzen](../../guides/image-without-feature/). Für den GitHub-MCP-Server
siehe [`agent-github-mcp`](../../reference/client-cli/#agent-github-mcp).
