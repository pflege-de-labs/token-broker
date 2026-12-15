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
- Value (JSON): `login`, `expires_at`, `via` (`device` or `actions`), `run_id` (Actions only).
  There is no `scope`, because ADR 23 removed scopes.
- `repo_id` comes from the `repositories` list that GitHub returns with the token. `user_id` is
  the login's ID, or `actor_id` of the Actions token. If either is missing, the broker refuses the
  token.
- Query for ADR 21: list the keys under `<repo_id>.>` and keep those issued from one hour before
  the window start (the longest token life) until now.
- The deployment creates the bucket, for example as a nack `KeyValue` resource. The broker binds
  to it and never creates, changes, purges or deletes it.
- The broker connects as a static NATS user with a password from a secret, in an account of its
  own. The user can only put, get and list keys of this bucket. The broker does not log in through
  an identity provider: an outage of that provider also stops token issuance.
- All broker replicas write to the same bucket. There is no leader.
- The broker binds to the bucket at start and does not start if it is missing. The client
  reconnects without limit. `/readyz` ignores NATS, so a NATS outage does not also take down
  `/webhook` and `/login-app`.
- The bucket has no backup. The 3 replicas cover the loss of one node. If the whole bucket is
  lost, the deployment creates it again, empty. The co-author check then fails for every PR whose
  window starts before the new bucket's creation time (ADR 21, step 5).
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
- A lost bucket blocks every PR whose window started before the loss. An organization or
  repository admin then merges each of these PRs through a ruleset bypass. The ruleset that
  requires the check must list that role as a bypass actor. To avoid this, a backup must hold
  every record up to the loss. A backup also keeps personal data beyond `max_age`.
- The broker log keeps a copy of every issued token, as before. It is an audit trail only: the
  check never reads it (see Alternatives).
- Logins and user IDs are personal data. The retention period must be documented for data
  protection.
- The bucket is also an audit trail of who used the agent on which repository.
