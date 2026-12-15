# token-broker

Gives coding agents (for example Claude Code) their own GitHub identity instead of a
developer's. Developers and GitHub Actions workflows exchange proof of who they are for a
short-lived token of a dedicated agent GitHub App. Agent commits and PRs show up as `<app>[bot]`
and need a human review. Developer credentials never reach the agent.

## Features

- Tokens are narrow: one repository, one hour, contents, pull request and issue access only.
- Agents never edit workflows. They start reviewed workflows only through `repository_dispatch`
  ([docs/workflows.md](docs/workflows.md)).
- Developers log in with the device flow and a permission-less login app. A developer gets a
  token only for repos with write access.
- GitHub Actions workflows authenticate with OIDC through `POST /token/actions`. This route is
  safe to expose publicly and supports optional ref and workflow allowlists.
- Tokens are limited to a list of orgs and to repos where the agent app is installed. If the
  webhook is on, the broker uninstalls the app from accounts outside that list (ADR 24).
- The private key stays in the broker. Agents and workstations never see it.
- The audit log records every issued or denied token: who, which repo, why.
- The agent container (`agent-run`) runs Claude Code with only the agent token.
- Operations: liveness and readiness probes, Prometheus metrics, signed image, Helm chart.

| Caller | Proves identity with | Endpoint |
|---|---|---|
| Developer (local agent) | user token of a permission-less login app, via device flow | `POST /token` |
| GitHub Actions workflow | the OIDC token of the workflow | `POST /token/actions` (or `/token`) |

The broker issues a token only if the agent app is installed on the repository and one of two
conditions holds. Either the developer has write access to the repository, or the `repository` and
`sub` claims of the OIDC token name it.

![token-broker architecture](docs/diagrams/architecture.svg)

Source: [`docs/diagrams/architecture.puml`](docs/diagrams/architecture.puml). To re-render, run
`plantuml -tsvg --no-error-image docs/diagrams/*.puml`.

## Use it locally

Full guide: <https://pflege-de-labs.github.io/token-broker/>. Requirements: `curl`, `jq`, `gh`, `git`.

With Claude Code, install the plugin. It brings the [client scripts](client/README.md) and reads
the broker URL from the org variable `AGENT_TOKEN_BROKER_URL` ([docs/claude-plugin.md](docs/claude-plugin.md)):

```sh
claude plugin marketplace add pflege-de-labs/token-broker
claude plugin install agent-token@pflege-de-token-broker
```

If you do not use Claude Code, or if you use `agent-run`, install a pinned release of the scripts
with Homebrew or the install script (ADR 15). You need the broker URL from the deployment. The
broker serves the client ID of the login app (`GET /login-app`). For the pflege-de deployment, see
[cc-gitops `docs/token-broker.md`](https://github.com/pflege-de/cc-gitops/blob/main/docs/token-broker.md).

```sh
brew tap pflege-de-labs/token-broker https://github.com/pflege-de-labs/token-broker
brew trust --tap pflege-de-labs/token-broker   # Homebrew loads third-party taps only once trusted
brew install agent-token
# or: curl -fsSL https://raw.githubusercontent.com/pflege-de-labs/token-broker/main/scripts/install.sh | bash
export TOKEN_BROKER_URL=https://<broker>   # internal route
agent-token my-org/my-repo                # prints a 1h agent token
```

The first run prints a code for <https://github.com/login/device>. The script caches the login
token in `~/.cache/agent-token/login.json` (mode 600) for 8 hours, so later runs need no browser.

To run the agent with only that token, use the container setup in
[docs/local.md](docs/local.md). `agent-run` starts Claude Code with your checkout and renews the
token during long sessions. It keeps your own keys and `gh` login out of the container.
If you do not use a container, deny the agent read access to `~/.ssh`, `~/.config/gh` and
`~/.cache/agent-token`.

On the host, the plugin detects repos that use agent tokens and tells Claude to commit and call
GitHub with them. This is a guardrail, not a sandbox.

Local git does not sign commits. Merge agent PRs with squash. Then GitHub creates and signs the
commit on a branch that requires signatures.

## Use it in CI

Workflows request an OIDC token with audience `token-broker` and exchange it at the broker.
GitHub-hosted runners need the public, Actions-only route. Self-hosted runners with internal
network access can use the internal route too. [docs/actions.md](docs/actions.md) has a workflow
template, runner selection and optional ref and workflow restrictions.

## Review rules

The agent app can approve PRs, and its approvals count toward required reviews. Therefore every
repository with the agent app installed must require a code owner review and have a `CODEOWNERS`
file that names human teams. Bots cannot be code owners. See
[docs/github-apps.md](docs/github-apps.md).

## Deploy

The container image is `ghcr.io/pflege-de-labs/token-broker`. The Helm chart is
`charts/token-broker`, published to `oci://ghcr.io/pflege-de-labs/charts`.
[`values.yaml`](charts/token-broker/values.yaml) documents the chart values. The chart has no
deployment-specific defaults. The pflege-de deployment lives in
[cc-gitops `apps/token-broker/`](https://github.com/pflege-de/cc-gitops/tree/main/apps/token-broker).

The broker needs outbound access only to `api.github.com`,
`token.actions.githubusercontent.com` and, with token records, NATS. If the webhook is on, GitHub
also calls it. Run it behind
TLS.

| Variable | |
|---|---|
| `GITHUB_APP_ID`, `GITHUB_APP_PRIVATE_KEY_FILE` | agent app |
| `GITHUB_ORG` | only repositories of these orgs get tokens, comma-separated |
| `LOGIN_APP_CLIENT_ID`, `LOGIN_APP_CLIENT_SECRET` | login app |
| `ACTIONS_OIDC_AUDIENCE` | default `token-broker` |
| `ACTIONS_OIDC_ISSUER` | default `https://token.actions.githubusercontent.com` |
| `ACTIONS_ALLOWED_REFS`, `ACTIONS_ALLOWED_WORKFLOWS` | optional allowlists, comma-separated globs |
| `AGENT_PERMISSIONS` | agent token permissions as `name:level,...`. Default `contents:write,pull_requests:write,issues:write,metadata:read`. Only permissions on the allowlist in `main.go` (ADR 21) |
| `GITHUB_WEBHOOK_SECRET` | webhook secret of the agent app. Empty disables `/webhook` |
| `NATS_URL`, `NATS_USER`, `NATS_PASSWORD` | records every issued token in a NATS key-value bucket (ADR 22). Empty `NATS_URL` issues tokens unrecorded |
| `NATS_BUCKET` | default `agent-tokens`. The bucket must exist |
| `LISTEN_ADDR`, `GITHUB_API_URL` | defaults `:8080`, `https://api.github.com` |

Endpoints besides `/token` and `/token/actions`: `/login-app` (`{"client_id": ...}` for the
device flow), `/healthz` (liveness), `/readyz` (GitHub accepts the app key), `/metrics` (Prometheus).
With a webhook secret, the broker also serves `POST /webhook` for installation events (ADR 24).

Setting up the two GitHub Apps: [docs/github-apps.md](docs/github-apps.md).

## Develop

Tool versions are in `mise.toml` (`mise install`). The [devcontainer](.devcontainer) runs Claude
Code as the agent on this repository. See [docs/containers.md](docs/containers.md#devcontainer).

```sh
go test ./...
golangci-lint run
scripts/check-chart-render.sh charts/token-broker   # chart render assertions
```

Releases: push a `vX.Y.Z` tag on `main` to build and sign the image. The chart is versioned
separately and published when `version` in `Chart.yaml` changes on `main`.
