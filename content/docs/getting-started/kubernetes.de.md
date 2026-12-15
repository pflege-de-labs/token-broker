---
title: Kubernetes
weight: 6
---

Deploye den Broker mit dem Helm-Chart. Lege zuerst die beiden GitHub-Apps an, wie unter
[GitHub-Apps einrichten](../../guides/github-apps/) beschrieben.

Das Image ist `ghcr.io/pflege-de-labs/token-broker`. Das Chart liegt unter
`oci://ghcr.io/pflege-de-labs/charts/token-broker`. Das Chart hat keine
deployment-spezifischen Defaults.

## 1. Secret anlegen {#1-create-the-secret}

```sh
kubectl create secret generic token-broker-credentials \
  --from-file=private-key.pem=<agent-app>.private-key.pem \
  --from-literal=login-client-secret="$LOGIN_CLIENT_SECRET"
```

## 2. Values schreiben {#2-write-the-values}

```yaml
existingSecret: token-broker-credentials
config:
  appId: "<agent app ID>"
  org: my-org
  loginClientId: "<login app client ID>"
```

`config.org` ist eine kommagetrennte Liste. Nur Repositories dieser Organisationen bekommen Tokens.

## 3. Installieren {#3-install}

```sh
helm install token-broker oci://ghcr.io/pflege-de-labs/charts/token-broker \
  --namespace token-broker --create-namespace -f values.yaml
```

## 4. Erreichbar machen {#4-expose-it}

Entwickler und Runner mit Zugang zum internen Netz erreichen den Broker über `ingress` oder
`httpRoute`. Halte diese Route intern. Die Client-ID des Device Flows ist öffentlich, ein
erreichbarer Broker lädt daher zu Phishing ein. Workflows auf GitHub-gehosteten Runnern brauchen
die öffentliche `actionsRoute`, die nur `POST` auf einem Pfad an `/token/actions` weiterleitet
([Details](../../guides/actions/)).

Der Broker braucht ausgehenden Zugriff nur auf `api.github.com`,
`token.actions.githubusercontent.com` und, mit Token-Einträgen (`config.nats.url`), den NATS-Server. GitHub ruft ihn nie auf. Betreibe ihn hinter TLS.

Prüfe ihn mit `GET /healthz` und `GET /readyz`. `/readyz` gelingt, wenn GitHub den App-Schlüssel
akzeptiert. Siehe [Helm-Values](../../reference/helm-values/) und
[Broker-Konfiguration](../../reference/broker-config/).
