// Command token-broker exchanges a developer login (GitHub App device flow) or a
// GitHub Actions OIDC token for a short-lived, single-repo agent token.
package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
)

// Default agent token permissions; AGENT_PERMISSIONS replaces them. Tokens never exceed these, whatever the app is granted.
var agentPermissions = map[string]string{
	"contents":      "write",
	"pull_requests": "write",
	"issues":        "write",
	"metadata":      "read",
}

// The only permissions an agent token may get, with their highest level; config cannot widen it (ADR 21).
var agentPermissionAllowlist = map[string]string{
	"contents":      "write",
	"pull_requests": "write",
	"issues":        "write",
	"metadata":      "read",
	"actions":       "write",
	"workflows":     "write",
	"checks":        "read", // write would let agents post the co-author check
	"statuses":      "read", // a status from the agent app also satisfies that check
}

// Opt-in scopes (AGENT_SCOPES): the default set plus one permission each (ADR 16, ADR 19).
var scopeExtras = map[string][2]string{
	"workflows": {"workflows", "write"},
}

// An elevated scope needs a login at most this old, so a human approved it moments ago.
const stepUpWindow = 10 * time.Minute

// shortcut: assumes GitHub's fixed 8h user-token lifetime; revisit if check-token exposes a per-token issue time.
const userTokenLifetime = 8 * time.Hour

// Set by the image build via -ldflags.
var version = "dev"

// Guards the path segments we splice into GitHub API URLs.
var namePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

var permissionName = regexp.MustCompile(`^[a-z_]+$`)

type config struct {
	appID       string
	key         *rsa.PrivateKey
	orgs        []string // GITHUB_ORG, comma-separated
	apiURL      string
	loginID     string // client ID of the low-privilege login app
	loginSecret string
	// Optional Actions allowlists (globs, `*` spans `/`); empty allows any ref or workflow.
	allowedRefs      []string
	allowedWorkflows []string
	permissions      map[string]string // agent token permissions; nil uses agentPermissions
	scopes           []string          // AGENT_SCOPES: enabled names from scopeExtras
	scopeWorkflows   []string          // ACTIONS_SCOPE_WORKFLOWS: job_workflow_ref globs that may request a scope; empty allows none
}

type broker struct {
	cfg      config
	profiles map[string]map[string]string // scope name → token permissions
	client   *http.Client
	actions  *oidc.IDTokenVerifier
	requests metric.Int64Counter
	latency  metric.Float64Histogram
}

// Claims we use from GitHub Actions OIDC tokens.
type actionsClaims struct {
	Subject           string `json:"sub"`
	Repository        string `json:"repository"`
	RepositoryID      string `json:"repository_id"`
	RepositoryOwnerID string `json:"repository_owner_id"`
	Actor             string `json:"actor"`
	ActorID           string `json:"actor_id"`
	Ref               string `json:"ref"`
	JobWorkflowRef    string `json:"job_workflow_ref"`
	RunID             string `json:"run_id"`
}

func main() {
	if err := run(); err != nil {
		slog.Error("token-broker failed", "err", err)
		os.Exit(1)
	}
}

func run() error {
	key, err := loadKey(os.Getenv("GITHUB_APP_PRIVATE_KEY_FILE"))
	if err != nil {
		return err
	}
	perms, err := parsePermissions(os.Getenv("AGENT_PERMISSIONS"))
	if err != nil {
		return err
	}
	cfg := config{
		appID:            os.Getenv("GITHUB_APP_ID"),
		key:              key,
		orgs:             splitList(os.Getenv("GITHUB_ORG")),
		apiURL:           envOr("GITHUB_API_URL", "https://api.github.com"),
		loginID:          os.Getenv("LOGIN_APP_CLIENT_ID"),
		loginSecret:      os.Getenv("LOGIN_APP_CLIENT_SECRET"),
		allowedRefs:      splitList(os.Getenv("ACTIONS_ALLOWED_REFS")),
		allowedWorkflows: splitList(os.Getenv("ACTIONS_ALLOWED_WORKFLOWS")),
		permissions:      perms,
		scopes:           splitList(os.Getenv("AGENT_SCOPES")),
		scopeWorkflows:   splitList(os.Getenv("ACTIONS_SCOPE_WORKFLOWS")),
	}
	if cfg.appID == "" || len(cfg.orgs) == 0 || cfg.loginID == "" || cfg.loginSecret == "" {
		return errors.New("GITHUB_APP_ID, GITHUB_ORG, LOGIN_APP_CLIENT_ID and LOGIN_APP_CLIENT_SECRET are required")
	}
	issuer := envOr("ACTIONS_OIDC_ISSUER", "https://token.actions.githubusercontent.com")
	keys := oidc.NewRemoteKeySet(context.Background(), issuer+"/.well-known/jwks")
	actions := oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: envOr("ACTIONS_OIDC_AUDIENCE", "token-broker")})

	exporter, err := prometheus.New()
	if err != nil {
		return err
	}
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(exporter))
	b, err := newBroker(cfg, actions, provider.Meter("token-broker"))
	if err != nil {
		return err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", b.handleToken)
	mux.HandleFunc("POST /token/actions", b.handleActionsToken)
	mux.HandleFunc("GET /login-app", b.handleLoginApp)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /readyz", b.handleReady)
	mux.Handle("GET /metrics", promhttp.Handler())

	srv := &http.Server{Addr: envOr("LISTEN_ADDR", ":8080"), Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	slog.Info("listening", "addr", srv.Addr, "orgs", cfg.orgs, "version", version)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return provider.Shutdown(context.Background())
}

func newBroker(cfg config, actions *oidc.IDTokenVerifier, meter metric.Meter) (*broker, error) {
	// A nil map would send "permissions": null, which GitHub answers with every permission of the app.
	if len(cfg.permissions) == 0 {
		cfg.permissions = agentPermissions
	}
	profiles := map[string]map[string]string{"default": cfg.permissions}
	for _, name := range cfg.scopes {
		extra, ok := scopeExtras[name]
		if !ok {
			return nil, fmt.Errorf("AGENT_SCOPES: unknown scope %q", name)
		}
		p := maps.Clone(cfg.permissions)
		p[extra[0]] = extra[1]
		profiles[name] = p
	}
	// One token must never both change workflows and run them (ADR 16).
	for name, p := range profiles {
		if p["workflows"] != "" && p["actions"] == "write" {
			return nil, fmt.Errorf("scope %q would grant workflows and actions:write together; remove actions:write from AGENT_PERMISSIONS", name)
		}
		for perm, level := range p {
			if top, ok := agentPermissionAllowlist[perm]; !ok || (level == "write" && top != "write") {
				return nil, fmt.Errorf("scope %q: %s:%s is not allowed for agent tokens (ADR 21)", name, perm, level)
			}
		}
	}
	requests, err := meter.Int64Counter("broker.token.requests", metric.WithDescription("Token requests by outcome"))
	if err != nil {
		return nil, err
	}
	latency, err := meter.Float64Histogram("broker.token.duration", metric.WithUnit("s"))
	if err != nil {
		return nil, err
	}
	return &broker{cfg: cfg, profiles: profiles, client: &http.Client{Timeout: 10 * time.Second}, actions: actions, requests: requests, latency: latency}, nil
}

// handleActionsToken is the only path a public route should forward: it never accepts
// login tokens, so the device flow stays reachable from the internal network only.
func (b *broker) handleActionsToken(w http.ResponseWriter, r *http.Request) {
	bearer, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if strings.Count(bearer, ".") != 2 {
		attrs := metric.WithAttributes(attribute.String("outcome", "unauthenticated"), attribute.String("via", "actions"), attribute.String("scope", "unknown"))
		b.requests.Add(r.Context(), 1, attrs)
		http.Error(w, "only GitHub Actions OIDC tokens are accepted here", http.StatusUnauthorized)
		return
	}
	b.handleToken(w, r)
}

// handleLoginApp serves the login app's client ID, so clients need only the broker URL.
func (b *broker) handleLoginApp(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"client_id": b.cfg.loginID})
}

func (b *broker) handleToken(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	outcome, via, scope := "error", "unknown", "unknown"
	defer func() {
		attrs := metric.WithAttributes(attribute.String("outcome", outcome), attribute.String("via", via), attribute.String("scope", scope))
		b.requests.Add(r.Context(), 1, attrs)
		b.latency.Record(r.Context(), time.Since(start).Seconds(), attrs)
	}()
	var audit []any
	fail := func(status int, o, msg string, args ...any) {
		outcome = o
		slog.Warn("token denied", append(append([]any{"reason", msg, "status", status, "via", via}, audit...), args...)...)
		http.Error(w, msg, status)
	}

	bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || bearer == "" {
		fail(http.StatusUnauthorized, "unauthenticated", "missing bearer token")
		return
	}
	var req struct {
		Repo  string `json:"repo"`
		Scope string `json:"scope"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		fail(http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	owner, name, ok := strings.Cut(req.Repo, "/")
	if !ok || !namePattern.MatchString(owner) || !namePattern.MatchString(name) {
		fail(http.StatusBadRequest, "bad_request", "repo must be owner/name")
		return
	}
	audit = append(audit, "repo", req.Repo)
	requested := cmp.Or(req.Scope, "default")
	perms, ok := b.profiles[requested]
	if !ok {
		fail(http.StatusBadRequest, "bad_request", "unknown or disabled scope")
		return
	}
	// Set only once known, so callers cannot add metric label values.
	scope = requested
	audit = append(audit, "scope", scope)
	if !b.cfg.allowedOrg(owner) {
		fail(http.StatusForbidden, "denied", "repo outside allowed org")
		return
	}

	ctx := r.Context()
	// Login app user tokens (ghu_) never contain dots; Actions OIDC tokens are JWTs.
	var developer string
	// Who drives the agent: the developer, or the workflow's actor; agent-commit names them as co-author (ADR 20).
	var driver *person
	if strings.Count(bearer, ".") == 2 {
		via = "actions"
		idToken, err := b.actions.Verify(ctx, bearer)
		if err != nil {
			fail(http.StatusUnauthorized, "unauthenticated", "invalid Actions OIDC token", "err", err)
			return
		}
		var c actionsClaims
		if err := idToken.Claims(&c); err != nil {
			fail(http.StatusUnauthorized, "unauthenticated", "unreadable Actions OIDC claims", "err", err)
			return
		}
		audit = append(audit, "actor", c.Actor, "workflow_repo", c.Repository, "sub", c.Subject, "ref", c.Ref, "job_workflow_ref", c.JobWorkflowRef, "run_id", c.RunID)
		// A workflow may only get a token for the repo it runs in.
		if !strings.EqualFold(c.Repository, req.Repo) {
			fail(http.StatusForbidden, "denied", "Actions token is for a different repo")
			return
		}
		if !subjectMatches(c, owner, name) {
			fail(http.StatusForbidden, "denied", "Actions token subject is for a different repo")
			return
		}
		if id, err := strconv.ParseInt(c.ActorID, 10, 64); err == nil && c.Actor != "" {
			driver = &person{Login: c.Actor, ID: id}
		}
		if !matchesAny(b.cfg.allowedRefs, c.Ref) {
			fail(http.StatusForbidden, "denied", "Actions ref not allowed")
			return
		}
		if !matchesAny(b.cfg.allowedWorkflows, c.JobWorkflowRef) {
			fail(http.StatusForbidden, "denied", "Actions workflow not allowed")
			return
		}
		// Elevated scopes only for reviewed workflows named explicitly; empty allows none.
		if scope != "default" && (len(b.cfg.scopeWorkflows) == 0 || !matchesAny(b.cfg.scopeWorkflows, c.JobWorkflowRef)) {
			fail(http.StatusForbidden, "denied", "Actions workflow not allowed scope "+scope)
			return
		}
	} else {
		via = "device"
		user, expires, status, err := b.loginUser(ctx, bearer)
		if err != nil {
			if status == http.StatusNotFound {
				fail(http.StatusUnauthorized, "unauthenticated", "invalid login token, run agent-token again to log in")
			} else {
				fail(http.StatusBadGateway, "error", "login token check failed", "err", err)
			}
			return
		}
		developer, driver = user.Login, &user
		audit = append(audit, "user", user.Login)
		// Step-up: the agent may hold a cached login, but only a human completes a fresh device flow.
		if scope != "default" && (expires == nil || time.Since(expires.Add(-userTokenLifetime)) > stepUpWindow) {
			fail(http.StatusForbidden, "denied", "scope "+scope+" needs a login from the last 10 minutes: run agent-token --login, then retry")
			return
		}
	}

	jwt, err := b.appJWT(time.Now())
	if err != nil {
		fail(http.StatusInternalServerError, "error", "signing app JWT failed", "err", err)
		return
	}
	var inst struct {
		ID int64 `json:"id"`
	}
	status, err := b.github(ctx, http.MethodGet, "/repos/"+owner+"/"+name+"/installation", "Bearer "+jwt, nil, &inst)
	if status == http.StatusNotFound {
		fail(http.StatusForbidden, "denied", "app not installed on repo")
		return
	}
	if err != nil {
		fail(http.StatusBadGateway, "error", "installation lookup failed", "err", err)
		return
	}

	if developer != "" {
		// The developer can only hand the agent repos they could push to themselves.
		check, err := b.installationToken(ctx, jwt, inst.ID, name, map[string]string{"metadata": "read"})
		if err != nil {
			fail(http.StatusBadGateway, "error", "minting check token failed", "err", err)
			return
		}
		var perm struct {
			Permission string `json:"permission"`
		}
		status, err := b.github(ctx, http.MethodGet, "/repos/"+owner+"/"+name+"/collaborators/"+developer+"/permission", "Bearer "+check.Token, nil, &perm)
		if status == http.StatusNotFound || (err == nil && perm.Permission != "admin" && perm.Permission != "write") {
			fail(http.StatusForbidden, "denied", "no push access to repo", "permission", perm.Permission)
			return
		}
		if err != nil {
			fail(http.StatusBadGateway, "error", "permission lookup failed", "err", err)
			return
		}
	}

	tok, err := b.installationToken(ctx, jwt, inst.ID, name, perms)
	if err != nil {
		fail(http.StatusBadGateway, "error", "minting installation token failed", "err", err)
		return
	}

	coAuthor := b.coAuthor(ctx, owner, name, tok.Token)

	outcome = "issued"
	slog.Info("token issued", append([]any{"via", via, "expires_at", tok.ExpiresAt, "permissions", tok.Permissions, "co_author", coAuthor}, audit...)...)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"token": tok.Token, "expires_at": tok.ExpiresAt, "permissions": tok.Permissions, "developer": driver, "co_author": coAuthor})
}

// person is a GitHub account; ID and login form its noreply address.
type person struct {
	Login string `json:"login"`
	ID    int64  `json:"id"`
}

// noCoAuthorTopic opts a repository out of the co-author trailer; github-ops sets it (ADR 20).
const noCoAuthorTopic = "agent-no-co-author"

// coAuthor reports whether agent commits in owner/name name their driver. A failed lookup keeps
// the trailer: dropping it would weaken a review check, adding it costs nothing.
func (b *broker) coAuthor(ctx context.Context, owner, name, token string) bool {
	var repo struct {
		Topics []string `json:"topics"`
	}
	if _, err := b.github(ctx, http.MethodGet, "/repos/"+owner+"/"+name, "Bearer "+token, nil, &repo); err != nil {
		slog.Warn("topic lookup failed, keeping co-author trailer", "repo", owner+"/"+name, "err", err)
		return true
	}
	return !slices.Contains(repo.Topics, noCoAuthorTopic)
}

// subjectMatches reports whether sub names owner/name, in either GitHub's classic form
// "repo:owner/name:..." or the immutable "repo:owner@ownerID/name@repoID:..." form, whose
// IDs must also match the signed ID claims (a re-created repo of the same name gets new IDs).
func subjectMatches(c actionsClaims, owner, name string) bool {
	sub := strings.ToLower(c.Subject)
	classic := strings.ToLower("repo:" + owner + "/" + name + ":")
	if strings.HasPrefix(sub, classic) {
		return true
	}
	if c.RepositoryOwnerID == "" || c.RepositoryID == "" {
		return false
	}
	immutable := strings.ToLower("repo:" + owner + "@" + c.RepositoryOwnerID + "/" + name + "@" + c.RepositoryID + ":")
	return strings.HasPrefix(sub, immutable)
}

type installationToken struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expires_at"`
	// What GitHub granted, which can be less than requested; passed on for debugging.
	Permissions map[string]string `json:"permissions"`
}

func (b *broker) installationToken(ctx context.Context, jwt string, id int64, repo string, perms map[string]string) (installationToken, error) {
	var tok installationToken
	body := map[string]any{"repositories": []string{repo}, "permissions": perms}
	_, err := b.github(ctx, http.MethodPost, fmt.Sprintf("/app/installations/%d/access_tokens", id), "Bearer "+jwt, body, &tok)
	return tok, err
}

// loginUser returns the login behind a login app user token and when the token expires (nil:
// never); only that app's tokens are accepted.
func (b *broker) loginUser(ctx context.Context, token string) (person, *time.Time, int, error) {
	var check struct {
		User      *person    `json:"user"`
		ExpiresAt *time.Time `json:"expires_at"`
	}
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte(b.cfg.loginID+":"+b.cfg.loginSecret))
	status, err := b.github(ctx, http.MethodPost, "/applications/"+b.cfg.loginID+"/token", basic, map[string]string{"access_token": token}, &check)
	if err != nil {
		return person{}, nil, status, err
	}
	if check.User == nil || check.User.Login == "" {
		return person{}, nil, http.StatusNotFound, errors.New("token has no user")
	}
	return *check.User, check.ExpiresAt, status, nil
}

// Ready when GitHub accepts the app key; a GitHub outage marks every replica unready by design.
func (b *broker) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	jwt, err := b.appJWT(time.Now())
	if err == nil {
		_, err = b.github(ctx, http.MethodGet, "/app", "Bearer "+jwt, nil, nil)
	}
	if err != nil {
		http.Error(w, "not ready", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// github returns the HTTP status (0 on transport failure) and an error for any non-2xx response.
func (b *broker) github(ctx context.Context, method, path, auth string, in, out any) (int, error) {
	var body io.Reader
	if in != nil {
		buf, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, b.cfg.apiURL+path, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := b.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return resp.StatusCode, fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, msg)
	}
	if out == nil {
		return resp.StatusCode, nil
	}
	return resp.StatusCode, json.NewDecoder(resp.Body).Decode(out)
}

func (b *broker) appJWT(now time.Time) (string, error) {
	enc := base64.RawURLEncoding
	header := enc.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	// iat backdated for clock skew; GitHub caps exp at 10 minutes.
	claims, err := json.Marshal(map[string]any{
		"iat": now.Add(-time.Minute).Unix(),
		"exp": now.Add(9 * time.Minute).Unix(),
		"iss": b.cfg.appID,
	})
	if err != nil {
		return "", err
	}
	signingInput := header + "." + enc.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, b.cfg.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return signingInput + "." + enc.EncodeToString(sig), nil
}

func loadKey(path string) (*rsa.PrivateKey, error) {
	if path == "" {
		return nil, errors.New("GITHUB_APP_PRIVATE_KEY_FILE is required")
	}
	data, err := os.ReadFile(path) // #nosec G304 -- path is operator config, never request input
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("no PEM block in private key file")
	}
	// GitHub issues PKCS#1 keys; accept PKCS#8 for keys converted by other tooling.
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("private key is not RSA")
	}
	return key, nil
}

// matchesAny reports whether s matches one of the glob patterns; an empty list matches everything.
func matchesAny(patterns []string, s string) bool {
	if len(patterns) == 0 {
		return true
	}
	for _, p := range patterns {
		// path.Match's `*` stops at `/`, which refs and workflow refs are full of.
		re := "^" + strings.ReplaceAll(regexp.QuoteMeta(p), `\*`, ".*") + "$"
		if regexp.MustCompile(re).MatchString(s) {
			return true
		}
	}
	return false
}

// allowedOrg ignores case like GitHub does for owner names.
func (c config) allowedOrg(owner string) bool {
	return slices.ContainsFunc(c.orgs, func(o string) bool { return strings.EqualFold(o, owner) })
}

func splitList(s string) []string {
	var out []string
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// parsePermissions reads "name:level,..." (level read or write); empty returns nil.
func parsePermissions(s string) (map[string]string, error) {
	var perms map[string]string
	for _, entry := range splitList(s) {
		name, level, _ := strings.Cut(entry, ":")
		if !permissionName.MatchString(name) || (level != "read" && level != "write") {
			return nil, fmt.Errorf("AGENT_PERMISSIONS: %q is not name:read or name:write", entry)
		}
		if perms == nil {
			perms = map[string]string{}
		}
		perms[name] = level
	}
	return perms, nil
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
