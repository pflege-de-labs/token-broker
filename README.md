# token-broker

Gives coding agents (e.g. Claude Code) their own GitHub identity instead of a developer's.
Developers and GitHub Actions workflows exchange proof of who they are for a short-lived token
of a dedicated **agent GitHub App**. Agent commits and PRs show up as `<app>[bot]` and need a
human review, and developer credentials never reach the agent.

## Features

- **Narrow tokens:** one repository, one hour, contents, pull request and issue access only.
- **Opt-in `workflows` scope** for editing workflows after a fresh login; agents start workflows
  only through `repository_dispatch` ([docs/scopes.md](docs/scopes.md)).
- **Developer login via device flow** with a permission-less login app; a token only for repos
  the developer has write access to.
- **GitHub Actions via OIDC:** `POST /token/actions`, safe to expose publicly, with optional
  ref and workflow allowlists.
- **Scoped to a list of orgs** and to repos the agent app is installed on.
- **Private key stays in the broker;** agents and workstations never see it.
- **Audit log** of every issued or denied token: who, which repo, why.
- **Agent container** (`agent-run`) that runs Claude Code with only the agent token.
- **Operations:** liveness and readiness probes, Prometheus metrics, signed image, Helm chart.

| Caller | Proves identity with | Endpoint |
|---|---|---|
| Developer (local agent) | user token of a permission-less **login app**, via device flow | `POST /token` |
| GitHub Actions workflow | the workflow's **OIDC token** | `POST /token/actions` (or `/token`) |

A token is issued only if the developer has write access to the repository, or the OIDC
token's `repository` and `sub` claims name it, and the agent app is installed there.

![token-broker architecture](docs/diagrams/architecture.svg)

Source: [`docs/diagrams/architecture.puml`](docs/diagrams/architecture.puml); re-render with
`plantuml -tsvg --no-error-image docs/diagrams/*.puml`.

## Use it locally

Full guide: <https://pflege-de-labs.github.io/token-broker/>. Requirements: `curl`, `jq`, `gh`, `git`.

With Claude Code, install the plugin. It brings the [client scripts](client/README.md) and reads
the broker URL from the org variable `AGENT_TOKEN_BROKER_URL` ([docs/claude-plugin.md](docs/claude-plugin.md)):

```sh
claude plugin marketplace add pflege-de-labs/token-broker
claude plugin install agent-token@pflege-de-token-broker
```

Without Claude Code (or for `agent-run`), install a pinned release of the scripts with Homebrew or
the install script (ADR 15). You need the broker URL from the deployment; the broker serves the
login app's client ID (`GET /login-app`) (pflege-de: [cc-gitops `docs/token-broker.md`](https://github.com/pflege-de/cc-gitops/blob/main/docs/token-broker.md)).

```sh
brew tap pflege-de-labs/token-broker https://github.com/pflege-de-labs/token-broker
brew trust --tap pflege-de-labs/token-broker   # Homebrew loads third-party taps only once trusted
brew install agent-token
# or: curl -fsSL https://raw.githubusercontent.com/pflege-de-labs/token-broker/main/scripts/install.sh | bash
export TOKEN_BROKER_URL=https://<broker>   # internal route
agent-token my-org/my-repo                # prints a 1h agent token
```

The first run prints a code for <https://github.com/login/device>. The login token is cached
in `~/.cache/agent-token/login.json` (mode 600) for 8 hours, so later runs need no browser.

To run the agent with only that token, use the container setup in
[docs/local.md](docs/local.md): `agent-run` starts Claude Code with your checkout, renews the
token during long sessions and keeps your own keys and `gh` login out of the container.
Without a container, deny the agent read access to `~/.ssh`, `~/.config/gh` and
`~/.cache/agent-token`.

On the host, the plugin detects repos that use agent tokens and tells Claude to commit and call
GitHub with them; it is a guardrail, not a sandbox.

Commits made with local git are not signed. Merge agent PRs with **squash**, so the commit on
a branch that requires signatures is created and signed by GitHub.

## Use it in CI

Workflows request an OIDC token with audience `token-broker` and exchange it at the broker.
On GitHub-hosted runners that needs the public, Actions-only route; on self-hosted runners with
internal network access the internal route works too. Workflow template, runner selection and
optional ref/workflow restrictions: [docs/actions.md](docs/actions.md).

## Review rules

The agent app can approve PRs, and its approvals count toward required reviews. Every
repository it is installed on must therefore **require a code owner review** and have a
`CODEOWNERS` file naming human teams: bots cannot be code owners. See
[docs/github-apps.md](docs/github-apps.md).

## Deploy

Container image `ghcr.io/pflege-de-labs/token-broker` and Helm chart `charts/token-broker`, published
to `oci://ghcr.io/pflege-de-labs/charts`. Chart values are documented in
[`values.yaml`](charts/token-broker/values.yaml). The chart has no deployment-specific defaults;
pflege-de's deployment lives in [cc-gitops `apps/token-broker/`](https://github.com/pflege-de/cc-gitops/tree/main/apps/token-broker).

The broker needs outbound access to `api.github.com` and `token.actions.githubusercontent.com`
only; GitHub never calls it. Run it behind TLS.

| Variable | |
|---|---|
| `GITHUB_APP_ID`, `GITHUB_APP_PRIVATE_KEY_FILE` | agent app |
| `GITHUB_ORG` | only repositories of these orgs get tokens, comma-separated |
| `LOGIN_APP_CLIENT_ID`, `LOGIN_APP_CLIENT_SECRET` | login app |
| `ACTIONS_OIDC_AUDIENCE` | default `token-broker` |
| `ACTIONS_OIDC_ISSUER` | default `https://token.actions.githubusercontent.com` |
| `ACTIONS_ALLOWED_REFS`, `ACTIONS_ALLOWED_WORKFLOWS` | optional allowlists, comma-separated globs |
| `AGENT_PERMISSIONS` | agent token permissions as `name:level,...`; default `contents:write,pull_requests:write,issues:write,metadata:read` |
| `AGENT_SCOPES` | opt-in scopes clients may request: `workflows` ([docs/scopes.md](docs/scopes.md)) |
| `ACTIONS_SCOPE_WORKFLOWS` | `job_workflow_ref` globs of workflows that may request a scope; empty allows none |
| `LISTEN_ADDR`, `GITHUB_API_URL` | defaults `:8080`, `https://api.github.com` |

Endpoints besides `/token` and `/token/actions`: `/login-app` (`{"client_id": ...}` for the
device flow), `/healthz` (liveness), `/readyz` (GitHub accepts the app key), `/metrics` (Prometheus).

Setting up the two GitHub Apps: [docs/github-apps.md](docs/github-apps.md).

## Develop

Tool versions are in `mise.toml` (`mise install`). The [devcontainer](.devcontainer) runs Claude
Code as the agent on this repository; see [docs/containers.md](docs/containers.md#devcontainer).

```sh
go test ./...
golangci-lint run
scripts/check-chart-render.sh charts/token-broker   # chart render assertions
```

Releases: push a `vX.Y.Z` tag on `main` to build and sign the image. The chart is versioned
separately and published when `version` in `Chart.yaml` changes on `main`.
