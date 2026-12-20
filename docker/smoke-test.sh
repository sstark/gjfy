#!/bin/bash
# Smoke test for the docker image and the nginx example in compose.yaml.
# Starts the stack with a throwaway auth.db and self-signed certificate,
# checks it and removes everything again. Your own auth.db and certs are
# not touched. Set GJFY_HTTP_PORT and GJFY_HTTPS_PORT to use other ports
# than 80 and 443.

set -euo pipefail
cd "$(dirname "$0")"

for tool in docker curl jq; do
    command -v "$tool" >/dev/null || { echo "$tool is needed" >&2; exit 1; }
done

export GJFY_HTTP_PORT="${GJFY_HTTP_PORT:-80}"
export GJFY_HTTPS_PORT="${GJFY_HTTPS_PORT:-443}"
export GJFY_URLBASE="https://localhost:$GJFY_HTTPS_PORT"
https="https://localhost:$GJFY_HTTPS_PORT"

tmp=$(mktemp -d)
export GJFY_AUTH_DB="$tmp/auth.db"
export GJFY_CERTS="$tmp/certs"
compose() { docker compose -p gjfy-smoke-test "$@"; }

failed=1
cleanup() {
    if [[ $failed == 1 ]]; then
        echo "--- logs" >&2
        compose logs >&2 || true
    fi
    compose down --volumes --remove-orphans >/dev/null 2>&1 || true
    rm -rf "$tmp"
}
trap cleanup EXIT

fail() { echo "FAIL: $*" >&2; exit 1; }
ok() { echo "ok: $*"; }

# auth.db is read by uid 100 in the container
echo '[{"token": "smoketoken", "email": "smoke@example.org"}]' > "$GJFY_AUTH_DB"
chmod 644 "$GJFY_AUTH_DB"
mkdir "$GJFY_CERTS"
certargs=(req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=localhost
    -keyout /certs/privkey.pem -out /certs/fullchain.pem)
if command -v openssl >/dev/null; then
    openssl "${certargs[@]//\/certs/$GJFY_CERTS}" 2>/dev/null
else
    docker run --rm --user "$(id -u):$(id -g)" -v "$GJFY_CERTS:/certs" alpine/openssl "${certargs[@]}" 2>/dev/null
fi

compose up -d --build --quiet-pull
curl -sk --retry 30 --retry-delay 1 --retry-all-errors -o /dev/null "$https/" \
    || fail "nginx does not answer on $https"

# the gjfy container must not be reachable directly
published=$(docker port "$(compose ps -q gjfy)")
[[ -z $published ]] || fail "gjfy publishes ports: $published"
ok "gjfy is only reachable through nginx"

redirect=$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' "http://localhost:$GJFY_HTTP_PORT/")
[[ $redirect == "301 https://localhost/" ]] || fail "http redirect: $redirect"
ok "http redirects to https"

[[ $(curl -sk -o /dev/null -w '%{http_code}' "$https/") == 200 ]] || fail "index page"
ok "index page over https"

# gets the secret of the link $1 through the api, prints status and secret
get() {
    local resp status
    resp=$(curl -sk -w '\n%{http_code}' "$https/api/v1/get/${1##*id=}")
    status=${resp##*$'\n'}
    if [[ $status == 200 ]]; then
        echo "$status $(jq -r .secret <<<"${resp%$'\n'*}")"
    else
        echo "$status"
    fi
}

link=$(curl -sk -d '{"auth_token":"smoketoken","secret":"apisecret"}' "$https/api/v1/new" | jq -r .url)
[[ $link == "$https/g?id="* ]] || fail "creating a secret through the api: $link"
[[ $(get "$link") == "200 apisecret" ]] || fail "first click on api secret"
[[ $(get "$link") == "404" ]] || fail "second click on api secret"
ok "secret created through the api can be retrieved once"

# changing auth.db on the host, in place, takes effect without a signal
echo '[{"token": "newtoken", "email": "smoke@example.org"}]' > "$GJFY_AUTH_DB"
status=$(curl -sk -o /dev/null -w '%{http_code}' -d '{"auth_token":"newtoken","secret":"s"}' "$https/api/v1/new")
[[ $status == 201 ]] || fail "new token after changing auth.db: $status"
status=$(curl -sk -o /dev/null -w '%{http_code}' -d '{"auth_token":"smoketoken","secret":"s"}' "$https/api/v1/new")
[[ $status == 401 ]] || fail "removed token after changing auth.db: $status"
ok "changes to auth.db take effect without a signal"

token=$(compose exec -T --user root gjfy gjfy token add exec@example.org)
status=$(curl -sk -o /dev/null -w '%{http_code}' -d '{"auth_token":"'"$token"'","secret":"s"}' "$https/api/v1/new")
[[ $status == 201 ]] || fail "token added with gjfy token add: $status"
users=$(compose exec -T gjfy gjfy token list | tr '\n' ' ')
[[ $users == "smoke@example.org exec@example.org " ]] || fail "gjfy token list: $users"
compose exec -T gjfy gjfy token add other@example.org >/dev/null 2>&1 && fail "gjfy itself can change auth.db"
ok "gjfy token add in the container, as root only"

link=$(printf 'socketsecret' | compose exec -T gjfy gjfy secret add --max-clicks 2)
[[ $link == "$https/g?id="* ]] || fail "secret add through the admin socket: $link"
[[ $(get "$link") == "200 socketsecret" ]] || fail "first click on socket secret"
ok "gjfy secret add through the admin socket"

dump=$(compose exec -T gjfy gjfy db export)
compose up -d --force-recreate gjfy >/dev/null 2>&1
for _ in $(seq 20); do
    compose exec -T gjfy test -S /run/gjfy/admin.sock && break
    sleep 0.5
done
imported=$(printf '%s' "$dump" | compose exec -T gjfy gjfy db import 2>&1)
[[ $imported =~ ^imported\ [1-9][0-9]*\ secrets,\ skipped\ 0$ ]] || fail "db import: $imported"
[[ $(get "$link") == "200 socketsecret" ]] || fail "secret lost when recreating the container"
[[ $(get "$link") == "404" ]] || fail "imported secret got extra clicks"
ok "secrets survive recreating the container with db export/import"

failed=0
echo "all docker smoke tests passed"
