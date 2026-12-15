---
title: Security model
weight: 2
---

## What the agent never sees

* The agent app's private key and the login app's client secret. They exist only in the broker.
* The developer's own credentials. Agent commits and API calls use agent tokens, so they cannot
  act as the developer.

An agent token is limited to one repository, lives one hour and carries only the configured
permissions. Apart from metadata, the default is contents, pull requests and issues. It has no
workflow, administration or secrets permissions. It has at most read access to Actions, checks and
statuses. So it cannot edit CI, manage the repository or report a required check as green.

## Agents run only reviewed workflows

Agents start workflows with [`repository_dispatch`](../../guides/scopes/#running-workflows-by-dispatch),
This runs the workflow file from the default branch, so only reviewed code runs. The `actions`
scope does not exist. The permission `actions: write` can dispatch any workflow on any ref,
including agent branches. It can also cancel and delete runs and disable workflows.

Editing CI stays with humans by default. A deployment can enable the opt-in `workflows`
[scope](../../guides/scopes/#the-workflows-scope). A developer gets it only within 10 minutes of a
fresh device-flow login. So an agent cannot elevate itself with a cached login. But the login does
not name a scope or repository. After any re-login, the agent can request it. A workflow gets the
scope only if `ACTIONS_SCOPE_WORKFLOWS` lists its `job_workflow_ref`.

Editing a workflow includes running it. A pushed workflow runs on its `push` or `pull_request`
trigger, and its `permissions:` key can raise `GITHUB_TOKEN` to write access. Code from agent
branches runs without privileges until a human merges it. This protects a repository. The broker
does not enforce the
[prerequisites](../../guides/scopes/#before-enabling-workflows-on-a-repository).

## Installations outside your organizations

The agent app is public, so any GitHub account can install it. GitHub offers no way to refuse an
installation. The broker limits the damage in two ways:

* It checks the account of the installation against `GITHUB_ORG` before it mints a token. It
  refuses a token for any other account. It checks the account that the token comes from, not
  only the owner that the request names.
* With a webhook secret, it deletes installations on accounts outside `GITHUB_ORG`. It acts on
  new installations only (event `installation`, action `created`). If the broker misses the
  event, the installation stays, but it gets no tokens. A delete cannot be undone. Add an organization to `GITHUB_ORG` before it
  installs the app.

See [ADR 24](https://github.com/pflege-de-labs/token-broker/blob/main/docs/adr/0024-refuse-and-remove-foreign-installations.md).

## Humans stay in the loop

The agent app can approve pull requests, and with contents write its approvals count toward
required reviews. Every repository that has the app installed must therefore require a code owner
review and have a `CODEOWNERS` file that names human teams. Bots cannot be code owners. See
[Set review rules](../../guides/review-rules/).

## The plugin is a guardrail, not a sandbox

The Claude Code plugin tells Claude to use agent tokens. It blocks `git commit`, `git push` and
`gh` by matching command text. If the agent login is missing or stale, the plugin blocks commits,
pushes and new pull requests. Claude then asks for a login instead of using the developer's SSH
key. If the expired login keeps the plugin from reading the topics of a repository, the plugin
blocks them too (fail closed). A command like `g=git; $g push` or a script that pushes gets through
and uses the developer's credentials. The plugin does not check GitHub MCP tools. The block also
follows the session, not the directory: after a `cd` into another repository it still applies.

Repository admins can edit topics by hand. A wrong topic costs a failed call and nothing more,
because the broker refuses tokens where the app is not installed.

## Host versus container

| | Host with the plugin | Container or Dev Container |
| --- | --- | --- |
| Developer credentials (`~/.ssh`, `gh` login) | reachable by the agent | not mounted |
| Enforcement | command-text guard | the container's contents |
| Network | unrestricted | Dev Container: egress firewall with an allowlist |

On the host, deny the agent read access to `~/.ssh`, `~/.config/gh` and `~/.cache/agent-token`.
For isolation, run the agent with [`agent-run`](../../getting-started/container/) or in the
[Dev Container](../../getting-started/devcontainer/). The agent cannot lift the firewall of the
Dev Container. But your forwarded SSH agent can still sign. For full isolation, use `agent-run`.
Skipping the permission prompts of Claude is reasonable only with the firewall active.

## Exposure of the broker

The device-flow client ID is public, so a reachable broker invites phishing. Keep `/token`
internal. Only `/token/actions` is built for public exposure. It accepts Actions OIDC tokens and
nothing else. The optional `POST /webhook` is the only other route that GitHub calls. It exists
only with a webhook secret and rejects every request without a valid signature. The broker needs
outbound access to `api.github.com` and `token.actions.githubusercontent.com` only. Run the broker
behind TLS.

Limits: local git makes unsigned commits. On branches that require signatures, use
[`agent-commit`](../../guides/signed-commits/) or squash-merge.
