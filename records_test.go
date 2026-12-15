package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/nats-io/nats.go/jetstream"
)

type fakeRecorder struct {
	records map[string]tokenRecord
	err     error
}

func (f *fakeRecorder) Create(_ context.Context, key string, value []byte, _ ...jetstream.KVCreateOpt) (uint64, error) {
	if f.err != nil {
		return 0, f.err
	}
	var rec tokenRecord
	if err := json.Unmarshal(value, &rec); err != nil {
		return 0, err
	}
	f.records[key] = rec
	return 1, nil
}

func TestOpenRecorder(t *testing.T) {
	t.Setenv("NATS_URL", "")
	if r, nc, err := openRecorder(context.Background()); r != nil || nc != nil || err != nil {
		t.Fatalf("without NATS_URL: %v %v %v", r, nc, err)
	}
	// A closed port: the broker must not start without its records.
	t.Setenv("NATS_URL", "nats://127.0.0.1:1")
	if _, _, err := openRecorder(context.Background()); err == nil {
		t.Fatal("started without NATS")
	}
}

func TestTokenRecords(t *testing.T) {
	key := regexp.MustCompile(`^1431\.\d{10}\.(\d+)\.[0-9a-f]{16}$`)
	tests := []struct {
		name, bearer string
		storeErr     error
		want         int
		user         string
		rec          tokenRecord
	}{
		{"developer", "ghu_dev", nil, http.StatusOK, "1001", tokenRecord{Login: "dev", ExpiresAt: "2026-01-01T00:00:00Z", Via: "device"}},
		{"actions", actionsTokenWith(t, map[string]any{"actor_id": "77"}), nil, http.StatusOK, "77", tokenRecord{Login: "dev", ExpiresAt: "2026-01-01T00:00:00Z", Via: "actions", RunID: "7"}},
		{"actions without actor_id", actionsToken(t, "acme/app", "token-broker"), nil, http.StatusForbidden, "", tokenRecord{}},
		{"store down", "ghu_dev", errors.New("nats: timeout"), http.StatusServiceUnavailable, "", tokenRecord{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newTestBroker(t)
			store := &fakeRecorder{records: map[string]tokenRecord{}, err: tt.storeErr}
			b.records = store
			req := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(`{"repo":"acme/app"}`))
			req.Header.Set("Authorization", "Bearer "+tt.bearer)
			rec := httptest.NewRecorder()
			b.handleToken(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
			if tt.want != http.StatusOK {
				if strings.Contains(rec.Body.String(), "ghs_agent") || len(store.records) != 0 {
					t.Fatalf("token returned or recorded on failure: %s %v", rec.Body, store.records)
				}
				return
			}
			if len(store.records) != 1 {
				t.Fatalf("want one record, got %v", store.records)
			}
			for k, got := range store.records {
				if m := key.FindStringSubmatch(k); m == nil || m[1] != tt.user {
					t.Errorf("key %q, want repo 1431 and user %s", k, tt.user)
				}
				if got != tt.rec {
					t.Errorf("record = %+v, want %+v", got, tt.rec)
				}
			}
		})
	}
}
