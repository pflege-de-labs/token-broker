---
title: Sign agent commits
weight: 3
---

`git commit` in a container makes unsigned commits. GitHub signs app commits only when it creates
them itself. Rulesets with `required_signatures` then block them on protected branches. Squash
merges still work, because GitHub signs the squash commit.

`agent-commit` sends the staged changes to the GraphQL mutation `createCommitOnBranch` and moves
the local branch onto the signed commit:

```sh
git add -A
agent-commit -m "feat: something" -m "Body."   # or -F <file>
```

* It pushes as it commits, so there is no separate `git push`. If a branch is missing on origin,
  `agent-commit` creates it at `HEAD`. `HEAD` must already be on GitHub.
* It refuses if the local branch has commits that origin lacks. It also refuses new executables and
  mode changes, because the API has no file mode and new files land as `100644`. Commit those with
  `git commit` and merge with squash.
* It splits large changes. When the file contents exceed `AGENT_COMMIT_MAX_BYTES` (default 3 MB), it
  sends several commits of at most that size. GitHub answered a ~17 MB commit with HTTP 499.
  `agent-commit` appends `(part i/n)` to the subject of all but the last commit, and only the last
  holds the whole change. If a part fails, the earlier ones stay on origin and the local branch is
  on them. Run the same `agent-commit` again to send the rest.
* It names the developer who drives the agent. Every commit gets
  `Co-authored-by: <login> <id+login@users.noreply.github.com>`, so a review check can refuse that
  developer's approval. The broker sends the identity with the token. A repository with the topic
  `agent-no-co-author` gets no trailer. An identical trailer in the message is not repeated.
* It creates no merge commits. Rebase onto the base branch instead.
* `AGENT_COMMIT_MODE=local` turns it into plain `git commit`, for repositories that do not want
  API commits.

In the Dev Container, `/etc/claude-code/CLAUDE.md` tells Claude Code to use `agent-commit`. With
the Claude Code plugin, the guard blocks `git commit` and points Claude here.

See [`agent-commit`](../../reference/client-cli/#agent-commit) for the full reference.
