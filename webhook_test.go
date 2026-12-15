package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func sign(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestHandleWebhook(t *testing.T) {
	const secret = "whsec"
	install := func(action, account string) string {
		return `{"action":"` + action + `","installation":{"id":77,"account":{"login":"` + account + `"}},"sender":{"login":"someone"}}`
	}
	tests := []struct {
		name, event, body, signature string
		deleteStatus                 int
		want                         int
		wantDelete                   bool
	}{
		{"foreign install removed", "installation", install("created", "evil"), "", 202, http.StatusNoContent, true},
		{"foreign repos added ignored", "installation_repositories", install("added", "evil"), "", 202, http.StatusNoContent, false},
		{"foreign unsuspend ignored", "installation", install("unsuspend", "evil"), "", 202, http.StatusNoContent, false},
		{"already gone", "installation", install("created", "evil"), "", 404, http.StatusNoContent, true},
		{"delete fails, redeliver", "installation", install("created", "evil"), "", 500, http.StatusBadGateway, true},
		{"allowed org kept", "installation", install("created", "ACME"), "", 202, http.StatusNoContent, false},
		{"deleted event ignored", "installation", install("deleted", "evil"), "", 202, http.StatusNoContent, false},
		{"other event ignored", "ping", `{"zen":"hi"}`, "", 202, http.StatusNoContent, false},
		{"bad signature", "installation", install("created", "evil"), sign("wrong", install("created", "evil")), 202, http.StatusUnauthorized, false},
		{"missing signature", "installation", install("created", "evil"), "none", 202, http.StatusUnauthorized, false},
		{"no installation", "installation", `{"action":"created"}`, "", 202, http.StatusBadRequest, false},
		{"too large", "installation", strings.Repeat("x", maxWebhookBody+1), "", 202, http.StatusRequestEntityTooLarge, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			deleted := false
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodDelete && r.URL.Path == "/app/installations/77" && strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
					deleted = true
					w.WriteHeader(tt.deleteStatus)
					return
				}
				w.WriteHeader(http.StatusNotFound)
			}))
			t.Cleanup(api.Close)
			b, _ := newTestBrokerWith(t, func(c *config) { c.apiURL = api.URL; c.webhookSecret = []byte(secret) })

			req := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(tt.body))
			req.Header.Set("X-GitHub-Event", tt.event)
			switch tt.signature {
			case "":
				req.Header.Set("X-Hub-Signature-256", sign(secret, tt.body))
			case "none":
			default:
				req.Header.Set("X-Hub-Signature-256", tt.signature)
			}
			rec := httptest.NewRecorder()
			b.handleWebhook(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
			if deleted != tt.wantDelete {
				t.Errorf("deleted = %v, want %v", deleted, tt.wantDelete)
			}
		})
	}
}

func TestValidSignature(t *testing.T) {
	body := []byte(`{}`)
	if !validSignature([]byte("s"), body, sign("s", `{}`)) {
		t.Error("valid signature rejected")
	}
	// An empty secret must never verify, even against a signature made with it.
	if validSignature(nil, body, sign("", `{}`)) {
		t.Error("empty secret accepted a signature")
	}
	if validSignature([]byte("s"), body, strings.TrimPrefix(sign("s", `{}`), "sha256=")) {
		t.Error("signature without sha256= prefix accepted")
	}
}
