# 22. Broker records issued tokens

- Status: proposed
- Date: 2026-12-14
- Amends: ADR 2 (the broker keeps state)

## Context

The co-author check (ADR 21) must know who drove the agent. The `Co-authored-by` trailer (ADR 20)
comes from the client, so the driver can remove it or name a colleague. Only the broker knows for
certain which login received a token for which repository and when. Today it writes that to the
log only. Logs are not a reliable source for a merge decision.

## Decision

The broker writes every issued token to a NATS JetStream key-value bucket before it returns the
token. If the write fails, the broker refuses the token with HTTP 503. An unrecorded token is a
blind spot for the check.

- Bucket `agent-tokens`: file storage, 3 replicas, so JetStream acknowledges a write only after a
  quorum stored it. The bucket's `max_age` is the retention (default 400 days). It must be longer
  than the oldest open PR in an opted-in repository.
- Key: `<repo_id>.<issued_unix>.<user_id>.<nonce>`. A rename keeps `repo_id`, so records survive
  it. The random nonce keeps two tokens in the same second apart. The broker creates keys and
  never updates them.
- Value (JSON): `login`, `expires_at`, `via` (`device` or `actions`), `scope`, `run_id` (Actions
  only).
- Query for ADR 21: list the keys under `<repo_id>.>` and keep those issued from one hour before
  the window start (the longest token life) until now.
- The broker's NATS credentials allow only this bucket. All replicas write to the same bucket.
  There is no leader.
- Without NATS configuration, the broker issues tokens as before, and the co-author check reports
  failure.

## Alternatives

- **Postgres (CloudNativePG):** SQL for audit questions, but one more database to run, back up
  and migrate. The check needs one prefix query only.
- **Redis or KeyDB:** asynchronous replication can lose an acknowledged record on failover.
- **SQLite on a volume:** works only with one replica.
- **Logs (Loki):** retention and completeness are not guaranteed, and a query language is a weak
  interface for a merge decision.

## Consequences

- A NATS outage stops token issuance. This is deliberate: the alternative is unrecorded tokens.
- Audit questions need the `nats` CLI or an export, because there is no SQL.
- The deployment must back up the bucket, or accept that a lost bucket fails the check for PRs
  opened before the loss.
- Logins and user IDs are personal data. The retention period must be documented for data
  protection.
- The bucket is also an audit trail of who used the agent on which repository.
