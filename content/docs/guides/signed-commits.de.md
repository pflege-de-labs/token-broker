---
title: Agent-Commits signieren
weight: 3
---

`git commit` in einem Container erzeugt unsignierte Commits. GitHub signiert App-Commits nur, wenn
es sie selbst erstellt. Rulesets mit `required_signatures` blockieren sie dann auf geschützten
Branches. Squash-Merges funktionieren weiterhin, weil GitHub den Squash-Commit signiert.

`agent-commit` sendet die gestageten Änderungen an die GraphQL-Mutation `createCommitOnBranch` und
setzt den lokalen Branch auf den signierten Commit:

```sh
git add -A
agent-commit -m "feat: something" -m "Body."   # or -F <file>
```

* Es pusht beim Committen, ein separates `git push` gibt es also nicht. Wenn ein Branch auf origin
  fehlt, legt `agent-commit` ihn bei `HEAD` an. `HEAD` muss bereits auf GitHub liegen.
* Es verweigert, wenn der lokale Branch Commits hat, die origin fehlen. Es verweigert auch neue
  ausführbare Dateien und Moduswechsel, weil die API keinen Dateimodus kennt und neue Dateien als
  `100644` landen. Committe diese mit `git commit` und merge mit Squash.
* Es teilt große Änderungen auf. Übersteigen die Dateiinhalte `AGENT_COMMIT_MAX_BYTES` (Standard 3
  MB), sendet es mehrere Commits mit höchstens dieser Größe. GitHub beantwortete einen Commit mit
  ~17 MB mit HTTP 499. `agent-commit` hängt `(part i/n)` an die Betreffzeile aller Commits außer dem
  letzten, und erst der letzte enthält die ganze Änderung. Schlägt ein Teil fehl, bleiben die
  vorherigen auf origin und der lokale Branch steht auf ihnen. Führe dasselbe `agent-commit` erneut
  aus, um den Rest zu senden.
* Es nennt die Person, die den Agenten steuert. Jeder Commit bekommt
  `Co-authored-by: <login> <id+login@users.noreply.github.com>`, damit ein Review-Check die Freigabe
  dieser Person ablehnen kann. Der Broker liefert die Identität mit dem Token. Ein Repository mit dem
  Topic `agent-no-co-author` bekommt keinen Trailer. Ein gleicher Trailer in der Nachricht wird nicht
  wiederholt.
* Es erzeugt keine Merge-Commits. Mache stattdessen einen Rebase auf den Basis-Branch.
* `AGENT_COMMIT_MODE=local` macht daraus ein einfaches `git commit`, für Repositories, die keine
  API-Commits wollen.

Im Dev Container weist `/etc/claude-code/CLAUDE.md` Claude Code an, `agent-commit` zu nutzen. Beim
Claude-Code-Plugin blockiert der Guard `git commit` und verweist Claude hierher.

Die vollständige Referenz steht unter [`agent-commit`](../../reference/client-cli/#agent-commit).
