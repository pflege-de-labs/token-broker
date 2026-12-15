# 24. The broker refuses and removes installations outside the allowed orgs

- Status: proposed
- Date: 2026-12-15
- Amends: ADR 3 (GitHub calls the broker), ADR 6

## Context

The agent app is public (ADR 6), so any GitHub account can install it. GitHub has no list of
accounts that can install a public app, and no hook to refuse an installation before it happens.
A foreign installation gives the app access to that account's repositories. Only the broker holds
the app key, so the risk is that the broker mints tokens for them.

The broker checks the owner name in the request against `GITHUB_ORG`. Then it looks up the
installation with `GET /repos/{owner}/{name}/installation` and mints the token from it. The broker
does not check that this installation belongs to the same account. GitHub can redirect API calls
for a renamed or transferred repository. Nobody checked if this lookup follows a transfer to a
foreign account.

## Decision

- Refuse tokens: after the installation lookup, the broker checks the installation's account
  against `GITHUB_ORG`. If the account is not in the list, the broker refuses the token with 403.
- Remove installations: the broker serves `POST /webhook`. The agent app sends its webhook there.
  If the account of an installation is not in `GITHUB_ORG`, the broker calls
  `DELETE /app/installations/{id}` with the app JWT.
  - The broker acts only on the `installation` event with action `created`. If it acted on later
    events too, a typo in `GITHUB_ORG` removes real orgs at their next repository change. If the
    broker misses the event, the installation stays, but it gets no tokens.
  - GitHub sends this event to every app with an active webhook. The app subscribes to no
    events.
  - The broker rejects a delivery without a valid `X-Hub-Signature-256` and bodies over 1 MB.
    If `GITHUB_WEBHOOK_SECRET` is empty, the route does not exist, because an empty secret makes
    signatures easy to forge.
  - If the delete fails, the broker answers 502. GitHub does not send a failed delivery again by
    itself. An admin sends it again from the app's *Advanced* settings. A 404 counts as success.
- The webhook uses the public route of ADR 3 (chart value `actionsRoute.webhookPath`), with the
  same rate limit. ADR 21 plans the same endpoint for the co-author check.

## Alternatives

- Private app: only the owner account can install it. ADR 6 needs several orgs.
- Enterprise-owned app: installs only in orgs of one enterprise. This is a stronger control if
  all orgs of ADR 6 belong to one enterprise. Nobody checked this yet.
- Suspend instead of delete: the installation stays and its tokens stop working. A delete is
  simpler, and the broker refuses tokens anyway.
- Sweep all installations at startup, or act on every installation event: catches installations
  from before this change and missed events. But a typo in `GITHUB_ORG` uninstalls the app from
  every org. The token refusal already makes those installations harmless.

## Consequences

- A foreign installation exists until the broker processes the event, usually for seconds. The
  broker mints no tokens for it in that time.
- A delete cannot be undone. An org owner must install the app again and select the repositories
  again. Add an org to `GITHUB_ORG` and deploy the broker before the org installs the app.
- Foreign installations from before this change, or with a missed event, stay. They get no
  tokens. An org owner or the app owner removes them by hand.
- GitHub now calls the broker. The deployment must route `POST <webhookPath>` from the internet,
  and the app's webhook secret goes into the broker Secret as `webhook-secret`.
- An org rename changes the account login. Its installation stays, but gets no tokens until
  `GITHUB_ORG` lists the new name.
