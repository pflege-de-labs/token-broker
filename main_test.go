package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"go.opentelemetry.io/otel/metric/noop"
)

const testIssuer = "https://token.actions.githubusercontent.com"

var testKey = func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
}()

func signJWT(t *testing.T, claims map[string]any) string {
	t.Helper()
	enc := base64.RawURLEncoding
	body, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	input := enc.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + enc.EncodeToString(body)
	sum := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, testKey, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + enc.EncodeToString(sig)
}

func actionsToken(t *testing.T, repo, aud string) string {
	return actionsTokenWith(t, map[string]any{"repository": repo, "aud": aud, "sub": "repo:" + repo + ":ref:refs/heads/main"})
}

// actionsTokenWith signs an Actions token for acme/app, with claims overridden by overrides.
func actionsTokenWith(t *testing.T, overrides map[string]any) string {
	claims := map[string]any{
		"iss": testIssuer, "aud": "token-broker", "repository": "acme/app", "actor": "dev", "run_id": "7",
		"sub": "repo:acme/app:ref:refs/heads/main", "repository_id": "1431", "repository_owner_id": "9436",
		"iat": time.Now().Unix(), "exp": time.Now().Add(5 * time.Minute).Unix(),
	}
	for k, v := range overrides {
		claims[k] = v
	}
	return signJWT(t, claims)
}

// fakeTopics are the topics of acme/app on the fake GitHub; nil makes the lookup fail.
var fakeTopics = []string{"agent-token-broker"}

func newTestBroker(t *testing.T) (*broker, *map[string]any) {
	t.Helper()
	return newTestBrokerWith(t, func(*config) {})
}

// minted holds the last agent token request body sent to the fake GitHub; edit adjusts the config.
func newTestBrokerWith(t *testing.T, edit func(*config)) (*broker, *map[string]any) {
	t.Helper()
	var minted map[string]any
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		switch {
		case r.URL.Path == "/applications/login-client/token" && r.Method == http.MethodPost:
			id, secret, _ := r.BasicAuth()
			var in struct {
				AccessToken string `json:"access_token"`
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			users := map[string]string{"ghu_dev": "dev", "ghu_reader": "reader", "ghu_fresh": "dev", "ghu_noexp": "dev"}
			if id != "login-client" || secret != "s3cret" || users[in.AccessToken] == "" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			// ghu_dev was issued two hours ago (8h lifetime), the others a minute ago; ghu_noexp never expires.
			var expires any = time.Now().Add(8*time.Hour - time.Minute).UTC().Format(time.RFC3339)
			switch in.AccessToken {
			case "ghu_dev":
				expires = time.Now().Add(6 * time.Hour).UTC().Format(time.RFC3339)
			case "ghu_noexp":
				expires = nil
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"user": map[string]any{"login": users[in.AccessToken], "id": 1001}, "expires_at": expires})
		case r.URL.Path == "/repos/acme/app/installation" && strings.HasPrefix(auth, "Bearer "):
			_, _ = w.Write([]byte(`{"id":42}`))
		case r.URL.Path == "/app/installations/42/access_tokens" && r.Method == http.MethodPost:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if perms, _ := body["permissions"].(map[string]any); len(perms) == 1 {
				_, _ = w.Write([]byte(`{"token":"ghs_check"}`))
				return
			}
			minted = body
			// Like GitHub, grant what was requested.
			_ = json.NewEncoder(w).Encode(map[string]any{"token": "ghs_agent", "expires_at": "2026-01-01T00:00:00Z", "permissions": body["permissions"]})
		case r.URL.Path == "/repos/acme/app" && auth == "Bearer ghs_agent":
			if fakeTopics == nil {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"topics": fakeTopics})
		case strings.HasPrefix(r.URL.Path, "/repos/acme/app/collaborators/") && auth == "Bearer ghs_check":
			perm := map[string]string{"dev": "write", "reader": "read"}[strings.Split(r.URL.Path, "/")[5]]
			_, _ = w.Write([]byte(`{"permission":"` + perm + `"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(gh.Close)

	keys := &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&testKey.PublicKey}}
	actions := oidc.NewVerifier(testIssuer, keys, &oidc.Config{ClientID: "token-broker"})
	cfg := config{appID: "1", key: testKey, orgs: []string{"acme"}, apiURL: gh.URL, loginID: "login-client", loginSecret: "s3cret"}
	edit(&cfg)
	b, err := newBroker(cfg, actions, noop.NewMeterProvider().Meter(""))
	if err != nil {
		t.Fatal(err)
	}
	return b, &minted
}

func TestHandleToken(t *testing.T) {
	tests := []struct {
		name, bearer, repo string
		want               int
	}{
		{"developer issued", "ghu_dev", "acme/app", http.StatusOK},
		{"developer without push", "ghu_reader", "acme/app", http.StatusForbidden},
		{"foreign or invalid login token", "gho_other", "acme/app", http.StatusUnauthorized},
		{"missing token", "", "acme/app", http.StatusUnauthorized},
		{"app not installed", "ghu_dev", "acme/uninstalled", http.StatusForbidden},
		{"other org", "ghu_dev", "evil/app", http.StatusForbidden},
		{"path traversal", "ghu_dev", "acme/../app", http.StatusBadRequest},
		{"actions issued", actionsToken(t, "acme/app", "token-broker"), "acme/app", http.StatusOK},
		{"actions other repo", actionsToken(t, "acme/other", "token-broker"), "acme/app", http.StatusForbidden},
		{"actions wrong audience", actionsToken(t, "acme/app", "someone-else"), "acme/app", http.StatusUnauthorized},
		{"actions pull_request subject", actionsTokenWith(t, map[string]any{"sub": "repo:acme/app:pull_request"}), "acme/app", http.StatusOK},
		{"actions immutable subject", actionsTokenWith(t, map[string]any{"sub": "repo:acme@9436/app@1431:ref:refs/heads/main"}), "acme/app", http.StatusOK},
		{"actions subject other repo", actionsTokenWith(t, map[string]any{"sub": "repo:acme/other:ref:refs/heads/main"}), "acme/app", http.StatusForbidden},
		{"actions subject repo name prefix", actionsTokenWith(t, map[string]any{"sub": "repo:acme/app-fork:ref:refs/heads/main"}), "acme/app", http.StatusForbidden},
		{"actions immutable subject other repo ID", actionsTokenWith(t, map[string]any{"sub": "repo:acme@9436/app@9999:ref:refs/heads/main"}), "acme/app", http.StatusForbidden},
		{"actions missing subject", actionsTokenWith(t, map[string]any{"sub": ""}), "acme/app", http.StatusForbidden},
		{"actions forged signature", actionsToken(t, "acme/app", "token-broker") + "x", "acme/app", http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, minted := newTestBroker(t)
			req := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(`{"repo":"`+tt.repo+`"}`))
			if tt.bearer != "" {
				req.Header.Set("Authorization", "Bearer "+tt.bearer)
			}
			rec := httptest.NewRecorder()
			b.handleToken(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
			if tt.want != http.StatusOK {
				if *minted != nil {
					t.Errorf("agent token minted on denied request")
				}
				return
			}
			if !strings.Contains(rec.Body.String(), "ghs_agent") || !strings.Contains(rec.Body.String(), `"contents":"write"`) {
				t.Errorf("body missing token or granted permissions: %s", rec.Body)
			}
			repos, _ := (*minted)["repositories"].([]any)
			if len(repos) != 1 || repos[0] != "app" {
				t.Errorf("token not scoped to single repo: %v", (*minted)["repositories"])
			}
			if perms, _ := (*minted)["permissions"].(map[string]any); perms["workflows"] != nil || perms["contents"] != "write" {
				t.Errorf("unexpected permissions: %v", perms)
			}
		})
	}
}

func TestDriverAndCoAuthor(t *testing.T) {
	tests := []struct {
		name, bearer string
		topics       []string
		want         string
	}{
		{"developer", "ghu_dev", []string{"agent-token-broker"}, `"co_author":true,"developer":{"login":"dev","id":1001}`},
		{"opted out", "ghu_dev", []string{"agent-no-co-author"}, `"co_author":false,"developer":{"login":"dev","id":1001}`},
		{"topic lookup fails", "ghu_dev", nil, `"co_author":true,"developer":{"login":"dev","id":1001}`},
		{"actions actor", actionsTokenWith(t, map[string]any{"actor_id": "77"}), []string{}, `"co_author":true,"developer":{"login":"dev","id":77}`},
		{"actions without actor_id", actionsToken(t, "acme/app", "token-broker"), []string{}, `"co_author":true,"developer":null`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fakeTopics = tt.topics
			t.Cleanup(func() { fakeTopics = []string{"agent-token-broker"} })
			b, _ := newTestBroker(t)
			req := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(`{"repo":"acme/app"}`))
			req.Header.Set("Authorization", "Bearer "+tt.bearer)
			rec := httptest.NewRecorder()
			b.handleToken(rec, req)
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), tt.want) {
				t.Fatalf("status %d, body %s, want %s", rec.Code, rec.Body, tt.want)
			}
		})
	}
}

func TestHandleActionsToken(t *testing.T) {
	tests := []struct {
		name, bearer string
		want         int
	}{
		{"actions issued", actionsToken(t, "acme/app", "token-broker"), http.StatusOK},
		{"valid login token rejected", "ghu_dev", http.StatusUnauthorized},
		{"missing token", "", http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, minted := newTestBroker(t)
			req := httptest.NewRequest(http.MethodPost, "/token/actions", strings.NewReader(`{"repo":"acme/app"}`))
			if tt.bearer != "" {
				req.Header.Set("Authorization", "Bearer "+tt.bearer)
			}
			rec := httptest.NewRecorder()
			b.handleActionsToken(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
			if tt.want != http.StatusOK && *minted != nil {
				t.Errorf("agent token minted on denied request")
			}
		})
	}
}

// Clients (agent-token) read client_id from here; the name is a contract with devcontainer-features.
func TestHandleLoginApp(t *testing.T) {
	b, _ := newTestBroker(t)
	rec := httptest.NewRecorder()
	b.handleLoginApp(rec, httptest.NewRequest(http.MethodGet, "/login-app", nil))
	if got := strings.TrimSpace(rec.Body.String()); got != `{"client_id":"login-client"}` {
		t.Fatalf("body = %s", got)
	}
}

func TestMatchesAny(t *testing.T) {
	tests := []struct {
		patterns []string
		s        string
		want     bool
	}{
		{nil, "refs/heads/anything", true},
		{[]string{"refs/heads/main"}, "refs/heads/main", true},
		{[]string{"refs/heads/main"}, "refs/heads/main-old", false},
		{[]string{"refs/heads/*"}, "refs/heads/feat/x", true},
		{[]string{"refs/heads/*"}, "refs/pull/1/merge", false},
		{[]string{"acme/wf/.github/workflows/agent.yml@*"}, "acme/wf/.github/workflows/agent.yml@refs/heads/main", true},
		{[]string{"acme/wf/.github/workflows/agent.yml@*"}, "acme/wf/.github/workflows/agent.yml.evil@refs/heads/main", false},
		{[]string{"refs/heads/a.b"}, "refs/heads/aXb", false},
	}
	for _, tt := range tests {
		if got := matchesAny(tt.patterns, tt.s); got != tt.want {
			t.Errorf("matchesAny(%q, %q) = %v, want %v", tt.patterns, tt.s, got, tt.want)
		}
	}
}

func TestActionsAllowlists(t *testing.T) {
	const wf = "acme/wf/.github/workflows/agent.yml@refs/heads/main"
	tests := []struct {
		name                string
		refs, workflows     []string
		ref, jobWorkflowRef string
		want                int
	}{
		{"no lists", nil, nil, "refs/heads/feat", "acme/app/.github/workflows/x.yml@refs/heads/feat", http.StatusOK},
		{"ref allowed", []string{"refs/heads/main"}, nil, "refs/heads/main", wf, http.StatusOK},
		{"ref denied", []string{"refs/heads/main"}, nil, "refs/heads/feat", wf, http.StatusForbidden},
		{"workflow allowed", nil, []string{"acme/wf/.github/workflows/agent.yml@*"}, "refs/heads/feat", wf, http.StatusOK},
		{"workflow denied", nil, []string{"acme/wf/.github/workflows/agent.yml@*"}, "refs/heads/main", "acme/app/.github/workflows/own.yml@refs/heads/main", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, minted := newTestBroker(t)
			b.cfg.allowedRefs, b.cfg.allowedWorkflows = tt.refs, tt.workflows
			bearer := actionsTokenWith(t, map[string]any{"ref": tt.ref, "job_workflow_ref": tt.jobWorkflowRef})
			req := httptest.NewRequest(http.MethodPost, "/token/actions", strings.NewReader(`{"repo":"acme/app"}`))
			req.Header.Set("Authorization", "Bearer "+bearer)
			rec := httptest.NewRecorder()
			b.handleActionsToken(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
			if tt.want != http.StatusOK && *minted != nil {
				t.Errorf("agent token minted on denied request")
			}
		})
	}
}

func TestSplitList(t *testing.T) {
	got := splitList(" refs/heads/main, ,refs/tags/* ")
	if len(got) != 2 || got[0] != "refs/heads/main" || got[1] != "refs/tags/*" {
		t.Errorf("splitList = %q", got)
	}
}

func TestConfiguredPermissions(t *testing.T) {
	b, minted := newTestBrokerWith(t, func(c *config) { c.permissions = map[string]string{"contents": "write", "actions": "write"} })
	req := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(`{"repo":"acme/app"}`))
	req.Header.Set("Authorization", "Bearer ghu_dev")
	rec := httptest.NewRecorder()
	b.handleToken(rec, req)
	if perms, _ := (*minted)["permissions"].(map[string]any); rec.Code != http.StatusOK || len(perms) != 2 || perms["actions"] != "write" {
		t.Errorf("status %d, permissions %v", rec.Code, perms)
	}
}

func TestScopes(t *testing.T) {
	const wf = "acme/app/.github/workflows/agent.yml@refs/heads/main"
	actions := func(jobWorkflowRef string) string {
		return actionsTokenWith(t, map[string]any{"job_workflow_ref": jobWorkflowRef})
	}
	tests := []struct {
		name, bearer, scope string
		enabled, workflows  []string // AGENT_SCOPES, ACTIONS_SCOPE_WORKFLOWS
		want                int
		grants, absent      string // permission granted at write level, permission not granted
	}{
		{"no scope is default", "ghu_dev", "", []string{"workflows"}, nil, http.StatusOK, "contents", "workflows"},
		{"explicit default", "ghu_dev", "default", nil, nil, http.StatusOK, "contents", "actions"},
		{"workflows with fresh login", "ghu_fresh", "workflows", []string{"workflows"}, nil, http.StatusOK, "workflows", "actions"},
		{"workflows with old login", "ghu_dev", "workflows", []string{"workflows"}, nil, http.StatusForbidden, "", ""},
		{"workflows with non-expiring login", "ghu_noexp", "workflows", []string{"workflows"}, nil, http.StatusForbidden, "", ""},
		{"workflows without push access", "ghu_reader", "workflows", []string{"workflows"}, nil, http.StatusForbidden, "", ""},
		{"scope not enabled", "ghu_fresh", "workflows", nil, nil, http.StatusBadRequest, "", ""},
		{"actions scope removed", "ghu_fresh", "actions", []string{"workflows"}, nil, http.StatusBadRequest, "", ""},
		{"unknown scope", "ghu_fresh", "admin", []string{"workflows"}, nil, http.StatusBadRequest, "", ""},
		{"actions default scope", actions(wf), "", []string{"workflows"}, nil, http.StatusOK, "contents", "workflows"},
		{"actions scope without allowlist", actions(wf), "workflows", []string{"workflows"}, nil, http.StatusForbidden, "", ""},
		{"actions scope allowed workflow", actions(wf), "workflows", []string{"workflows"}, []string{"acme/app/.github/workflows/agent.yml@refs/heads/main"}, http.StatusOK, "workflows", "actions"},
		{"actions scope other workflow", actions("acme/app/.github/workflows/x.yml@refs/heads/feat"), "workflows", []string{"workflows"}, []string{wf}, http.StatusForbidden, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, minted := newTestBrokerWith(t, func(c *config) { c.scopes, c.scopeWorkflows = tt.enabled, tt.workflows })
			body := `{"repo":"acme/app"}`
			if tt.scope != "" {
				body = `{"repo":"acme/app","scope":"` + tt.scope + `"}`
			}
			req := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+tt.bearer)
			rec := httptest.NewRecorder()
			b.handleToken(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
			if tt.want != http.StatusOK {
				if *minted != nil {
					t.Errorf("agent token minted on denied request")
				}
				return
			}
			perms, _ := (*minted)["permissions"].(map[string]any)
			if perms[tt.grants] != "write" || perms[tt.absent] != nil || perms["contents"] != "write" {
				t.Errorf("permissions = %v, want %s:write without %s", perms, tt.grants, tt.absent)
			}
		})
	}
}

func TestStaleLoginHint(t *testing.T) {
	b, _ := newTestBrokerWith(t, func(c *config) { c.scopes = []string{"workflows"} })
	req := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(`{"repo":"acme/app","scope":"workflows"}`))
	req.Header.Set("Authorization", "Bearer ghu_dev")
	rec := httptest.NewRecorder()
	b.handleToken(rec, req)
	if !strings.Contains(rec.Body.String(), "agent-token --login") {
		t.Errorf("denial does not tell the user to log in again: %s", rec.Body)
	}
}

func TestScopeConfig(t *testing.T) {
	tests := []struct {
		name    string
		perms   map[string]string
		enabled []string
		ok      bool
	}{
		{"defaults with workflows", nil, []string{"workflows"}, true},
		{"unknown scope", nil, []string{"admin"}, false},
		{"actions scope removed", nil, []string{"actions"}, false},
		{"actions:write in default, workflows enabled", map[string]string{"contents": "write", "actions": "write"}, []string{"workflows"}, false},
		{"actions:write in default, no scopes", map[string]string{"contents": "write", "actions": "write"}, nil, true},
		{"actions:read in default, workflows enabled", map[string]string{"contents": "write", "actions": "read"}, []string{"workflows"}, true},
		{"workflows and actions:write in default", map[string]string{"workflows": "write", "actions": "write"}, nil, false},
		{"read-only CI set", map[string]string{"contents": "write", "pull_requests": "write", "issues": "write", "metadata": "read", "actions": "read", "checks": "read", "statuses": "read"}, []string{"workflows"}, true},
		{"checks:write", map[string]string{"contents": "write", "checks": "write"}, nil, false},
		{"statuses:write", map[string]string{"contents": "write", "statuses": "write"}, nil, false},
		{"metadata:write", map[string]string{"metadata": "write"}, nil, false},
		{"permission not on the list", map[string]string{"contents": "write", "administration": "read"}, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := config{permissions: tt.perms, scopes: tt.enabled}
			if _, err := newBroker(cfg, nil, noop.NewMeterProvider().Meter("")); (err == nil) != tt.ok {
				t.Errorf("newBroker error = %v, want ok %v", err, tt.ok)
			}
		})
	}
}

func TestParsePermissions(t *testing.T) {
	got, err := parsePermissions(" contents:write, actions:read ,")
	if err != nil || len(got) != 2 || got["contents"] != "write" || got["actions"] != "read" {
		t.Errorf("parsePermissions = %v, %v", got, err)
	}
	if got, err := parsePermissions(""); got != nil || err != nil {
		t.Errorf("empty: parsePermissions = %v, %v", got, err)
	}
	for _, bad := range []string{"contents", "contents:admin", "Contents:write", ":write"} {
		if _, err := parsePermissions(bad); err == nil {
			t.Errorf("parsePermissions(%q) accepted", bad)
		}
	}
}

func TestAllowedOrg(t *testing.T) {
	c := config{orgs: []string{"acme", "beta"}}
	for owner, want := range map[string]bool{"acme": true, "beta": true, "ACME": true, "Beta": true, "evil": false, "": false} {
		if got := c.allowedOrg(owner); got != want {
			t.Errorf("allowedOrg(%q) = %v, want %v", owner, got, want)
		}
	}
}
