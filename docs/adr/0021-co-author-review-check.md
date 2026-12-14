# 21. Broker checks that co-authors do not approve

- Status: proposed
- Date: 2026-12-14
- Amends: ADR 2 (the broker receives webhooks), ADR 4

## Context

ADR 20 names the developer behind each agent commit, but GitHub still counts their approval. A
repository that turns off the code owner review of `agent-review` (github-ops
`agent.require_code_owner_review: false`) also counts the agent's own approval. Only a required
check can enforce who can approve. A check run by a workflow in the repository can be forged by
any writer: a PR can add a workflow that posts the same status with `GITHUB_TOKEN`.

## Decision

A third GitHub App, the review app, reports the check. Its key lives only in the broker:

- Permissions: Checks read and write, Pull requests read, Metadata read. Webhook active, events
  `pull_request` and `pull_request_review`, with a webhook secret.
- github-ops installs it where `agent.co_author_check` is true and requires the check
  `agent-co-author` with the review app's ID as `integration_id` in the `agent-review` ruleset, so
  extra `agent.branches` and repos without `protect-default-branch` are covered.
- The broker serves `POST /webhook` on the public route (like `POST /token/actions`, ADR 3). It
  rejects requests without a valid `X-Hub-Signature-256` and bodies over 1 MB.

The broker reacts to PR events (opened, synchronize, reopened, ready_for_review) and review events
(submitted, edited, dismissed). It evaluates the PR from the API and posts the check run on the
head commit:

1. List the PR's commits. The API returns at most 250. If the list is truncated, fail.
2. Excluded are the PR author, every commit author and committer, and every `Co-authored-by`
   whose address is a GitHub noreply address, matched by the numeric ID.
3. If a commit by the agent app has no human noreply co-author (trailer stripped), fail.
4. If at least one user approved the head commit as their latest review, is not excluded, is not
   a bot, and has write access, pass. Otherwise fail.

The evaluation is stateless and idempotent, so redelivered or replayed events change nothing.

## Alternatives

- **Workflow in each repository:** forgeable by any writer, and needs a human to commit it,
  because agent tokens cannot change workflows.
- **Org ruleset with a required workflow:** required workflows do not run on review events. An
  approval does not update the check.
- **Checks write for the agent app:** developer tokens leave it out. But then one app key mints
  both the agent's tokens and the check that judges the agent.

## Consequences

- The broker needs a public webhook route, a webhook secret, and the review app's key. A broker
  outage blocks merges in opted-in repositories until the next event, or until someone posts a
  review or pushes again.
- Order of rollout: create the app, deploy the broker, then enable the check in github-ops. A
  required check that nothing reports blocks every merge.
- Gap left open: a driver who bypasses `agent-commit` can name a colleague instead of themselves
  and then approve. Closing it needs a broker record of which logins received tokens for which
  repository and when, which the stateless broker does not keep.
