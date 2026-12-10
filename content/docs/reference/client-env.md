---
title: Client environment
weight: 2
---

Variables the client scripts and `agent-run` read.

| Variable | Used by | Meaning |
| --- | --- | --- |
| `TOKEN_BROKER_URL` | `agent-token` and the scripts built on it | Broker URL. Required. |
| `LOGIN_APP_CLIENT_ID` | `agent-token` | Overrides the login app client ID that the broker serves at `/login-app`. |
| `AGENT_TOKEN_NONINTERACTIVE` | `agent-token` | `1` fails instead of starting a device flow. The other scripts set it. |
| `AGENT_TOKEN_SCOPE` | `agent-token` and the scripts built on it, `agent-run` | `workflows`: request that [scope](../../guides/scopes/). Needs a login from the last 10 minutes. Default: no scope. |
| `XDG_CACHE_HOME` | `agent-token`, `agent-run` | Base of the cache directory. Default: `~/.cache`. The cache is `<base>/agent-token`. |
| `AGENT_COMMIT_MODE` | `agent-commit` | `local` runs plain `git commit`. Default: `api`. |
| `GH_REPO` | `agent-gh` | Target repository, as for `gh`. |
| `AGENT_APP_SLUG` | `agent-run` | Slug of the agent app. Required. |
| `AGENT_IMAGE` | `agent-run` | Image to run. Default: `localhost/agent-sandbox:latest`. |
| `AGENT_PODMAN_ARGS` | `agent-run` | Extra `podman run` flags. |
| `CLAUDE_CODE_OAUTH_TOKEN`, `ANTHROPIC_API_KEY` | `agent-run` | Passed into the container for Claude Code's authentication. |

## Where the broker URL comes from

* Claude Code plugin: the plugin uses `TOKEN_BROKER_URL`. If that is not set, it uses the plugin
  option `broker_url`. If that is not set, it uses the Actions variable `AGENT_TOKEN_BROKER_URL`
  of the organization (never the repository), which it reads with your `gh`.
* Dev Container: it reads `AGENT_TOKEN_BROKER_URL` and `AGENT_LOGIN_CLIENT_ID` on the host and
  passes them in as `TOKEN_BROKER_URL` and `LOGIN_APP_CLIENT_ID`. See
  [Dev Container](../../getting-started/devcontainer/).
* Everything else: set `TOKEN_BROKER_URL` yourself.
