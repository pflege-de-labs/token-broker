# Workflows: editing and running them

Agent tokens can commit, push, open PRs and work on issues. They cannot change
`.github/workflows/` or dispatch and re-run workflows with `actions: write`.

- The agent leaves workflow changes uncommitted, and a human commits them. Agent tokens never get
  `workflows: write` (ADR 23).
- To run a workflow, the agent sends a [`repository_dispatch`](#running-workflows-by-dispatch) to
  a reviewed workflow, or pushes a commit to re-run CI. Agent tokens get `actions: read` at most
  (ADR 19, ADR 21).

## Running workflows by dispatch

`repository_dispatch` needs only `contents: write`, which every agent token has. The dispatch runs
the workflow file from the default branch, so only reviewed code runs. To make a human approve each
run, put the job in an environment with required reviewers:

```yaml
on:
  repository_dispatch:
    types: [agent-release]
jobs:
  request:              # no environment: shows the reviewer what was asked
    runs-on: ubuntu-latest
    steps:
      - run: printf '```json\n%s\n```\n' "$PAYLOAD" >> "$GITHUB_STEP_SUMMARY"  # fenced: shown as text
        env:
          PAYLOAD: ${{ toJSON(github.event.client_payload) }}
  release:
    needs: request
    environment: agent-release   # required reviewers
    runs-on: ubuntu-latest
    steps: [...]
```

```sh
agent-gh api repos/acme/app/dispatches -f event_type=agent-release   # `gh` in the devcontainer
```

The payload must not choose the ref to check out or the commands to run. The payload must reach
steps only through `env:`, never through `${{ }}` inside `run:`.

Why not `actions: write`: it dispatches any workflow on any ref, including agent branches. It
also lets the agent cancel and delete runs and logs, disable workflows and delete caches.
