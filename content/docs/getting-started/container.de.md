---
title: Container
weight: 4
---

`agent-run` startet Claude Code in einem Container, dessen einzige GitHub-Zugangsdaten ein
Agent-Token für ein Repository sind. Deine SSH-Schlüssel, dein `gh`-Login, deine git-Konfiguration und
das Login-Token des Brokers bleiben auf deinem Rechner.

## Bevor du beginnst {#before-you-start}

* `podman`, `curl`, `jq` und `git` auf dem Rechner.
* `agent-token` in deinem `PATH` ([Homebrew](../homebrew/) oder [Installationsskript](../install-script/)).
* Ein Klon des [token-broker-Repositorys](https://github.com/pflege-de-labs/token-broker), das
  `agent-run` und die Image-Definition in `container/` enthält.

## Image bauen {#build-the-image}

```sh
podman build -t localhost/agent-sandbox:latest container/
```

## Konfigurieren {#configure}

```sh
export TOKEN_BROKER_URL=https://<broker>
export AGENT_APP_SLUG=<agent app slug>
export CLAUDE_CODE_OAUTH_TOKEN=<from `claude setup-token`>   # or ANTHROPIC_API_KEY
```

## Starten {#run}

Starte es aus einem Checkout heraus (ein Klon oder ein git Worktree):

```sh
/path/to/token-broker/agent-run                 # repository from the `origin` remote
/path/to/token-broker/agent-run my-org/my-repo  # explicit repository
/path/to/token-broker/agent-run -p "fix the failing test"   # arguments go to claude
```

`agent-run`:

* Holt mit `agent-token` ein Agent-Token, beim ersten Mal per Device Flow. Es erneuert das Token
  alle 45 Minuten, solange die Sitzung läuft, und gibt es dem Container als schreibgeschützte Datei.
* Bindet den Checkout unter demselben Pfad ein, dazu das `.git` des Haupt-Repositorys für
  Worktrees.
* Schreibt GitHub-SSH-Remotes auf HTTPS um, damit git mit dem Agent-Token pusht.
* Setzt die Commit-Identität auf
  `<app>[bot] <<bot user ID>+<app>[bot]@users.noreply.github.com>`.
* Hält die Einstellungen von Claude Code im benannten Volume `agent-claude`.
* Bildet deinen Benutzer auf den Container-Benutzer ab, damit Dateien dir gehören.
* Installiert vor dem Start von Claude die Toolchain des Repositorys aus `mise.toml` oder
  `.tool-versions`.

`AGENT_IMAGE` wählt ein anderes Image. `AGENT_PODMAN_ARGS` ergänzt podman-Flags, zum Beispiel
`--entrypoint sh` für eine Shell statt Claude.

## Toolchains {#toolchains}

Das Image enthält nur, was jedes Repository braucht: git, `gh`, `jq`, `curl`, `make`, `unzip`,
ripgrep, shellcheck, python3 und [mise](https://mise.jdx.dev). Alles andere kommt aus der
mise-Konfiguration des Repositorys, in den dort festgelegten Versionen. Installationen und Caches
liegen in den Volumes `agent-mise` und `agent-cache`, daher lädt nur die erste Sitzung je Version
herunter. Ein Repository ohne mise-Konfiguration bekommt keine zusätzlichen Tools.

`agent-run` vertraut nur der mise-Konfiguration des eingebundenen Checkouts. Ein fehlgeschlagenes
`mise install` gibt eine Warnung aus, und Claude startet trotzdem.

{{< callout type="warning" >}}
Binde nie Cloud-Zugangsdaten (`~/.aws`, Kubeconfigs) ein. Es sind Entwickler-Zugangsdaten.
Lass den Agenten Code schreiben und `terraform plan` stattdessen in der CI ausführen.
{{< /callout >}}

## Grenzen {#limits}

* Das Token gilt für ein Repository. Der Abruf privater Abhängigkeiten aus anderen Repositories,
  etwa Go-Modulen, schlägt fehl.
* Commits sind unsigniert. Merge Agent-Pull-Requests mit Squash.
* Nach 8 Stunden läuft das Login-Token ab, und die nächste Erneuerung gibt einen Device-Code im
  Terminal aus.
