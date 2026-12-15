#!/usr/bin/env bash
# Asserts what the chart renders; rendering alone proves only that it is not broken.
set -euo pipefail

chart=${1:-charts/token-broker}
fail() { echo "::error::$1"; exit 1; }

default=$(helm template token-broker "$chart" --values "$chart/ci/default-values.yaml")

# The image default must track this repository.
echo "$default" | grep -q '"ghcr.io/pflege-de-labs/token-broker:' \
  || fail "image default does not point at ghcr.io/pflege-de-labs/token-broker"

# The pod holds the app key; it must not also hold a Kubernetes API token or a writable root.
echo "$default" | grep -q "automountServiceAccountToken: false" \
  || fail "service account token is automounted"
echo "$default" | grep -q "readOnlyRootFilesystem: true" \
  || fail "root filesystem is writable"
echo "$default" | grep -q "runAsNonRoot: true" \
  || fail "pod may run as root"
# Without it the non-root process cannot read the root-owned key file and crash-loops.
echo "$default" | grep -q "fsGroup: 65532" \
  || fail "fsGroup missing, the key file is unreadable for uid 65532"

# The key path the binary reads must be the file the volume projects.
echo "$default" | grep -q "value: /etc/token-broker/private-key.pem" \
  || fail "GITHUB_APP_PRIVATE_KEY_FILE does not point at the mounted key"
echo "$default" | grep -q "path: private-key.pem" \
  || fail "private key is not projected into the volume"

# An out-of-band Secret must suppress the chart's own and be the one referenced.
existing=$(helm template token-broker "$chart" --values "$chart/ci/existing-secret-values.yaml")
if echo "$existing" | grep -q "^kind: Secret$"; then
  fail "chart rendered its own Secret despite existingSecret"
fi
[ "$(echo "$existing" | grep -c "token-broker-credentials")" -eq 2 ] \
  || fail "existingSecret is not used for both the key volume and the client secret"

# extraObjects render, and through tpl, so they can follow the release namespace.
extra=$(helm template token-broker "$chart" --namespace ai --values "$chart/ci/extra-objects-values.yaml")
echo "$extra" | grep -q "^kind: SealedSecret$" \
  || fail "extraObjects are not rendered"
echo "$extra" | grep -A4 "^kind: SealedSecret$" | grep -qE "namespace: '?ai'?$" \
  || fail "extraObjects are not run through tpl"

# The public route must expose exactly POST <path> -> /token/actions, nothing else.
actions=$(helm template token-broker "$chart" --values "$chart/ci/actions-route-values.yaml" \
  --show-only templates/httproute-actions.yaml)
[ "$(echo "$actions" | grep -c "value: ")" -eq 1 ] \
  || fail "public route matches more than one path"
echo "$actions" | grep -q 'value: "/broker/token/actions"' \
  || fail "public route does not match the configured path"
echo "$actions" | grep -q "method: POST" \
  || fail "public route is not restricted to POST"
echo "$actions" | grep -q "replaceFullPath: /token/actions" \
  || fail "public route does not rewrite to the Actions-only endpoint"
if helm template token-broker "$chart" --values "$chart/ci/default-values.yaml" \
     --set actionsRoute.enabled=true >/dev/null 2>&1; then
  fail "public route renders without parentRefs"
fi

# The webhook stays off by default, so an existingSecret without webhook-secret keeps working.
if echo "$default" | grep -q "GITHUB_WEBHOOK_SECRET\|webhook-secret\|/webhook"; then
  fail "webhook enabled without being configured"
fi
webhook=$(helm template token-broker "$chart" --values "$chart/ci/webhook-values.yaml")
echo "$webhook" | grep -A4 "name: GITHUB_WEBHOOK_SECRET" | grep -q "key: webhook-secret" \
  || fail "GITHUB_WEBHOOK_SECRET does not come from the webhook-secret key"
echo "$webhook" | grep -q "^  webhook-secret: " \
  || fail "chart-managed Secret has no webhook-secret"
route=$(helm template token-broker "$chart" --values "$chart/ci/webhook-values.yaml" \
  --show-only templates/httproute-actions.yaml)
[ "$(echo "$route" | grep -c "value: ")" -eq 2 ] && [ "$(echo "$route" | grep -c "method: POST")" -eq 2 ] \
  || fail "public route with webhook must match exactly two POST paths"
echo "$route" | grep -A1 'value: "/broker/webhook"' | grep -q "method: POST" \
  || fail "public route does not match the configured webhook path"
echo "$route" | grep -q "replaceFullPath: /webhook" \
  || fail "public route does not rewrite the webhook path to /webhook"
if helm template token-broker "$chart" --values "$chart/ci/webhook-values.yaml" \
     --set secret.webhookSecret= >/dev/null 2>&1; then
  fail "chart renders the webhook without a secret"
fi
[ "$(helm template token-broker "$chart" --values "$chart/ci/existing-secret-values.yaml" \
     --set webhook.enabled=true | grep -c "token-broker-credentials")" -eq 3 ] \
  || fail "existingSecret is not used for the webhook secret"

# Actions allowlists stay off by default and reach the broker as comma-separated env vars.
if echo "$default" | grep -q "ACTIONS_ALLOWED_"; then
  fail "Actions allowlists set without being configured"
fi
lists=$(helm template token-broker "$chart" --values "$chart/ci/default-values.yaml" \
  --set 'config.actionsOidc.allowedRefs={refs/heads/main,refs/tags/*}' \
  --set 'config.actionsOidc.allowedWorkflows={acme/wf/.github/workflows/agent.yml@*}')
echo "$lists" | grep -A1 "name: ACTIONS_ALLOWED_REFS" | grep -q 'value: "refs/heads/main,refs/tags/\*"' \
  || fail "allowedRefs not rendered as ACTIONS_ALLOWED_REFS"
echo "$lists" | grep -A1 "name: ACTIONS_ALLOWED_WORKFLOWS" | grep -q 'value: "acme/wf/.github/workflows/agent.yml@\*"' \
  || fail "allowedWorkflows not rendered as ACTIONS_ALLOWED_WORKFLOWS"

# Agent permissions stay at the broker defaults unless configured, rendered as name:level pairs.
if echo "$default" | grep -q "AGENT_PERMISSIONS"; then
  fail "AGENT_PERMISSIONS set without being configured"
fi
helm template token-broker "$chart" --values "$chart/ci/default-values.yaml" \
  --set config.agentPermissions.contents=write --set config.agentPermissions.actions=read \
  | grep -A1 "name: AGENT_PERMISSIONS" | grep -q 'value: "actions:read,contents:write"' \
  || fail "agentPermissions not rendered as AGENT_PERMISSIONS"

# Scopes are removed (ADR 23): leftover values must fail the render, not be dropped silently.
if echo "$default" | grep -q "AGENT_SCOPES\|ACTIONS_SCOPE_WORKFLOWS"; then
  fail "removed scope variables rendered"
fi
for set in 'config.scopes={workflows}' 'config.actionsOidc.scopeWorkflows={acme/app/.github/workflows/release.yml@refs/heads/main}'; do
  helm template token-broker "$chart" --values "$chart/ci/default-values.yaml" --set "$set" >/dev/null 2>&1 \
    && fail "leftover $set rendered"
done

# Missing credentials must fail the render, not deploy a broker that crashes on start.
if helm template token-broker "$chart" >/dev/null 2>&1; then
  fail "chart renders without required config"
fi
if helm template token-broker "$chart" --values "$chart/ci/default-values.yaml" \
     --set secret.privateKey= >/dev/null 2>&1; then
  fail "chart renders without a private key"
fi

# Token records (ADR 22): the password comes from the Secret, and records stay off by default.
nats=$(helm template token-broker "$chart" --values "$chart/ci/nats-values.yaml")
echo "$nats" | grep -A4 "name: NATS_PASSWORD" | grep -q "key: nats-password" \
  || fail "NATS_PASSWORD does not come from the Secret key nats-password"
echo "$nats" | grep -q "nats-password:" || fail "chart-managed Secret lacks nats-password"
echo "$default" | grep -q "NATS_" && fail "default render enables token records"
if helm template token-broker "$chart" --values "$chart/ci/nats-values.yaml" \
     --set secret.natsPassword= >/dev/null 2>&1; then
  fail "chart renders token records without a NATS password"
fi

echo "chart render assertions passed"
