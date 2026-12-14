---
title: Set review rules
weight: 4
---

The agent app has contents write permission, so its approvals can count toward required reviews.
Bots cannot be code owners, so a code owner review closes the gap. Every repository that has the
app installed therefore needs:

1. A `CODEOWNERS` file that names human teams.
2. A rule on the default branch that requires a **code owner review**.
3. No bypass for the agent app in any ruleset.

Agent commits and pull requests then appear as the bot of the app and need a human review.

The code owner review does not stop the developer who drives the agent. GitHub counts their
approval, because the app is the author. `agent-commit` therefore names them as co-author (see
[Sign agent commits](../signed-commits/)). A check that refuses co-author approvals is proposed
(ADR 21). Until then, ask a second person to review agent pull requests.

If you require signed commits, merge agent pull requests with **squash**. Then GitHub creates and
signs the commit on the protected branch. See [Sign agent commits](../signed-commits/).

See also [Set up the GitHub Apps](../github-apps/).
