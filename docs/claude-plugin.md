# Claude Code plugin `agent-token`

Without a container, Claude Code runs with the developer's own `gh` login and SSH keys. The plugin
tells it, at session start, to commit and call GitHub as the agent app instead, in every
repository the agent app is installed on.

## Install

```sh
claude plugin marketplace add pflege-de-labs/token-broker
claude plugin install agent-token@pflege-de-token-broker   # optional: --config broker_url=https://<broker>
```

Then, once per 8h, log in from the Claude prompt: `! agent-token --login`. The plugin needs `gh`
(logged in), `jq`, `curl` and `git` on the host. The plugin follows `main`. Marketplace auto-update
is off by default, so update with `claude plugin update agent-token@pflege-de-token-broker` or turn
it on in `/plugin`.

## What it does

The plugin's `bin/` holds the [client scripts](../client/README.md). Claude Code puts it on the
Bash tool's `PATH`, after your own entries, so an `agent-token` from Homebrew or
`scripts/install.sh` takes precedence.

A `SessionStart` hook ([`session-start.sh`](../plugins/agent-token/hooks/session-start.sh)) reads
the current repository's topics with `gh repo view`. github-ops sets the topic
`agent-token-broker` on every repository with `agent: true`, the same flag that installs the agent
app. Every other directory gets no output, except the login warning below. With the topic, the hook:

- Checks for `jq`, `curl` and `git`. If one is missing, it tells Claude not to write to GitHub.
- Finds the broker URL: `TOKEN_BROKER_URL`, else the plugin option `broker_url` (`/config`), else
  the org Actions variable `AGENT_TOKEN_BROKER_URL`. It never reads repo variables, so a repo
  admin cannot redirect logins. It accepts `https://` URLs only and exports the URL to later Bash
  commands through `CLAUDE_ENV_FILE`.
- Adds [`agent-token.md`](../plugins/agent-token/hooks/agent-token.md) and the result of
  `agent-token --check` to Claude's context.

In such a session a `PreToolUse` hook ([`guard.sh`](../plugins/agent-token/hooks/guard.sh))
blocks Bash commands with `git commit`, `git push` (with any git options before them) or `gh` (also
by its full path). Before those commands, and before `agent-commit` and `agent-gh pr create`, it
runs `agent-token --check`. If the login is missing or stale (expiring within 5 minutes), it blocks
the command and tells Claude to ask for `! agent-token --login` instead of looking for another
way (ADR 17). Without `jq` it blocks every command, because it cannot read them. The
session start leaves a marker for it in `$TMPDIR/claude-agent-token/<session id>`. The test cases
are in `plugins/agent-token/test.sh`, which runs in CI.

The guard allows `gh` inside one standalone `podman exec`, `docker exec` or `devcontainer exec`,
because in the agent devcontainer `gh` is the wrapper, with the container's own login. Quote the
command for the container in single quotes, for example
`podman exec -u vscode <container> bash -lc 'gh pr create --fill'`. The guard still blocks commands
chained around the exec, `GH_TOKEN`, `GITHUB_TOKEN`, `--env-file` and `gh` by a path (ADR 18).

The container keeps its own login, separate from the host's. Log in there from the Claude prompt
with `! podman exec -u vscode <container> bash -lc 'agent-token --login'` (or `docker exec`). The
plugin asks for this form when a call inside the container lacks a login.

If `gh` is the `agent-gh` wrapper and `gh repo view` fails for want of a login, the topic is
unknown. Then the session start tells Claude to ask for `! agent-token --login` and leaves
`<session id>.unknown`. The guard blocks `git commit`, `git push` and `gh` until the check works
again. Other `gh` failures leave the session unguarded, as before.

In an unmarked session the guard reruns the topic check before each `git commit`, `git push` or
`gh` command, in the directory the command targets (`cd <dir> && …`, `git -C <dir>`, else the
session's working directory). If the repo now carries the topic, it marks the session, blocks the
command and shows Claude the same context. So the guard also covers sessions that started
before the app was installed, or outside the repo. Each such command in a repo without the topic
costs one `gh repo view`.

## Limits

- It is a guardrail, not a sandbox: the guard matches command text, so `g=git; $g push`,
  `"$(command -v git)" push` or a script that pushes get through with the developer's credentials.
  The guard does not check which container an exec targets: one whose `gh` has the developer's
  credentials gets through. The GitHub MCP tools are not Bash commands and are not guarded. For
  isolation, run the agent with [`agent-run`](local.md) or the [devcontainer](containers.md).
- The marker belongs to the session, not the directory: after a `cd` into another repo the guard
  still applies. The late check reads only the first `cd` or `-C` in a command, so
  `cd a && cd b && git push` is checked in `a`.
- Repo admins can edit topics by hand. The broker still refuses tokens where the app is not
  installed, so a wrong topic costs a failed call, nothing more.
