---
title: Review-Regeln setzen
weight: 4
---

Die Agent-App hat Schreibrechte auf Inhalte, daher zählen ihre Freigaben für erforderliche
Reviews. Bots können keine Code Owner sein, also schließt ein Code-Owner-Review die Lücke. Jedes
Repository, auf dem die App installiert ist, braucht deshalb:

1. Eine `CODEOWNERS`-Datei, die menschliche Teams nennt.
2. Eine Regel auf dem Default-Branch, die ein **Code-Owner-Review** verlangt.
3. Keinen Bypass für die Agent-App in irgendeinem Ruleset.

Commits und Pull Requests des Agenten erscheinen dann als Bot der App und brauchen ein
menschliches Review.

Das Code-Owner-Review hält die Person nicht auf, die den Agenten steuert. GitHub zählt ihre
Freigabe, weil die App der Autor ist. `agent-commit` nennt sie deshalb als Co-Autor (siehe
[Agent-Commits signieren](../signed-commits/)). Ein Check, der Freigaben von Co-Autoren ablehnt, ist
vorgeschlagen (ADR 21). Bis dahin lässt du Agent-Pull-Requests von einer zweiten Person prüfen.

Wenn du signierte Commits verlangst, merge Agent-Pull-Requests mit **Squash**. Dann erstellt und
signiert GitHub den Commit auf dem geschützten Branch. Siehe
[Agent-Commits signieren](../signed-commits/).

Siehe auch [GitHub-Apps einrichten](../github-apps/).
