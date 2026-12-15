package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// tokenRecord is the value stored for every issued token (ADR 22).
type tokenRecord struct {
	Login     string `json:"login"`
	ExpiresAt string `json:"expires_at"`
	Via       string `json:"via"`
	RunID     string `json:"run_id,omitempty"`
}

// recorder stores token records; jetstream.KeyValue satisfies it.
type recorder interface {
	Create(ctx context.Context, key string, value []byte, opts ...jetstream.KVCreateOpt) (uint64, error)
}

// recordKey is <repo_id>.<issued_unix>.<user_id>.<nonce>, so the co-author check can list by repo_id (ADR 22).
func recordKey(repoID, userID int64, issued time.Time) string {
	nonce := make([]byte, 8)
	_, _ = rand.Read(nonce) // never fails since Go 1.24
	return fmt.Sprintf("%d.%d.%d.%s", repoID, issued.Unix(), userID, hex.EncodeToString(nonce))
}

// openRecorder binds to the existing bucket; it returns nil when NATS_URL is unset.
func openRecorder(ctx context.Context) (recorder, *nats.Conn, error) {
	url := os.Getenv("NATS_URL")
	if url == "" {
		return nil, nil, nil
	}
	// Reconnect forever: the default gives up after about two minutes and the broker would refuse tokens until restart.
	nc, err := nats.Connect(url, nats.Name("token-broker"), nats.UserInfo(os.Getenv("NATS_USER"), os.Getenv("NATS_PASSWORD")), nats.MaxReconnects(-1))
	if err != nil {
		return nil, nil, fmt.Errorf("connecting to NATS: %w", err)
	}
	js, err := jetstream.New(nc)
	if err != nil {
		nc.Close()
		return nil, nil, err
	}
	bucket := envOr("NATS_BUCKET", "agent-tokens")
	// The deployment creates the bucket; the broker never creates or changes it (ADR 22).
	kv, err := js.KeyValue(ctx, bucket)
	if err != nil {
		nc.Close()
		return nil, nil, fmt.Errorf("binding to bucket %s: %w", bucket, err)
	}
	return kv, nc, nil
}
