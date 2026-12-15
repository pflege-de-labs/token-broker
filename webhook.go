package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// GitHub caps deliveries at 25 MB; installation events stay far below this.
const maxWebhookBody = 1 << 20

// handleWebhook removes agent app installations on accounts outside GITHUB_ORG (ADR 24).
func (b *broker) handleWebhook(w http.ResponseWriter, r *http.Request) {
	outcome := "error"
	defer func() {
		b.webhooks.Add(r.Context(), 1, metric.WithAttributes(attribute.String("outcome", outcome)))
	}()
	body, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBody+1))
	if err != nil || len(body) > maxWebhookBody {
		outcome = "bad_request"
		http.Error(w, "body too large or unreadable", http.StatusRequestEntityTooLarge)
		return
	}
	if !validSignature(b.cfg.webhookSecret, body, r.Header.Get("X-Hub-Signature-256")) {
		outcome = "unauthenticated"
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}
	event := r.Header.Get("X-GitHub-Event")
	if event != "installation" {
		outcome = "ignored"
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var ev struct {
		Action       string `json:"action"`
		Installation struct {
			ID      int64 `json:"id"`
			Account struct {
				Login string `json:"login"`
			} `json:"account"`
		} `json:"installation"`
		Sender struct {
			Login string `json:"login"`
		} `json:"sender"`
	}
	if err := json.Unmarshal(body, &ev); err != nil || ev.Installation.ID == 0 {
		outcome = "bad_request"
		http.Error(w, "invalid installation event", http.StatusBadRequest)
		return
	}
	// Only new installations: with a typo in GITHUB_ORG, later events would remove real orgs too.
	if ev.Action != "created" || b.cfg.allowedOrg(ev.Installation.Account.Login) {
		outcome = "ignored"
		w.WriteHeader(http.StatusNoContent)
		return
	}
	log := []any{"installation_id", ev.Installation.ID, "account", ev.Installation.Account.Login, "sender", ev.Sender.Login}
	jwt, err := b.appJWT(time.Now())
	if err != nil {
		slog.Error("removing foreign installation failed", append(log, "err", err)...)
		http.Error(w, "signing app JWT failed", http.StatusInternalServerError)
		return
	}
	status, err := b.github(r.Context(), http.MethodDelete, fmt.Sprintf("/app/installations/%d", ev.Installation.ID), "Bearer "+jwt, nil, nil)
	// 404: already gone. Other failures return 5xx, so GitHub lists the delivery as failed for manual redelivery.
	if err != nil && status != http.StatusNotFound {
		slog.Error("removing foreign installation failed", append(log, "err", err)...)
		http.Error(w, "removing installation failed", http.StatusBadGateway)
		return
	}
	outcome = "removed"
	slog.Warn("removed installation outside allowed orgs", log...)
	w.WriteHeader(http.StatusNoContent)
}

// validSignature checks GitHub's X-Hub-Signature-256 (HMAC-SHA256 of the raw body).
func validSignature(secret, body []byte, header string) bool {
	hexSig, ok := strings.CutPrefix(header, "sha256=")
	sig, err := hex.DecodeString(hexSig)
	if !ok || err != nil || len(secret) == 0 {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return hmac.Equal(sig, mac.Sum(nil))
}
