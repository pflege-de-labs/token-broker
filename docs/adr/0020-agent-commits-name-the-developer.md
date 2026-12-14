# 20. Agent commits name the developer as co-author

- Status: accepted
- Date: 2026-12-14
- Amends: ADR 4

## Context

ADR 4 keeps the agent's own approvals from counting. It does not cover the developer who drives
the agent. The app authors the PR and its commits, so GitHub treats that developer as an
independent reviewer. If they are a code owner, they can approve the change they asked for.
Nothing in GitHub records which developer was behind an agent commit.

## Decision

The broker returns the driver with every token: `developer: {login, id}` and
`co_author: true|false`. The driver is the login app user, or the workflow's `actor` and
`actor_id` for Actions tokens. The topic `agent-no-co-author` (set by github-ops) makes
`co_author` false. Otherwise, and after a failed topic lookup, `co_author` is true.

`agent-token --trailer org/repo` prints `Co-authored-by: <login> <id+login@users.noreply.github.com>`
from that response (cached with the token), or nothing. `agent-commit` appends it with
`git interpret-trailers --no-divider --if-exists addIfDifferent`, so an identical trailer is not
repeated. A broker without these fields gives no trailer and no error.

## Alternatives

- **Dedicated trailer (`Agent-Driver:`):** unambiguous, but GitHub shows nothing. Also, pair
  partners named as co-authors must not approve either.
- **Client asks `GET /user` itself:** works for developers only, and the per-repo switch needs a
  second source.
- **Switch as an Actions variable (ADR 8):** read on the host with `gh`. Containers, host
  installs and Actions each need their own wiring.

## Consequences

- GitHub shows the developer as co-author. Squash merges keep the trailer on the base branch.
- Each token costs one more API call (`GET /repos/{owner}/{repo}` for the topics).
- The trailer is a record, not a control. The client runs on the developer's machine, and anyone
  with an agent token can create commits without it. ADR 21 adds the check that relies on it.
- Anyone can name a colleague as co-author and so block that colleague's approval. This blocks
  merges but grants nothing.
