#!/usr/bin/env bash
# Checks agent-token --permissions against a fake broker. Run: bash client/test.sh (needs jq, python3).
set -euo pipefail
# Absolute, because the gh checks run from another directory.
bin=$(cd "$(dirname "$0")/../plugins/agent-token/bin" && pwd)
dir=$(mktemp -d)
pids=()
trap 'kill "${pids[@]}" 2>/dev/null; rm -rf "$dir"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }

# $1 port, $2 permissions JSON the broker returns (null: none, like brokers before 0.6.0),
# $3 extra response fields (JSON object, default none).
fake_broker() {
  python3 - "$1" "$2" "${3:-null}" "$dir/body.$1" <<'PY' &
import http.server, json, sys
perms = json.loads(sys.argv[2])
extra = json.loads(sys.argv[3]) or {}
class H(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        with open(sys.argv[4], "wb") as f:  # last request body, for the scope checks
            f.write(self.rfile.read(int(self.headers["Content-Length"])))
        body = {"token": "ghs_fake", "expires_at": "2099-01-01T00:00:00Z"}
        if perms is not None:
            body["permissions"] = perms
        body.update(extra)
        self.send_response(200)
        self.end_headers()
        self.wfile.write(json.dumps(body).encode())
    def log_message(self, *a):
        pass
http.server.HTTPServer(("127.0.0.1", int(sys.argv[1])), H).serve_forever()
PY
  pids+=($!)
}
fake_broker 18081 '{"contents":"write","actions":"write"}'
fake_broker 18082 null
fake_broker 18083 '{}' '{"developer":{"login":"dev","id":1001},"co_author":true}'
fake_broker 18084 '{}' '{"developer":{"login":"dev","id":1001},"co_author":false}'
sleep 1

export XDG_CACHE_HOME=$dir AGENT_TOKEN_NONINTERACTIVE=1
mkdir -p "$dir/agent-token"
echo '{"access_token":"ghu_x","expires_at":4102444800}' >"$dir/agent-token/login.json"
at() { TOKEN_BROKER_URL=http://127.0.0.1:$1 "$bin/agent-token" "${@:2}"; }
cache=$dir/agent-token/repos/acme__app.json

[[ $(at 18081 acme/app) == ghs_fake ]] || fail "token"
# Rejected before any request, with exit 2 (a broker refusal exits 1).
for bad in --version-typo -x ../x acme/../x acme; do
  rc=0; at 18081 "$bad" 2>/dev/null || rc=$?
  [[ $rc == 2 ]] || fail "bad argument $bad: exit $rc, want 2"
done
[[ $(at 18082 --permissions acme/app | jq -c .) == '{"contents":"write","actions":"write"}' ]] || fail "permissions from cache"
jq '.permissions = null' "$cache" >"$dir/x" && mv "$dir/x" "$cache"
[[ $(at 18081 --permissions acme/app | jq -r .actions) == write ]] || fail "cache without permissions mints anew"
rm "$cache"
at 18082 --permissions acme/app 2>/dev/null && fail "broker without permissions accepted"
[[ $(at 18082 acme/app) == ghs_fake ]] || fail "token after broker without permissions"
[[ $(jq -c . "$dir/body.18082") == '{"repo":"acme/app"}' ]] || fail "default request carries a scope"
# Elevated scope: sent to the broker and cached apart from the default token.
[[ $(AGENT_TOKEN_SCOPE=workflows at 18082 acme/app) == ghs_fake ]] || fail "token with scope"
[[ $(jq -c . "$dir/body.18082") == '{"repo":"acme/app","scope":"workflows"}' ]] || fail "scope not sent"
[[ -f $dir/agent-token/repos/acme__app@workflows.json ]] || fail "scoped token not cached per scope"
rc=0; AGENT_TOKEN_SCOPE='x"y' at 18082 acme/app 2>/dev/null || rc=$?
[[ $rc == 2 ]] || fail "bad scope: exit $rc, want 2"
# Trailer: from the broker, then from the cache; nothing when opted out or from an old broker.
want='Co-authored-by: dev <1001+dev@users.noreply.github.com>'
[[ $(at 18083 --trailer acme/co) == "$want" ]] || fail "trailer from broker"
[[ $(at 18082 --trailer acme/co) == "$want" ]] || fail "trailer from cache"
[[ -z $(at 18084 --trailer acme/optout) ]] || fail "trailer despite opt-out"
[[ -z $(at 18082 --trailer acme/old) ]] || fail "trailer from a broker that sends no driver"
jq 'del(.co_author, .developer)' "$dir/agent-token/repos/acme__co.json" >"$dir/x" && mv "$dir/x" "$dir/agent-token/repos/acme__co.json"
[[ $(at 18083 --trailer acme/co) == "$want" ]] || fail "cache from an old client mints anew"
# gh wrapper: a fake real gh behind it records what reaches it.
mkdir -p "$dir/wrap" "$dir/real" "$dir/nogit"
cp "$bin/agent-gh" "$dir/wrap/gh"
printf '#!/bin/sh\necho "real gh $*" >>"%s/real.log"\n' "$dir" >"$dir/real/gh"
chmod 755 "$dir/wrap/gh" "$dir/real/gh"
gh() { (cd "$dir/nogit" && PATH="$dir/wrap:$bin:$dir/real:$PATH" TOKEN_BROKER_URL=http://127.0.0.1:18081 GH_REPO="" command gh "$@"); }
for sub in login refresh setup-git; do
  gh auth "$sub" 2>/dev/null && fail "gh auth $sub allowed"
done
[[ ! -e $dir/real.log ]] || fail "disabled gh auth reached the real gh"
gh auth status 2>/dev/null || fail "gh auth status without repo while logged in"
rm "$dir/agent-token/login.json"
gh auth status 2>/dev/null && fail "gh auth status without repo while logged out"
gh pr list 2>/dev/null
grep -q "real gh pr list" "$dir/real.log" || fail "other commands without repo pass through"
echo "client tests passed"
