# 21. Broker checks that drivers and co-authors do not approve

- Status: proposed
- Date: 2026-12-14
- Amends: ADR 2 (the broker receives webhooks), ADR 3, ADR 4, ADR 13 (allowlist)

## Context

ADR 20 names the developer behind each agent commit, but GitHub still counts their approval. A
repository that turns off the code owner review of `agent-review` (github-ops
`agent.require_code_owner_review: false`) also counts the agent's own approval. Only a required
check can enforce who can approve. A check run by a workflow in the repository can be forged by
any writer: a PR can add a workflow that posts the same status with `GITHUB_TOKEN`.

## Decision

The broker runs the check and posts it as the agent app. No other app is needed:

- The agent app gets Checks read and write, and a webhook with the events `pull_request` and
  `pull_request_review` and a webhook secret.
- Agent tokens never get Checks write or Statuses write. A token with either one can post a
  passing check, because GitHub accepts a required check from any token of the app with that
  `integration_id`. The broker has a hard-coded allowlist of the permissions an agent token can
  get, each with its highest level. `AGENT_PERMISSIONS` and scopes can only choose from that list.
  If the configuration asks for more, the broker refuses to start. The list: contents,
  pull_requests and issues up to write. metadata, actions, checks and statuses up to read.
  Workflows is not on it (ADR 23). A new permission needs a code change in this repository.
- github-ops sets the topic `agent-co-author-check` where `agent.co_author_check` is true. The
  broker evaluates PRs only in repositories with that topic. github-ops also requires the check
  `agent-co-author` in the `agent-review` ruleset, with the agent app's ID as `integration_id`.
  So extra `agent.branches` and repos without `protect-default-branch` are covered.
- The broker serves `POST /webhook` on the existing public hostname, next to
  `POST /token/actions` (ADR 3), with the same rate limit. It rejects requests without a valid
  `X-Hub-Signature-256` and bodies over 1 MB.

The broker reacts to PR events (opened, synchronize, reopened, ready_for_review) and review events
(submitted, edited, dismissed). It evaluates the PR from the API and the token record (ADR 22),
and posts the check run on the head commit:

1. List the PR's commits. The API returns at most 250. If the list is truncated, fail.
2. The window starts at the earlier of the PR's creation and its oldest commit date, and ends now.
3. Excluded are:
   - the PR author, and every commit author and committer.
   - every `Co-authored-by` with a GitHub noreply address, matched by the numeric ID.
   - every login that received a token for this repository (by `repo_id`) that was valid at some
     point in the window.
4. If the PR has commits by the agent app but no token record in the window, fail.
5. If the window starts before the bucket was created (ADR 22), fail. Records from that time can
   be missing, so step 3 can miss a driver.
6. If at least one user approved the head commit as their latest review, is not excluded, is not
   a bot, and has write access, pass. Otherwise fail.

The evaluation reads only current state, so redelivered or replayed events change nothing.

## Alternatives

- **Workflow in each repository:** forgeable by any writer, and needs a human to commit it,
  because agent tokens cannot change workflows.
- **Org ruleset with a required workflow:** required workflows do not run on review events. An
  approval does not update the check.
- **Separate review app:** its key also lives in the broker. An attacker who takes over the
  broker gets both keys. The app protects only against a configuration that gives agent tokens Checks
  write, and the allowlist covers that case. It costs a third app, key and installation.
- **Trailer only:** the client adds it, so the driver can remove it or name a colleague.

## Consequences

- The token record closes the gap of the trailer. A driver who removes the trailer or names a
  colleague is still excluded.
- The exclusion is broad. Everyone who used the agent on the repository while the PR was open
  cannot approve it. Busy repositories need reviewers who did not use the agent in that time. A
  later refinement can narrow the window to the agent's pushes, from the repository activity API.
- A backdated commit date widens the window and excludes more people. Pushed commits (Git
  protocol or Git data API) carry a date from the client. A forward-dated commit can move the
  window start after the driver's token expired. Rule 4 catches this, unless someone else held a
  token in the window. Push times from the activity API close this gap too.
- A broker outage blocks merges in opted-in repositories until the next event, or until someone
  posts a review or pushes again.
- Agent tokens no longer get `actions: write`, which ADR 19 still allowed without the
  `workflows` scope. The "never both" check of ADR 16 and ADR 19 is gone, because the allowlist
  covers it.
- The allowlist applies now, before the check exists. Unlike ADR 13, a deployment can no longer
  widen agent tokens beyond the list without a code review in this repository.
- The check shows the agent app as its author. Its API calls count against the rate limit of the
  agent app's installation, together with the agent tokens.
- Every installation of the agent app must accept the new Checks write permission. Until then,
  the broker cannot post the check in that installation's repositories.
- Order of rollout: add Checks write and the webhook to the agent app, create the `agent-tokens`
  bucket, deploy the broker, then enable the check in github-ops. A required check that nothing
  reports blocks every merge.
